package api

import (
	"net/http"
	"strings"
	"testing"

	"thesisloom/internal/swarm"
)

func seedQuizForTest(t *testing.T, quiz swarm.QuizRequest) {
	t.Helper()
	_, err := swarm.DefaultManager.WithBlackboard("demo_v4", func(bb *swarm.Blackboard) error {
		bb.Quizzes = append(bb.Quizzes, quiz)
		return nil
	})
	if err != nil {
		t.Fatalf("seed quiz failed: %v", err)
	}
}

func TestQuizSubmitGradesAndPersists(t *testing.T) {
	h := newV4TestHandler(t)
	seedQuizForTest(t, swarm.QuizRequest{
		ID: "quiz_grade", Title: "写作规范自测", Status: "pending",
		Total: 3, CreatedAt: "2026-12-22T09:00:00+08:00",
		Questions: []swarm.QuizQuestion{
			{
				ID: "q1", Title: "摘要能否引用文献？", Answer: "A",
				Options:     []swarm.QuizOption{{Value: "A", Label: "不应引用"}, {Value: "B", Label: "必须引用"}},
				Explanation: "IEEE 摘要通常不含文献引用。",
			},
			{
				ID: "q2", Title: "图注位置？", Answer: "A",
				Options:     []swarm.QuizOption{{Value: "A", Label: "图下"}, {Value: "B", Label: "图上"}},
				Explanation: "图注在图下。",
			},
			{
				ID: "q3", Title: "参考文献应如何编号？", Answer: "order",
				Options:     []swarm.QuizOption{{Value: "order", Label: "按出现顺序"}, {Value: "random", Label: "随机"}},
				Explanation: "按正文出现顺序编号。",
			},
		},
	})

	body := `{"project":"demo_v4","quiz_id":"quiz_grade","answers":{"q1":"A","q2":"B","q3":"按出现顺序"}}`
	rec := postJSON(t, h, "/api/v4/quiz/submit", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("submit quiz failed: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeRecJSON(t, rec)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("submit did not return ok: %s", rec.Body.String())
	}
	if got := toInt(out["score"]); got != 2 {
		t.Fatalf("expected score 2, got %d", got)
	}
	if got := toInt(out["total"]); got != 3 {
		t.Fatalf("expected total 3, got %d", got)
	}
	quiz, _ := out["quiz"].(map[string]any)
	if quiz["status"] != "answered" {
		t.Fatalf("expected answered status, got %v", quiz["status"])
	}
	if quiz["answered_at"] == "" {
		t.Fatalf("answered_at should be populated")
	}
	answers, _ := quiz["answers"].(map[string]any)
	if answers["q1"] != "A" || answers["q2"] != "B" || answers["q3"] != "order" {
		t.Fatalf("answers were not normalized: %v", answers)
	}

	// Persisted in the workspace payload.
	rec = getJSON(t, h, "/api/v3/workspace?project=demo_v4")
	if rec.Code != http.StatusOK {
		t.Fatalf("workspace failed: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"status":"answered"`) || !strings.Contains(rec.Body.String(), `"score":2`) {
		t.Fatalf("answered quiz was not persisted: %s", rec.Body.String())
	}

	// A submitted quiz cannot be graded twice.
	rec = postJSON(t, h, "/api/v4/quiz/submit", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate submit, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestQuizSubmitValidation(t *testing.T) {
	h := newV4TestHandler(t)
	seedQuizForTest(t, swarm.QuizRequest{
		ID: "quiz_validation", Title: "校验", Status: "pending", Total: 1,
		CreatedAt: "2026-12-22T09:00:00+08:00",
		Questions: []swarm.QuizQuestion{{
			ID: "q1", Title: "单选题", Answer: "A",
			Options:     []swarm.QuizOption{{Value: "A", Label: "甲"}, {Value: "B", Label: "乙"}},
			Explanation: "甲正确。",
		}},
	})

	cases := []struct {
		name string
		body string
		code int
		want string
	}{
		{name: "missing answers", body: `{"project":"demo_v4","quiz_id":"quiz_validation"}`, code: 400, want: "answers"},
		{name: "missing question", body: `{"project":"demo_v4","quiz_id":"quiz_validation","answers":{}}`, code: 400, want: "尚未作答"},
		{name: "invalid option", body: `{"project":"demo_v4","quiz_id":"quiz_validation","answers":{"q1":"Z"}}`, code: 400, want: "does not match"},
		{name: "unknown quiz", body: `{"project":"demo_v4","quiz_id":"not_found","answers":{"q1":"A"}}`, code: 404, want: "不存在"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, h, "/api/v4/quiz/submit", tc.body)
			if rec.Code != tc.code {
				t.Fatalf("expected %d, got %d: %s", tc.code, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("expected response to contain %q, got %s", tc.want, rec.Body.String())
			}
		})
	}

	// Invalid attempts must not consume the quiz; a valid answer still succeeds.
	rec := postJSON(t, h, "/api/v4/quiz/submit", `{"project":"demo_v4","quiz_id":"quiz_validation","answers":{"q1":"B"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid submit after invalid attempts failed: %d %s", rec.Code, rec.Body.String())
	}
	if got := toInt(decodeRecJSON(t, rec)["score"]); got != 0 {
		t.Fatalf("expected score 0 for wrong answer, got %d", got)
	}
}
