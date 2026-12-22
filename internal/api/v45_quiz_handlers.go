package api

import (
	"net/http"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/swarm"
)

func handleV45QuizPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if p != "/api/v4/quiz/submit" {
		return false
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	quizID := strings.TrimSpace(asStr(payload["quiz_id"]))
	if quizID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "quiz_id 不能为空"})
		return true
	}
	answers, _ := payload["answers"].(map[string]any)
	if answers == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "answers 不能为空"})
		return true
	}

	var updated swarm.QuizRequest
	status := http.StatusOK
	message := ""
	_, err := swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
		idx := -1
		for i := range bb.Quizzes {
			if bb.Quizzes[i].ID == quizID {
				idx = i
				break
			}
		}
		if idx < 0 {
			status = http.StatusNotFound
			message = "这组选择题不存在或已被清理"
			return nil
		}
		q := &bb.Quizzes[idx]
		if q.Status != "pending" {
			status = http.StatusConflict
			if q.Status == "answered" {
				message = "这组选择题已经提交过了"
			} else {
				message = "这组选择题已失效，请让助手重新出题"
			}
			return nil
		}
		normalized, score, gradeErr := swarm.GradeQuiz(*q, answers)
		if gradeErr != nil {
			status = http.StatusBadRequest
			message = gradeErr.Error()
			return nil
		}
		now := time.Now().UTC().Format(time.RFC3339)
		q.Answers = normalized
		q.Score = score
		q.Total = len(q.Questions)
		q.Status = "answered"
		q.AnsweredAt = now
		q.UpdatedAt = now
		updated = *q
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": err.Error()})
		return true
	}
	if status != http.StatusOK {
		writeJSON(w, status, map[string]any{"ok": false, "message": message})
		return true
	}
	swarm.DefaultManager.Events.Publish(events.Event{
		Project: slug, Type: "quiz_answered", Agent: "LeadArchitect",
		Message: "随堂自测已判分",
		Data:    map[string]any{"quiz": updated, "score": updated.Score, "total": updated.Total},
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "quiz": updated, "score": updated.Score, "total": updated.Total,
	})
	return true
}
