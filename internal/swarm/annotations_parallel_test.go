package swarm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"thesisloom/internal/llm"
)

func TestRunProcessAnnotationsRunsInParallel(t *testing.T) {
	mgr, slug := newTestManager(t)
	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Sections = []SectionDoc{
			{ID: "s1", Title: "1. Introduction", Order: 1, Content: "第一节正文，包含研究背景与问题定义。", Status: "drafted"},
			{ID: "s2", Title: "2. Method", Order: 2, Content: "第二节正文，包含方法定义与关键公式。", Status: "drafted"},
		}
		bb.Annotations = []ManuscriptAnnotation{
			{ID: "ann_1", SectionID: "s1", SectionTitle: "1. Introduction", AnchorKind: "cursor", ViewLang: "original", Comment: "请检查研究背景的表述。", Status: "open", CreatedAt: nowISO(), UpdatedAt: nowISO()},
			{ID: "ann_2", SectionID: "s2", SectionTitle: "2. Method", AnchorKind: "cursor", ViewLang: "original", Comment: "请检查方法定义的符号。", Status: "open", CreatedAt: nowISO(), UpdatedAt: nowISO()},
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed annotations: %v", err)
	}

	var mu sync.Mutex
	active, maxActive := 0, 0
	release := make(chan struct{})
	var arrived sync.WaitGroup
	arrived.Add(2)
	go func() {
		arrived.Wait()
		close(release)
	}()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		arrived.Done()
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
		defer func() {
			mu.Lock()
			active--
			mu.Unlock()
		}()

		args, _ := json.Marshal(map[string]any{"summary": "已处理批注"})
		chunk, _ := json.Marshal(map[string]any{
			"id":     "chunk",
			"object": "chat.completion.chunk",
			"choices": []any{map[string]any{
				"index": 0,
				"delta": map[string]any{"tool_calls": []any{map[string]any{
					"index": 0, "id": "call_finish", "type": "function",
					"function": map[string]any{"name": "finish_annotation", "arguments": string(args)},
				}}},
				"finish_reason": "tool_calls",
			}},
		})
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	baseReq := llm.CallRequest{Provider: "base_url", BaseURL: srv.URL, APIKey: "test", Model: "stub-model"}
	processed, patches, err := mgr.RunProcessAnnotations(context.Background(), slug, nil, baseReq, "stub-model", "stub-model")
	if err != nil {
		t.Fatalf("RunProcessAnnotations failed: %v", err)
	}
	if processed != 2 || patches != 0 {
		t.Fatalf("unexpected result: processed=%d patches=%d", processed, patches)
	}
	mu.Lock()
	gotMax := maxActive
	mu.Unlock()
	if gotMax < 2 {
		t.Fatalf("annotations were not processed in parallel, max concurrency=%d", gotMax)
	}

	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	for _, ann := range bb.Annotations {
		if ann.Status != "addressed" {
			t.Fatalf("annotation %s status=%q, want addressed", ann.ID, ann.Status)
		}
		if ann.AIReply != "已处理批注" {
			t.Fatalf("annotation %s reply=%q", ann.ID, ann.AIReply)
		}
	}
}
