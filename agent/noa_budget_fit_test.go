package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// Oversized tool-result history must be compacted in place rather than refused
// deterministically: task 7 planner hit "estimate 128460 exceeds configured
// budget 128000" with only ~75KB user bytes, mostly tool_result bodies.
func TestNoaBudgetCompactsOversizedToolResultsInsteadOfRefusing(t *testing.T) {
	inner := &countingProvider{}
	p := &noaBudgetProvider{Provider: inner, window: 32000}
	big := strings.Repeat("A", 56000) + "\nFull output saved at D:\\work\\.artex_tool_results\\graph_overview-1.txt — use Read/Grep\n" + strings.Repeat("Z", 3000)
	req := llm.CompletionRequest{
		System:    []string{strings.Repeat("protected system prompt ", 500)},
		MaxTokens: 4000,
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: []llm.ContentBlock{llm.ToolResultText("tu1", big, false)}},
			{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock("ok")}},
		},
	}
	if _, _, _, err := p.Complete(context.Background(), req); err != nil {
		t.Fatalf("oversized tool history should be compacted, got %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", inner.calls)
	}
	// The original request's messages must not be mutated.
	if got := req.Messages[0].Content[0].Content[0].Text; len(got) != len(big) {
		t.Fatalf("original tool result mutated: len %d -> %d", len(big), len(got))
	}
}

// Real task-7 shape: the window is mostly filled by old assistant reasoning
// (thinking blocks) and long user/assistant text on top of the tool results.
// All of it must be compactable except the system prompt, tools and final turn.
func TestNoaBudgetCompactsOldThinkingAndText(t *testing.T) {
	inner := &countingProvider{}
	p := &noaBudgetProvider{Provider: inner, window: 32000}
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: []llm.ContentBlock{llm.TextBlock("initial situation: " + strings.Repeat("U", 40000))}},
		{Role: llm.RoleAssistant, Content: []llm.ContentBlock{
			{Type: llm.BlockThinking, Thinking: strings.Repeat("T", 30000), Signature: "sig"},
			llm.TextBlock("old answer " + strings.Repeat("A", 20000)),
		}},
		{Role: llm.RoleUser, Content: []llm.ContentBlock{llm.ToolResultText("tu1", strings.Repeat("R", 30000), false)}},
		{Role: llm.RoleAssistant, Content: []llm.ContentBlock{{Type: llm.BlockThinking, Thinking: "newest", Signature: "sig2"}, llm.TextBlock("final")}},
		{Role: llm.RoleUser, Content: []llm.ContentBlock{llm.TextBlock("latest question")}},
	}
	req := llm.CompletionRequest{System: []string{strings.Repeat("S", 9000)}, Messages: msgs}
	if _, _, _, err := p.Complete(context.Background(), req); err != nil {
		t.Fatalf("oversized history should be compacted, got %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", inner.calls)
	}
	// Older thinking dropped, newest assistant thinking kept, untouched originals.
	if msgs[1].Content[0].Type != llm.BlockThinking || len(msgs[1].Content[0].Thinking) != 30000 {
		t.Fatal("caller history was mutated")
	}
	if len(msgs[0].Content[0].Text) != len("initial situation: ")+40000 {
		t.Fatal("caller user text was mutated")
	}
}
