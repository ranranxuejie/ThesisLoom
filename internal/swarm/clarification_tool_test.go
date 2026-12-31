package swarm

import (
	"context"
	"strings"
	"testing"

	"thesisloom/internal/llm"
)

func TestAskUserClarificationStoresDecisionWindow(t *testing.T) {
	mgr, slug := newTestManager(t)
	args := map[string]any{
		"intro": "在继续之前，请先确认以下选择：",
		"questions": []any{
			map[string]any{
				"id":             "scope",
				"title":          "这一轮先推进哪一部分？",
				"type":           "single",
				"default_values": []any{"full"},
				"options": []any{
					map[string]any{"value": "full", "label": "生成完整初稿"},
					map[string]any{"value": "method", "label": "只精写 Method 章节"},
				},
			},
		},
	}
	strArg := func(k, def string) string {
		if v, ok := args[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return def
	}
	handled, out := mgr.execV45LeadTool(context.Background(), slug, "ask_user_clarification", args, strArg, llm.CallRequest{}, "", RuntimeOverrides{})
	if !handled {
		t.Fatal("ask_user_clarification was not handled")
	}
	if !strings.Contains(out, `"status":"pending"`) {
		t.Fatalf("unexpected clarification output: %s", out)
	}
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	if bb.PendingClarification == nil || bb.PendingClarification.Status != "pending" {
		t.Fatalf("pending clarification not persisted: %+v", bb.PendingClarification)
	}
	if len(bb.PendingClarification.Questions) != 1 {
		t.Fatalf("expected 1 question, got %+v", bb.PendingClarification.Questions)
	}
	q := bb.PendingClarification.Questions[0]
	if q.ID != "scope" || q.Type != "single" || len(q.Options) != 2 {
		t.Fatalf("unexpected clarification question: %+v", q)
	}
	if len(q.DefaultValues) != 1 || q.DefaultValues[0] != "full" {
		t.Fatalf("recommended value should be preserved without preselecting in backend: %+v", q.DefaultValues)
	}

	// The old quiz tool must no longer be handled by the agent.
	handled, _ = mgr.execV45LeadTool(context.Background(), slug, "ask_user_quiz", map[string]any{}, strArg, llm.CallRequest{}, "", RuntimeOverrides{})
	if handled {
		t.Fatal("ask_user_quiz should be removed")
	}
}
