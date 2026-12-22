package swarm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"thesisloom/internal/llm"
)

func sseTextContent(text string) string {
	chunk, _ := json.Marshal(map[string]any{
		"id": "chunk", "object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": 0, "delta": map[string]any{"content": text}, "finish_reason": "stop",
		}},
	})
	return "data: " + string(chunk) + "\n\ndata: [DONE]\n\n"
}

func TestSubagentTurnTranscript(t *testing.T) {
	mgr, slug := newTestManager(t)
	mgr.startSubagent(slug, "sa_t", "Writer:method", "SectionWriter", "撰写方法")
	mgr.appendSubagentTurn(slug, "sa_t", "architect", "请撰写 Method 章节")
	mgr.appendSubagentTurn(slug, "sa_t", "subagent", "已完成 Method 草稿")
	mgr.finishSubagent(slug, "sa_t", "done", "完成")

	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	var got *SubagentState
	for i := range bb.Subagents {
		if bb.Subagents[i].ID == "sa_t" {
			got = &bb.Subagents[i]
			break
		}
	}
	if got == nil {
		t.Fatal("subagent not found")
	}
	if len(got.Turns) != 2 {
		t.Fatalf("expected 2 turns, got %d: %+v", len(got.Turns), got.Turns)
	}
	if got.Turns[0].Role != "architect" || got.Turns[0].Content != "请撰写 Method 章节" {
		t.Fatalf("unexpected architect turn: %+v", got.Turns[0])
	}
	if got.Turns[1].Role != "subagent" || got.Turns[1].Content != "已完成 Method 草稿" {
		t.Fatalf("unexpected subagent turn: %+v", got.Turns[1])
	}
	if got.Turns[0].At == "" || got.Turns[1].At == "" {
		t.Fatal("turn timestamps should be set")
	}
}

func TestRunCustomSubagentCapturesTranscript(t *testing.T) {
	mgr, slug := newTestManager(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(sseTextContent("已完成公式检查")))
	}))
	defer srv.Close()

	baseReq := llm.CallRequest{Provider: "base_url", BaseURL: srv.URL, APIKey: "test", Model: "stub-model"}
	got, err := mgr.RunCustomSubagent(
		context.Background(), slug, "MathVerifier", "",
		"请检查公式 (1) 的推导", nil, 500, baseReq, "stub-model",
	)
	if err != nil {
		t.Fatalf("RunCustomSubagent failed: %v", err)
	}
	if got != "已完成公式检查" {
		t.Fatalf("unexpected answer: %q", got)
	}
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	var sa *SubagentState
	for i := range bb.Subagents {
		if bb.Subagents[i].Role == "CustomSpecialist" {
			sa = &bb.Subagents[i]
			break
		}
	}
	if sa == nil {
		t.Fatal("custom subagent not found")
	}
	if len(sa.Turns) != 2 {
		t.Fatalf("expected 2 transcript turns, got %d: %+v", len(sa.Turns), sa.Turns)
	}
	if sa.Turns[0].Role != "architect" || !strings.Contains(sa.Turns[0].Content, "请检查公式") {
		t.Fatalf("unexpected architect turn: %+v", sa.Turns[0])
	}
	if sa.Turns[1].Role != "subagent" || sa.Turns[1].Content != "已完成公式检查" {
		t.Fatalf("unexpected subagent turn: %+v", sa.Turns[1])
	}
}
