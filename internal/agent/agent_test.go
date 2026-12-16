package agent

import (
	"context"
	"testing"

	"thesisloom/internal/llm"
	"thesisloom/internal/tools"
)

func TestAgentHarnessGuardsAndLoop(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)

	h := NewAgentHarness(BudgetConfig{MaxSteps: 6, MaxWallTimeSeconds: 60, MaxTokens: 10000, MaxCostUSD: 1.0, ToolFailureThreshold: 3, GlobalFailureThreshold: 4}, tmp, nil)
	sp := &tools.ToolSpec{Name: "query_knowledge_base", Permission: tools.PermissionReadOnly}
	sp2 := &tools.ToolSpec{Name: "read_local_note", Permission: tools.PermissionReadOnly}

	if d := h.CheckToolCall("query_knowledge_base", map[string]any{"query": "q1"}, sp); !d.Allowed {
		t.Fatalf("first call should be allowed")
	}
	if d := h.CheckToolCall("query_knowledge_base", map[string]any{"query": "q1"}, sp); d.Allowed || d.Code != "duplicate" {
		t.Fatalf("expected duplicate block, got %+v", d)
	}
	_ = h.CheckToolCall("read_local_note", map[string]any{"path": "a.md"}, sp2)
	_ = h.CheckToolCall("query_knowledge_base", map[string]any{"query": "q1"}, sp)
	if d := h.CheckToolCall("read_local_note", map[string]any{"path": "a.md"}, sp2); d.Allowed || d.Code != "oscillation" {
		t.Fatalf("expected A->B->A->B oscillation block, got %+v", d)
	}

	reg := tools.NewToolRegistry()
	_ = reg.Register(&tools.ToolSpec{
		Name: "echo_tool", Description: "echo",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{"msg": map[string]any{"type": "string"}}, "required": []string{"msg"}},
		Handler:    func(ctx context.Context, args map[string]any) (any, error) { return map[string]any{"echo": args["msg"]}, nil },
		Permission: tools.PermissionReadOnly, Idempotent: true, Stages: []string{"all"},
	})
	turn := 0
	caller := func(ctx context.Context, msgs, tdefs []map[string]any, model string) (*llm.LLMResponse, error) {
		turn++
		if turn == 1 {
			return &llm.LLMResponse{
				ToolCalls: []llm.ToolCall{{ID: "c1", Name: "echo_tool", Arguments: map[string]any{"msg": "hi"}}},
				Usage:     llm.UsageInfo{InputTokens: 20, OutputTokens: 10},
			}, nil
		}
		return &llm.LLMResponse{
			ToolCalls: []llm.ToolCall{{ID: "c2", Name: "finish", Arguments: map[string]any{"answer": "done-ok", "summary": "verified"}}},
			Usage:     llm.UsageInfo{InputTokens: 25, OutputTokens: 12},
		}, nil
	}
	loop := NewAgentLoop(reg, nil, nil, nil, nil, caller, "DeepSeek-V4.1-Flash", "all", nil, "test_loop")
	res := loop.Run(context.Background(), "sys", "task", nil)
	if res.Status != "finished" || res.FinalOutput != "done-ok" || len(res.ToolObservations) != 1 {
		t.Fatalf("unexpected AgentLoop result: %+v", res)
	}
}
