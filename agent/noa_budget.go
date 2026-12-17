package agent

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"regexp"

	"github.com/Autumn-27/artex/sidequestion"
	"github.com/Autumn-27/norma/llm"
)

// noaRequestOverhead covers request framing the input estimate does not count.
const noaRequestOverhead = 512

// ErrNoaBudget marks a request refused by the NOA budget check. The refusal is
// deterministic (the same history fails the same way), so callers must not
// retry it.
var ErrNoaBudget = errors.New("noa request budget exceeded")

// noaBudgetProvider refuses, before any transport, a request that cannot fit the
// window noa was configured with. noa trims what it is allowed to drop; when
// the protected part (system prompt, recent turns, the output reservation)
// alone is over the window, sending it only buys a provider rejection.
type noaBudgetProvider struct {
	llm.Provider
	window int
}

var compactedOutputPathRE = regexp.MustCompile(`(?:[A-Za-z]:\\|/)[^\s"'<>|]+\.txt`)

// fit compacts oversized tool-result bodies instead of refusing a request that
// only exceeds the window because of old tool output. The full original stays
// on disk (tool-result budget or planner read cache) and the compacted body
// keeps its path pointer, so capability is preserved while the request fits.
func (p *noaBudgetProvider) fit(req llm.CompletionRequest) (llm.CompletionRequest, error) {
	budget := p.window - max(req.MaxTokens, 0) - noaRequestOverhead
	if sidequestion.EstimateInputTokens(req) <= budget {
		return req, nil
	}
	msgs := append([]llm.Message(nil), req.Messages...)
	const minCap = 600
	changed := false
	for attempt := 0; attempt < 40; attempt++ {
		est := sidequestion.EstimateInputTokens(llm.CompletionRequest{Messages: msgs})
		if est <= budget {
			break
		}
		// Find the largest text content inside any tool_result block.
		bestMsg, bestBlock, bestInner, bestLen := -1, -1, -1, 0
		for mi := range msgs {
			for bi := range msgs[mi].Content {
				b := msgs[mi].Content[bi]
				if b.Type != llm.BlockToolResult {
					continue
				}
				for ii := range b.Content {
					if t := b.Content[ii]; t.Type == llm.BlockText && len(t.Text) > bestLen {
						bestMsg, bestBlock, bestInner, bestLen = mi, bi, ii, len(t.Text)
					}
				}
			}
		}
		if bestMsg < 0 || bestLen <= minCap {
			break
		}
		// Shrink the largest tool result to roughly half, keeping head + tail
		// and any on-disk path pointer.
		orig := msgs[bestMsg].Content[bestBlock].Content[bestInner].Text
		target := bestLen / 2
		if target < minCap {
			target = minCap
		}
		headN := target * 2 / 3
		tailN := target - headN
		note := fmt.Sprintf("\n[... %d bytes of tool output compacted to fit the context window; full original is on disk] ...\n", bestLen-target)
		if m := compactedOutputPathRE.FindString(orig); m != "" {
			note = fmt.Sprintf("\n[... %d bytes of tool output compacted to fit the context window; full original: %s — use Read offset/limit or Grep on that file] ...\n", bestLen-target, m)
		}
		text := orig[:headN] + note + orig[bestLen-tailN:]
		// Copy on write so the caller's message history is never mutated.
		if !changed {
			for i := range msgs {
				msgs[i].Content = append([]llm.ContentBlock(nil), msgs[i].Content...)
			}
		}
		inner := append([]llm.ContentBlock(nil), msgs[bestMsg].Content[bestBlock].Content...)
		inner[bestInner].Text = text
		msgs[bestMsg].Content[bestBlock].Content = inner
		changed = true
	}
	candidate := req
	candidate.Messages = msgs
	if sidequestion.EstimateInputTokens(candidate) <= budget {
		return candidate, nil
	}
	estimate := sidequestion.EstimateInputTokens(req) + max(req.MaxTokens, 0) + noaRequestOverhead
	if estimate > p.window {
		return req, fmt.Errorf("%w: estimate %d exceeds configured budget %d; protected context cannot fit, increase the configured window or start a new session", ErrNoaBudget, estimate, p.window)
	}
	return req, nil
}

func (p *noaBudgetProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	req, err := p.fit(req)
	if err != nil {
		return llm.Message{}, "", llm.Usage{}, err
	}
	return p.Provider.Complete(ctx, req)
}

func (p *noaBudgetProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	req, err := p.fit(req)
	if err != nil {
		return func(yield func(llm.StreamEvent, error) bool) { yield(llm.StreamEvent{}, err) }
	}
	return p.Provider.Stream(ctx, req)
}
