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

func TestParseQuizQuestionsNormalizes(t *testing.T) {
	raw := []any{
		map[string]any{
			"title": "IEEE 摘要不得包含什么？",
			"options": []any{
				map[string]any{"value": "cite", "label": "文献引用", "desc": "摘要正文内不引用文献"},
				map[string]any{"value": "data", "label": "实验数值"},
				map[string]any{"value": "method", "label": "方法名称"},
			},
			"answer":      "A",
			"explanation": "IEEE 期刊摘要通常不引用文献，引用应放在正文。",
		},
		map[string]any{
			"id":      "q1",
			"title":   "图注与表题的位置？",
			"options": []any{"图注在下、表题在上", "图注在上、表题在下"},
			"answer":  "图注在下、表题在上",
			"reason":  "IEEE 排版惯例是图注在图下、表题在表上。",
		},
		map[string]any{
			"id":          "q1",
			"question":    "以下哪项是规范引用？",
			"options":     []any{map[string]any{"label": "按出现顺序编号并给全要素"}, map[string]any{"label": "加入无关论文凑数"}},
			"correct":     "A",
			"explanation": "参考文献应真实、相关，并按正文出现顺序编号。",
		},
	}
	qs, err := parseQuizQuestions(raw)
	if err != nil {
		t.Fatalf("parseQuizQuestions failed: %v", err)
	}
	if len(qs) != 3 {
		t.Fatalf("expected 3 questions, got %d", len(qs))
	}
	if qs[0].ID != "q_1" || qs[1].ID != "q1" || qs[2].ID != "q1_2" {
		t.Fatalf("unexpected normalized ids: %q %q %q", qs[0].ID, qs[1].ID, qs[2].ID)
	}
	if qs[0].Answer != "cite" {
		t.Fatalf("answer A should resolve to option value cite, got %q", qs[0].Answer)
	}
	if qs[1].Options[0].Value != "A" || qs[1].Answer != "A" {
		t.Fatalf("string options should get letter values: %+v", qs[1].Options)
	}
	if qs[2].Options[0].Value != "A" || qs[2].Answer != "A" {
		t.Fatalf("missing option value should default to letter: %+v", qs[2].Options)
	}
	if !strings.Contains(qs[1].Explanation, "图注") {
		t.Fatalf("reason alias should populate explanation: %q", qs[1].Explanation)
	}
}

func TestParseQuizQuestionsRejectsInvalidInput(t *testing.T) {
	validQuestion := func() map[string]any {
		return map[string]any{
			"id": "q1", "title": "题干",
			"options": []any{
				map[string]any{"value": "A", "label": "甲"},
				map[string]any{"value": "B", "label": "乙"},
			},
			"answer": "A", "explanation": "解析",
		}
	}
	cases := []struct {
		name string
		raw  any
		want string
	}{
		{name: "empty", raw: []any{}, want: "non-empty"},
		{name: "too many", raw: make([]any, quizMaxQuestions+1), want: "at most"},
		{name: "missing title", raw: []any{func() map[string]any {
			q := validQuestion()
			delete(q, "title")
			return q
		}()}, want: "title is required"},
		{name: "one option", raw: []any{func() map[string]any {
			q := validQuestion()
			q["options"] = []any{"只有一个选项"}
			return q
		}()}, want: "2-6 options"},
		{name: "bad answer", raw: []any{func() map[string]any {
			q := validQuestion()
			q["answer"] = "C"
			return q
		}()}, want: "does not match"},
		{name: "missing explanation", raw: []any{func() map[string]any {
			q := validQuestion()
			delete(q, "explanation")
			return q
		}()}, want: "explanation is required"},
		{name: "duplicate option values", raw: []any{func() map[string]any {
			q := validQuestion()
			q["options"] = []any{
				map[string]any{"value": "A", "label": "甲"},
				map[string]any{"value": "a", "label": "乙"},
			}
			return q
		}()}, want: "duplicate value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseQuizQuestions(tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestGradeQuiz(t *testing.T) {
	quiz := QuizRequest{Questions: []QuizQuestion{
		{ID: "q1", Answer: "cite", Options: []QuizOption{{Value: "cite", Label: "文献引用"}, {Value: "data", Label: "实验数值"}}},
		{ID: "q2", Answer: "A", Options: []QuizOption{{Value: "A", Label: "图注在下"}, {Value: "B", Label: "图注在上"}}},
		{ID: "q3", Answer: "full", Options: []QuizOption{{Value: "full", Label: "给全要素"}, {Value: "decor", Label: "装饰性引用"}}},
	}}
	normalized, score, err := GradeQuiz(quiz, map[string]any{
		"q1": "文献引用", // by label
		"q2": "b",    // by letter (case-insensitive)
		"q3": "full", // by value
	})
	if err != nil {
		t.Fatalf("GradeQuiz failed: %v", err)
	}
	if score != 2 {
		t.Fatalf("expected score 2, got %d", score)
	}
	if normalized["q1"] != "cite" || normalized["q2"] != "B" || normalized["q3"] != "full" {
		t.Fatalf("unexpected normalized answers: %+v", normalized)
	}
	if _, _, err := GradeQuiz(quiz, map[string]any{"q1": "cite", "q2": "A"}); err == nil || !strings.Contains(err.Error(), "尚未作答") {
		t.Fatalf("expected missing answer error, got %v", err)
	}
	if _, _, err := GradeQuiz(quiz, map[string]any{"q1": "cite", "q2": "Z", "q3": "full"}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected invalid answer error, got %v", err)
	}
	if _, _, err := GradeQuiz(quiz, map[string]any{"q1": []any{"cite", "data"}, "q2": "A", "q3": "full"}); err == nil {
		t.Fatalf("expected multi-answer array to be rejected")
	}
}

func TestAskUserQuizToolStoresPendingQuiz(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	m := NewManager()
	args := map[string]any{
		"title": "摘要规范自测",
		"intro": "先做一组小题，提交后会立即判分。",
		"questions": []any{map[string]any{
			"id": "q1", "title": "IEEE 摘要是否可以引用文献？",
			"options": []any{
				map[string]any{"value": "A", "label": "不可以"},
				map[string]any{"value": "B", "label": "必须引用"},
			},
			"answer": "A", "explanation": "摘要通常不引用文献。",
		}},
	}
	strArg := func(k, def string) string {
		if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
		return def
	}
	handled, out := m.execV45LeadTool(context.Background(), "quiz_tool_test", "ask_user_quiz", args, strArg, llm.CallRequest{}, "")
	if !handled {
		t.Fatalf("ask_user_quiz was not handled")
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("tool output is not JSON: %v %s", err, out)
	}
	if ok, _ := result["ok"].(bool); !ok {
		t.Fatalf("ask_user_quiz failed: %s", out)
	}
	if result["status"] != "pending" || result["question_count"] != float64(1) {
		t.Fatalf("unexpected tool result: %v", result)
	}
	bb, err := LoadBlackboard("quiz_tool_test")
	if err != nil {
		t.Fatalf("load blackboard failed: %v", err)
	}
	if len(bb.Quizzes) != 1 || bb.Quizzes[0].Status != "pending" {
		t.Fatalf("pending quiz was not persisted: %+v", bb.Quizzes)
	}
	if bb.Quizzes[0].Title != "摘要规范自测" || bb.Quizzes[0].Total != 1 {
		t.Fatalf("unexpected quiz metadata: %+v", bb.Quizzes[0])
	}
	if bb.Quizzes[0].Questions[0].Answer != "A" {
		t.Fatalf("unexpected normalized answer: %+v", bb.Quizzes[0].Questions[0])
	}
	if !strings.Contains(out, "intro") {
		t.Fatalf("tool result should include intro for the assistant reply: %s", out)
	}
}

func TestRunLeadTurnPausesForQuiz(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		raw, _ := json.Marshal(map[string]any{
			"title": "写作规范自测",
			"intro": "我出了 1 道题，点击选项即可作答。",
			"questions": []any{map[string]any{
				"id": "q1", "title": "图注应该放在哪里？",
				"options": []any{
					map[string]any{"value": "A", "label": "图下方"},
					map[string]any{"value": "B", "label": "图上方"},
				},
				"answer": "A", "explanation": "IEEE 期刊图注在图下方。",
			}},
		})
		chunk, _ := json.Marshal(map[string]any{
			"id": "chunk", "object": "chat.completion.chunk",
			"choices": []any{map[string]any{
				"index": 0,
				"delta": map[string]any{"tool_calls": []any{map[string]any{
					"index": 0, "id": "call_quiz", "type": "function",
					"function": map[string]any{"name": "ask_user_quiz", "arguments": string(raw)},
				}}},
				"finish_reason": "tool_calls",
			}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	mgr := NewManager()
	bb, err := mgr.RunLeadChatTurn(context.Background(), "quiz_turn_test", "给我出几道可以交互的选择题", RuntimeOverrides{
		Provider: "base_url", BaseURL: srv.URL, APIKey: "test", Model: "stub-model",
	})
	if err != nil {
		t.Fatalf("RunLeadChatTurn failed: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected the turn to pause after one model call, got %d calls", calls)
	}
	if len(bb.Quizzes) != 1 || bb.Quizzes[0].Status != "pending" {
		t.Fatalf("expected one pending quiz, got %+v", bb.Quizzes)
	}
	if bb.Quizzes[0].MessageID == "" {
		t.Fatalf("pending quiz should be linked to the assistant message")
	}
	if len(bb.ChatHistory) != 2 || bb.ChatHistory[1].Role != "assistant" {
		t.Fatalf("expected user + assistant messages, got %+v", bb.ChatHistory)
	}
	if bb.ChatHistory[1].ID != bb.Quizzes[0].MessageID {
		t.Fatalf("quiz message_id %q does not match assistant message %q", bb.Quizzes[0].MessageID, bb.ChatHistory[1].ID)
	}
	if bb.ChatHistory[1].Content != "我出了 1 道题，点击选项即可作答。" {
		t.Fatalf("assistant reply should use the quiz intro, got %q", bb.ChatHistory[1].Content)
	}
}

func sseQuizContent(text string) string {
	chunk, _ := json.Marshal(map[string]any{
		"id": "chunk", "object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": 0, "delta": map[string]any{"content": text}, "finish_reason": "stop",
		}},
	})
	return "data: " + string(chunk) + "\n\ndata: [DONE]\n\n"
}

func sseQuizToolCall() string {
	raw, _ := json.Marshal(map[string]any{
		"title": "写作规范自测",
		"intro": "我准备了 2 道题，点击选项即可作答。",
		"questions": []any{
			map[string]any{
				"id": "q1", "title": "图注应该放在哪里？",
				"options": []any{
					map[string]any{"value": "A", "label": "图下方"},
					map[string]any{"value": "B", "label": "图上方"},
				},
				"answer": "A", "explanation": "IEEE 期刊图注在图下方。",
			},
			map[string]any{
				"id": "q2", "title": "摘要是否应引用文献？",
				"options": []any{
					map[string]any{"value": "A", "label": "不应引用"},
					map[string]any{"value": "B", "label": "必须引用"},
				},
				"answer": "A", "explanation": "IEEE 摘要通常不引用文献。",
			},
		},
	})
	chunk, _ := json.Marshal(map[string]any{
		"id": "chunk", "object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": 0,
			"delta": map[string]any{"tool_calls": []any{map[string]any{
				"index": 0, "id": "call_quiz", "type": "function",
				"function": map[string]any{"name": "ask_user_quiz", "arguments": string(raw)},
			}}},
			"finish_reason": "tool_calls",
		}},
	})
	return "data: " + string(chunk) + "\n\ndata: [DONE]\n\n"
}

func TestRunLeadTurnNudgesPlaintextQuizToTool(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if calls == 1 {
			plain := "第 1 题 图注应该放在哪里？\nA. 图下方\nB. 图上方\n第 2 题 摘要是否应引用文献？\nA. 不应引用\nB. 必须引用"
			_, _ = w.Write([]byte(sseQuizContent(plain)))
			return
		}
		_, _ = w.Write([]byte(sseQuizToolCall()))
	}))
	defer srv.Close()

	mgr := NewManager()
	bb, err := mgr.RunLeadChatTurn(context.Background(), "quiz_nudge_test", "给我出几道可以交互的选择题", RuntimeOverrides{
		Provider: "base_url", BaseURL: srv.URL, APIKey: "test", Model: "stub-model",
	})
	if err != nil {
		t.Fatalf("RunLeadChatTurn failed: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected a single nudge and a second model call, got %d calls", calls)
	}
	if len(bb.Quizzes) != 1 || bb.Quizzes[0].Status != "pending" {
		t.Fatalf("expected the nudged tool call to create a pending quiz, got %+v", bb.Quizzes)
	}
	if len(bb.ChatHistory) != 2 {
		t.Fatalf("expected user + final assistant message, got %d", len(bb.ChatHistory))
	}
	last := bb.ChatHistory[len(bb.ChatHistory)-1]
	if strings.Contains(last.Content, "A. 图下方") || strings.Contains(last.Content, "第 1 题") {
		t.Fatalf("plaintext quiz should not survive as the final reply: %q", last.Content)
	}
	if !strings.Contains(last.Content, "2 道题") {
		t.Fatalf("final reply should be the quiz intro, got %q", last.Content)
	}
}

func TestQuizIntentDetection(t *testing.T) {
	if !wantsInteractiveQuiz("给我出几道可以交互的选择题") {
		t.Fatalf("expected quiz intent to match")
	}
	if !wantsInteractiveQuiz("考考我写作规范") {
		t.Fatalf("expected self-test intent to match")
	}
	if wantsInteractiveQuiz("请总结这一节的写作思路") {
		t.Fatalf("normal writing request should not be treated as a quiz")
	}
	plain := "第 1 题 题干\nA. 甲\nB. 乙\n第 2 题 题干\nA. 丙\nB. 丁"
	if !looksLikePlaintextQuiz(plain) {
		t.Fatalf("expected plaintext quiz to be detected")
	}
	markdownPlain := "### 第 1 题 题干\n- **A.** 甲\n- **B.** 乙\n- **C.** 丙\n- **D.** 丁"
	if !looksLikePlaintextQuiz(markdownPlain) {
		t.Fatalf("expected markdown-formatted plaintext quiz to be detected")
	}
	if looksLikePlaintextQuiz("普通回答\nA. 第一点\nB. 第二点") {
		t.Fatalf("a short A/B list should not be treated as a plaintext quiz")
	}
}
