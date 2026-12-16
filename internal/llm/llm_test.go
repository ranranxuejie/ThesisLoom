package llm

import "testing"

func TestNormalizeModelPreservesCustomIDs(t *testing.T) {
	for _, prov := range []string{"base_url", "openrouter", "anthropic"} {
		m, coerced := NormalizeModelByProvider(prov, "DeepSeek-V4.1-Flash")
		if coerced || m != "DeepSeek-V4.1-Flash" {
			t.Fatalf("expected custom model preserved for %s, got %q (coerced=%v)", prov, m, coerced)
		}
	}
	m, coerced := NormalizeModelByProvider("doubao", "unknown-model")
	if !coerced || m != "doubao-seed-2-0-pro-260215" {
		t.Fatalf("expected fallback for doubao, got %q", m)
	}
}

func TestOpenAIStreamToolCallAccumulator(t *testing.T) {
	acc := NewOpenAIStreamToolCallAccumulator()
	acc.FeedChunk(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{
		"tool_calls": []any{map[string]any{"index": 0, "id": "call_1", "function": map[string]any{"name": "search_open", "arguments": `{"query":`}}},
	}}}})
	acc.FeedChunk(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "tool_calls",
		"delta": map[string]any{
			"tool_calls": []any{map[string]any{"index": 0, "function": map[string]any{"name": "alex", "arguments": `"rl traffic"}`}}},
		},
	}}})
	calls := acc.Build()
	if len(calls) != 1 || calls[0].Name != "search_openalex" || calls[0].Arguments["query"] != "rl traffic" {
		t.Fatalf("unexpected accumulated calls: %+v", calls)
	}
}

func TestAnthropicRequestPartsAndSanitizeSSE(t *testing.T) {
	msgs := []map[string]any{
		{"role": "system", "content": "Be brief"},
		{"role": "user", "content": "Hi"},
		{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
			"id": "call_a", "function": map[string]any{"name": "verify_citation", "arguments": `{"doc_id":"d1"}`},
		}}},
		{"role": "tool", "tool_call_id": "call_a", "content": `{"ok":true}`},
	}
	sys, anthMsgs, anthTools, _ := ToAnthropicRequestParts(msgs, []map[string]any{{
		"name": "verify_citation", "description": "verify", "parameters": map[string]any{"type": "object"},
	}}, "auto")
	if sys != "Be brief" || len(anthMsgs) != 3 || len(anthTools) != 1 {
		t.Fatalf("unexpected anthropic conversion: sys=%q msgs=%d tools=%d", sys, len(anthMsgs), len(anthTools))
	}
	cleaned := SanitizeSSELeakage("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\" World\"}}]}\n\ndata: [DONE]\n")
	if cleaned != "Hello World" {
		t.Fatalf("expected 'Hello World', got %q", cleaned)
	}
}
