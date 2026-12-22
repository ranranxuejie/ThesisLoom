package swarm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const (
	quizMaxQuestions = 12
	quizMinOptions   = 2
	quizMaxOptions   = 6
	quizLetters      = "ABCDEF"
)

var (
	quizIntentRe     = regexp.MustCompile(`(?i)(选择题|单项选择|多项选择|随堂测|随堂测验|自测|考考我|测验|quiz|出.{0,6}题)`)
	quizOptionLineRe = regexp.MustCompile(`(?m)^\s*(?:[-*]\s+)?(?:\*\*)?[A-FＡ-Ｆ](?:\*\*)?\s*[.、:：)）]\s*(?:\*\*)?\s*\S`)
	quizQuestionRe   = regexp.MustCompile(`(?m)(^\s*(?:#{1,4}\s+)?(?:[-*]\s+)?(?:\*\*)?\s*(第\s*\d+\s*题|Q\s*\d+|\d+\s*[.、:：)）])|题[:：])`)
)

func wantsInteractiveQuiz(userText string) bool {
	return quizIntentRe.MatchString(userText)
}

func looksLikePlaintextQuiz(text string) bool {
	options := len(quizOptionLineRe.FindAllString(text, -1))
	questions := len(quizQuestionRe.FindAllString(text, -1))
	return (options >= 4 && questions >= 1) || (options >= 2 && questions >= 2)
}

func hasToolRecord(records []ToolCallRecord, name string) bool {
	for _, record := range records {
		if record.Tool == name && record.Status != "failed" {
			return true
		}
	}
	return false
}

func quizLetter(index int) string {
	if index >= 0 && index < len(quizLetters) {
		return string(quizLetters[index])
	}
	return fmt.Sprintf("%d", index+1)
}

// quizText extracts a trimmed string from JSON-like tool arguments.
func quizText(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return strings.TrimSpace(x.String())
	default:
		return ""
	}
}

func firstQuizText(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if s := quizText(m[key]); s != "" {
			return s
		}
	}
	return ""
}

func parseQuizOptions(raw any) ([]QuizOption, error) {
	if s, ok := raw.(string); ok {
		var decoded []any
		if json.Unmarshal([]byte(s), &decoded) == nil {
			raw = decoded
		}
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("options must be an array")
	}
	if len(arr) < quizMinOptions || len(arr) > quizMaxOptions {
		return nil, fmt.Errorf("each question needs %d-%d options", quizMinOptions, quizMaxOptions)
	}
	out := make([]QuizOption, 0, len(arr))
	seenValues := make(map[string]bool, len(arr))
	for i, item := range arr {
		var opt QuizOption
		switch v := item.(type) {
		case string:
			opt.Label = strings.TrimSpace(v)
			opt.Value = quizLetter(i)
		case map[string]any:
			opt.Label = firstQuizText(v, "label", "text", "title")
			opt.Value = quizText(v["value"])
			if opt.Value == "" {
				opt.Value = quizLetter(i)
			}
			opt.Desc = firstQuizText(v, "desc", "description")
		default:
			return nil, fmt.Errorf("option %d must be a string or object", i+1)
		}
		if opt.Label == "" {
			return nil, fmt.Errorf("option %d: label is required", i+1)
		}
		if len([]rune(opt.Label)) > 1000 {
			return nil, fmt.Errorf("option %d: label is too long", i+1)
		}
		if len([]rune(opt.Value)) > 120 {
			return nil, fmt.Errorf("option %d: value is too long", i+1)
		}
		if len([]rune(opt.Desc)) > 1000 {
			return nil, fmt.Errorf("option %d: desc is too long", i+1)
		}
		key := strings.ToLower(opt.Value)
		if seenValues[key] {
			return nil, fmt.Errorf("option %d: duplicate value %q", i+1, opt.Value)
		}
		seenValues[key] = true
		out = append(out, opt)
	}
	return out, nil
}

func parseQuizQuestions(raw any) ([]QuizQuestion, error) {
	if s, ok := raw.(string); ok {
		var decoded []any
		if json.Unmarshal([]byte(s), &decoded) == nil {
			raw = decoded
		}
	}
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, fmt.Errorf("questions must be a non-empty array")
	}
	if len(arr) > quizMaxQuestions {
		return nil, fmt.Errorf("at most %d questions are allowed per quiz", quizMaxQuestions)
	}
	out := make([]QuizQuestion, 0, len(arr))
	seenIDs := make(map[string]bool, len(arr))
	for i, item := range arr {
		mp, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("question %d must be an object", i+1)
		}
		title := firstQuizText(mp, "title", "question", "stem")
		if title == "" {
			return nil, fmt.Errorf("question %d: title is required", i+1)
		}
		if len([]rune(title)) > 4000 {
			return nil, fmt.Errorf("question %d: title is too long", i+1)
		}
		id := quizText(mp["id"])
		if id == "" {
			id = fmt.Sprintf("q_%d", i+1)
		}
		if len([]rune(id)) > 80 {
			return nil, fmt.Errorf("question %d: id is too long", i+1)
		}
		if seenIDs[id] {
			base := id
			for n := 2; seenIDs[id]; n++ {
				id = fmt.Sprintf("%s_%d", base, n)
			}
		}
		seenIDs[id] = true

		options, err := parseQuizOptions(mp["options"])
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
		answerRaw := firstQuizText(mp, "answer", "correct", "correct_answer")
		if answerRaw == "" {
			return nil, fmt.Errorf("question %d: answer is required", i+1)
		}
		answer, err := canonicalQuizAnswer(QuizQuestion{Options: options}, answerRaw)
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
		explanation := firstQuizText(mp, "explanation", "rationale", "reason")
		if explanation == "" {
			return nil, fmt.Errorf("question %d: explanation is required", i+1)
		}
		if len([]rune(explanation)) > 8000 {
			return nil, fmt.Errorf("question %d: explanation is too long", i+1)
		}
		out = append(out, QuizQuestion{
			ID: id, Title: title, Options: options, Answer: answer, Explanation: explanation,
		})
	}
	return out, nil
}

func canonicalQuizAnswer(q QuizQuestion, raw any) (string, error) {
	if arr, ok := raw.([]any); ok {
		if len(arr) != 1 {
			return "", fmt.Errorf("only single-choice answers are supported")
		}
		raw = arr[0]
	}
	if n, ok := raw.(float64); ok {
		idx := int(n)
		if n == float64(idx) && idx >= 1 && idx <= len(q.Options) {
			return q.Options[idx-1].Value, nil
		}
	}
	value := quizText(raw)
	if value == "" {
		return "", fmt.Errorf("answer must be a non-empty option value or label")
	}
	for _, opt := range q.Options {
		if strings.EqualFold(value, opt.Value) {
			return opt.Value, nil
		}
	}
	for _, opt := range q.Options {
		if strings.EqualFold(value, opt.Label) {
			return opt.Value, nil
		}
	}
	runes := []rune(value)
	if len(runes) > 0 {
		letter := strings.ToUpper(string(runes[0]))
		if idx := strings.Index(quizLetters, letter); idx >= 0 && idx < len(q.Options) {
			rest := strings.TrimSpace(string(runes[1:]))
			if rest == "" || strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "、") ||
				strings.HasPrefix(rest, ")") || strings.HasPrefix(rest, "）") ||
				strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "：") ||
				strings.EqualFold(rest, q.Options[idx].Label) {
				return q.Options[idx].Value, nil
			}
		}
	}
	return "", fmt.Errorf("answer %q does not match any option value or label", value)
}

// GradeQuiz validates all answers and returns the canonical selections and score.
func GradeQuiz(q QuizRequest, raw map[string]any) (map[string]string, int, error) {
	if len(q.Questions) == 0 {
		return nil, 0, fmt.Errorf("quiz has no questions")
	}
	if raw == nil {
		return nil, 0, fmt.Errorf("answers are required")
	}
	normalized := make(map[string]string, len(q.Questions))
	score := 0
	for i, question := range q.Questions {
		value, ok := raw[question.ID]
		if !ok || value == nil {
			return nil, 0, fmt.Errorf("第 %d 题尚未作答", i+1)
		}
		selected, err := canonicalQuizAnswer(question, value)
		if err != nil {
			return nil, 0, fmt.Errorf("第 %d 题：%v", i+1, err)
		}
		normalized[question.ID] = selected
		if selected == question.Answer {
			score++
		}
	}
	return normalized, score, nil
}

func quizAnswerDisplay(q QuizQuestion, value string) string {
	for i, opt := range q.Options {
		if opt.Value == value {
			return fmt.Sprintf("%s. %s", quizLetter(i), opt.Label)
		}
	}
	if strings.TrimSpace(value) == "" {
		return "未作答"
	}
	return value
}

// renderQuizContext gives the model compact, grounded context for quiz follow-ups.
func renderQuizContext(bb *Blackboard) string {
	if bb == nil || len(bb.Quizzes) == 0 {
		return ""
	}
	start := len(bb.Quizzes) - 2
	if start < 0 {
		start = 0
	}
	var b strings.Builder
	b.WriteString("## Recent Interactive Quiz\n")
	b.WriteString("Use this only for follow-up questions about the quiz. Do not expose hidden answers unless the quiz was answered or the user explicitly asks for the key.\n")
	for _, q := range bb.Quizzes[start:] {
		title := strings.TrimSpace(q.Title)
		if title == "" {
			title = "随堂自测"
		}
		fmt.Fprintf(&b, "\n### %s [%s", title, q.Status)
		if q.Status == "answered" {
			fmt.Fprintf(&b, ", score %d/%d", q.Score, len(q.Questions))
		}
		b.WriteString("]\n")
		for i, question := range q.Questions {
			fmt.Fprintf(&b, "%d. %s\n", i+1, clipText(question.Title, 1000))
			for j, opt := range question.Options {
				fmt.Fprintf(&b, "   %s. %s\n", quizLetter(j), clipText(opt.Label, 500))
			}
			if q.Status == "answered" {
				fmt.Fprintf(&b, "   Correct: %s\n", quizAnswerDisplay(question, question.Answer))
				if selected := q.Answers[question.ID]; selected != "" {
					fmt.Fprintf(&b, "   User selected: %s\n", quizAnswerDisplay(question, selected))
				}
				if strings.TrimSpace(question.Explanation) != "" {
					fmt.Fprintf(&b, "   Explanation: %s\n", clipText(question.Explanation, 2000))
				}
			}
		}
	}
	return b.String()
}
