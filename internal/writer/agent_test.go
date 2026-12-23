package writer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"thesisloom/internal/llm"
)

// stubLLM 是一个 OpenAI 兼容的 SSE 假模型：按调用次数返回脚本化响应，
// 并记录每次请求体，方便断言「系统提示里有没有规范、用户上下文里有没有附件」。
type stubLLM struct {
	mu       sync.Mutex
	calls    int
	requests []map[string]any
	respond  func(call int) (int, string)
}

func newStubLLM(t *testing.T, respond func(call int) (int, string)) (*stubLLM, *httptest.Server) {
	t.Helper()
	s := &stubLLM{respond: respond}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		call := s.calls
		s.calls++
		s.requests = append(s.requests, body)
		s.mu.Unlock()
		code, payload := s.respond(call)
		if code != 0 && code != http.StatusOK {
			http.Error(w, payload, code)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(srv.Close)
	return s, srv
}

func sseToolCall(callID, name string, args map[string]any) string {
	raw, _ := json.Marshal(args)
	chunk := map[string]any{
		"id": "chunk", "object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": 0,
			"delta": map[string]any{"tool_calls": []any{map[string]any{
				"index": 0, "id": callID, "type": "function",
				"function": map[string]any{"name": name, "arguments": string(raw)},
			}}},
			"finish_reason": "tool_calls",
		}},
	}
	b, _ := json.Marshal(chunk)
	return "data: " + string(b) + "\n\ndata: [DONE]\n\n"
}

func sseContent(text string) string {
	chunk := map[string]any{
		"id": "chunk", "object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": 0, "delta": map[string]any{"content": text}, "finish_reason": "stop",
		}},
	}
	b, _ := json.Marshal(chunk)
	return "data: " + string(b) + "\n\ndata: [DONE]\n\n"
}

// systemText / userText 从记录的请求体里取出 system / user 消息文本。
func messageText(body map[string]any, role string) string {
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok {
			continue
		}
		if r, _ := mm["role"].(string); r != role {
			continue
		}
		s, _ := mm["content"].(string)
		return s
	}
	return ""
}

func newTestDocument() *Document {
	return FromSections("测试论文", []Section{{
		ID: "intro", Title: "1. Introduction", Order: 1,
		Content: "## Background\n已有的一段背景文字。",
	}})
}

func firstParagraphBlockID(doc *Document) string {
	for _, b := range doc.Blocks {
		if b.Level == 0 && strings.TrimSpace(b.Content) != "" {
			return b.ID
		}
	}
	return ""
}

func TestRunWritesBlockThroughTools(t *testing.T) {
	doc := newTestDocument()
	target := firstParagraphBlockID(doc)
	if target == "" {
		t.Fatalf("测试文档没有可写段落块: %+v", doc.Blocks)
	}
	const newProse = "新写的正文段落：在 CWRU 数据集上，基线准确率为 91.4%，与原始实验记录一致。"
	stub, srv := newStubLLM(t, func(call int) (int, string) {
		switch call {
		case 0:
			return 0, sseToolCall("call_read", "read_block", map[string]any{"block_id": target})
		case 1:
			return 0, sseToolCall("call_write", "write_block", map[string]any{"block_id": target, "text": newProse})
		default:
			return 0, sseToolCall("call_finish", "finish", map[string]any{"summary": "已完成引言段落写作"})
		}
	})

	req := &Request{
		Goal:        "把引言背景写完整",
		Constraints: "保留所有实验数字",
		Document:    doc,
		Targets:     []string{target},
		Pack: ContextPack{
			Title:        "测试论文",
			Language:     "中文",
			Mode:         "drafting",
			Materials:    "F1 = 91.4%，随机种子 42。",
			Standards:    "<Writing_Standards>王教授改稿套路：先结论后证据</Writing_Standards>",
			Attachments:  "### data_notes.md（md，120 字，id=att_1）\n摘要: CWRU 数据集划分\n正文（已截断）:\n准确率 91.4%。",
			CitationKeys: []string{"li2025"},
		},
		BaseReq: llm.CallRequest{
			Provider: "base_url", BaseURL: srv.URL, APIKey: "test",
			Model: "stub-model", MaxRetries: -1,
		},
		Model:    "stub-model",
		MaxSteps: 5,
		MaxOut:   2000,
	}
	res, err := Run(context.Background(), req)
	if err != nil {
		t.Fatalf("Run 失败: %v", err)
	}
	if res.Applied != 1 {
		t.Fatalf("应写入 1 个块，实际 %d（errors=%v）", res.Applied, res.Errors)
	}
	if res.Steps != 3 {
		t.Fatalf("应经过 3 步（读→写→finish），实际 %d", res.Steps)
	}
	if !strings.Contains(res.Summary, "已完成") {
		t.Fatalf("finish 摘要未回传: %q", res.Summary)
	}
	if b := doc.FindBlock(target); b == nil || !strings.Contains(b.Content, "91.4%") {
		t.Fatalf("文档块未被写入: %+v", b)
	}
	if !strings.Contains(doc.Markdown(), "91.4%") {
		t.Fatalf("Markdown 渲染未包含写入内容")
	}

	// 系统提示必须带「已启用写作规范」，用户上下文必须带选中附件正文
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.requests) < 1 {
		t.Fatalf("没有记录到请求")
	}
	sys := messageText(stub.requests[0], "system")
	if !strings.Contains(sys, "Enabled writing standards") || !strings.Contains(sys, "王教授改稿套路") {
		t.Fatalf("系统提示未注入写作规范: %q", sys)
	}
	user := messageText(stub.requests[0], "user")
	if !strings.Contains(user, "91.4%") || !strings.Contains(user, "data_notes.md") {
		t.Fatalf("用户上下文未注入选中附件: %q", user)
	}
	if !strings.Contains(user, "li2025") {
		t.Fatalf("用户上下文未列出允许的引用键: %q", user)
	}
}

func TestRunSurvivesLLMError(t *testing.T) {
	doc := newTestDocument()
	target := firstParagraphBlockID(doc)
	_, srv := newStubLLM(t, func(call int) (int, string) {
		return http.StatusInternalServerError, "boom"
	})
	req := &Request{
		Goal:     "写一节",
		Document: doc,
		Targets:  []string{target},
		BaseReq: llm.CallRequest{
			Provider: "base_url", BaseURL: srv.URL, APIKey: "test",
			Model: "stub-model", MaxRetries: -1,
		},
		Model:    "stub-model",
		MaxSteps: 3,
	}
	res, err := Run(context.Background(), req)
	if err != nil {
		t.Fatalf("Run 不应把模型错误升级为 error（由调用方决定如何处理）: %v", err)
	}
	if len(res.Errors) == 0 {
		t.Fatalf("模型失败应记录到 res.Errors")
	}
	if res.Applied != 0 {
		t.Fatalf("失败时不应写入块，实际 %d", res.Applied)
	}
}

func TestRunNudgesPlainTextBackToToolProtocol(t *testing.T) {
	doc := newTestDocument()
	target := firstParagraphBlockID(doc)
	const newProse = "补写的实验段：nRMSE 为 0.0418，与原始材料一致。"
	stub, srv := newStubLLM(t, func(call int) (int, string) {
		switch call {
		case 0:
			// A real failure mode observed from some models: answer with a
			// plan in plain text instead of calling any tool.
			return 0, sseContent("Let me read the target block first, then write the section.")
		case 1:
			return 0, sseToolCall("call_write", "write_block", map[string]any{"block_id": target, "text": newProse})
		default:
			return 0, sseToolCall("call_finish", "finish", map[string]any{"summary": "已补写"})
		}
	})
	res, err := Run(context.Background(), &Request{
		Goal: "补写实验段", Document: doc, Targets: []string{target},
		BaseReq: llm.CallRequest{
			Provider: "base_url", BaseURL: srv.URL, APIKey: "test",
			Model: "stub-model", MaxRetries: -1,
		},
		Model: "stub-model", MaxSteps: 6, MaxOut: 1000,
	})
	if err != nil {
		t.Fatalf("Run 失败: %v", err)
	}
	if res.Applied != 1 || res.Steps != 3 {
		t.Fatalf("应提醒后用工具写入并 finish：applied=%d steps=%d errors=%v", res.Applied, res.Steps, res.Errors)
	}
	if b := doc.FindBlock(target); b == nil || !strings.Contains(b.Content, "0.0418") {
		t.Fatalf("提醒后目标块仍未写入: %+v", b)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.requests) < 2 {
		t.Fatalf("未发起第二次请求")
	}
	raw, _ := json.Marshal(stub.requests[1])
	if !strings.Contains(string(raw), "returned no tool call") {
		t.Fatalf("第二次请求未包含工具协议纠正提示: %s", string(raw))
	}
}

func TestRunRequiresDocument(t *testing.T) {
	if _, err := Run(context.Background(), &Request{}); err == nil {
		t.Fatalf("nil document 应返回错误")
	}
}

func TestWriterPromptKeepsFigurePlaceholderCapability(t *testing.T) {
	p := writerSystemPrompt()
	if strings.Contains(p, "never write AI drawing prompts") {
		t.Fatalf("figure placeholder/AI prompt capability must not be forbidden")
	}
	for _, want := range []string{"structured placeholder block", "AI drawing prompt", "remind the user to add the figure"} {
		if !strings.Contains(p, want) {
			t.Fatalf("writer prompt missing figure-placeholder instruction %q", want)
		}
	}
}

func TestProposeStructureParsesJSON(t *testing.T) {
	_, srv := newStubLLM(t, func(call int) (int, string) {
		return 0, sseContent(`{"sections":[{"title":"引言","intent":"说明问题"},{"title":"方法","intent":"给出机制"}]}`)
	})
	specs, err := ProposeStructure(context.Background(), llm.CallRequest{
		Provider: "base_url", BaseURL: srv.URL, APIKey: "test", Model: "stub-model", MaxRetries: -1,
	}, "stub-model", "标题", "材料内容", "中文")
	if err != nil {
		t.Fatalf("ProposeStructure 失败: %v", err)
	}
	if len(specs) != 2 || specs[0].Title != "引言" || specs[1].Intent != "给出机制" {
		t.Fatalf("结构解析异常: %+v", specs)
	}
}
