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
