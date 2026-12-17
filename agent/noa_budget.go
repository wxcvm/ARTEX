package agent

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"regexp"
	"unicode/utf8"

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

// fit compacts oversized history instead of refusing a request that only
// exceeds the window because of accumulated tool output or old reasoning. The
// full original of a tool result stays on disk (tool-result budget or planner
// read cache) and the compacted body keeps its path pointer, so capability is
// preserved while the request fits. Only irreducible parts (system prompt, tool
// schemas, the final message when nothing else is left) may still refuse.
func (p *noaBudgetProvider) fit(req llm.CompletionRequest) (llm.CompletionRequest, error) {
	budget := p.window - max(req.MaxTokens, 0) - noaRequestOverhead
	if sidequestion.EstimateInputTokens(req) <= budget {
		return req, nil
	}
	msgs := append([]llm.Message(nil), req.Messages...)
	candidate := req
	candidate.Messages = msgs
	const minSize = 400

	// Drop thinking blocks from all but the newest assistant turn (providers do
	// not require replaying older reasoning, and signatures make in-place edits
	// unsafe). This is free capacity: no visible content is lost.
	newestAssistant := -1
	for mi := len(msgs) - 1; mi >= 0; mi-- {
		if msgs[mi].Role == llm.RoleAssistant {
			newestAssistant = mi
			break
		}
	}
	for mi := range msgs {
		if msgs[mi].Role != llm.RoleAssistant || mi == newestAssistant {
			continue
		}
		hadThinking := false
		content := make([]llm.ContentBlock, 0, len(msgs[mi].Content))
		for _, b := range msgs[mi].Content {
			if b.Type == llm.BlockThinking {
				hadThinking = true
				continue
			}
			content = append(content, b)
		}
		if hadThinking {
			m := msgs[mi]
			m.Content = content
			msgs[mi] = m
		}
	}

	for attempt := 0; attempt < 400; attempt++ {
		if sidequestion.EstimateInputTokens(candidate) <= budget {
			return candidate, nil
		}
		mi, bi, ii, kind, size := pickLargestShrinkable(msgs, minSize)
		if mi < 0 {
			break
		}
		target := size / 2
		if target < minSize {
			target = minSize
		}
		content := append([]llm.ContentBlock(nil), msgs[mi].Content...)
		switch kind {
		case leafToolResultText:
			inner := append([]llm.ContentBlock(nil), content[bi].Content...)
			inner[ii].Text = shrinkText(inner[ii].Text, target, "tool output")
			content[bi].Content = inner
		case leafText:
			content[bi].Text = shrinkText(content[bi].Text, target, "message body")
		}
		m := msgs[mi]
		m.Content = content
		msgs[mi] = m
	}
	if sidequestion.EstimateInputTokens(candidate) <= budget {
		return candidate, nil
	}
	estimate := sidequestion.EstimateInputTokens(req) + max(req.MaxTokens, 0) + noaRequestOverhead
	return req, fmt.Errorf("%w: estimate %d exceeds configured budget %d; protected context cannot fit, increase the configured window or start a new session", ErrNoaBudget, estimate, p.window)
}

const (
	leafNone = iota
	leafToolResultText
	leafText
)

// pickLargestShrinkable returns the biggest shrinkable text leaf. Text blocks
// of the final message are protected unless no other leaf is left.
func pickLargestShrinkable(msgs []llm.Message, minSize int) (mi, bi, ii, kind, size int) {
	mi, bi, ii, kind, size = -1, -1, -1, leafNone, 0
	last := len(msgs) - 1
	consider := func(m, b, in, k, n int, allowLast bool) {
		if n <= size || n <= minSize {
			return
		}
		if m == last && !allowLast {
			return
		}
		mi, bi, ii, kind, size = m, b, in, k, n
	}
	for allowLast := false; ; allowLast = true {
		for m := range msgs {
			for b := range msgs[m].Content {
				blk := msgs[m].Content[b]
				switch blk.Type {
				case llm.BlockToolResult:
					for in := range blk.Content {
						if t := blk.Content[in]; t.Type == llm.BlockText {
							consider(m, b, in, leafToolResultText, len(t.Text), true)
						}
					}
				case llm.BlockText:
					consider(m, b, -1, leafText, len(blk.Text), allowLast)
				}
			}
		}
		if mi >= 0 || allowLast {
			return
		}
	}
}

// shrinkText keeps the head and tail of s, cutting on rune boundaries, and
// inserts a note naming the source so the model knows the body was compacted.
func shrinkText(s string, target int, label string) string {
	if target >= len(s) || target < 64 {
		return s
	}
	head := target * 2 / 3
	tail := target - head
	cut := func(i int) int {
		for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
			i--
		}
		return i
	}
	head = cut(head)
	end := cut(len(s) - tail)
	if end < head {
		end = head
	}
	note := fmt.Sprintf("\n[... %d bytes of %s compacted to fit the context window ...]\n", len(s)-head-(len(s)-end), label)
	if m := compactedOutputPathRE.FindString(s); m != "" {
		note = fmt.Sprintf("\n[... %d bytes of %s compacted to fit the context window; full original: %s — use Read offset/limit or Grep on that file] ...\n", len(s)-head-(len(s)-end), label, m)
	}
	return s[:head] + note + s[end:]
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
