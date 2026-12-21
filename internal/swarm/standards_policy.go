package swarm

import "strings"

// standardCategoriesForText keeps long, task-specific writing standards out of
// every chat turn. The full standards library remains visible and editable;
// only prompt injection is lazy.
func standardCategoriesForText(mode PaperMode, userText string) []string {
	low := strings.ToLower(userText)
	selected := map[string]bool{
		"writing": true,
		"style":   true,
	}
	reviewIntent := containsAny(low, "审稿", "评审", "review", "rebuttal", "改稿", "修订", "润色", "revision", "polish")
	venueIntent := containsAny(low, "投稿", "期刊", "会议", "ieee", "acm", "格式", "模板", "venue", "journal", "conference")
	if mode == ModeRevision || mode == ModePolish || reviewIntent {
		selected["revision"] = true
		selected["venue"] = true
	}
	if mode == ModeRevision || mode == ModePolish || venueIntent {
		selected["venue"] = true
	}
	out := make([]string, 0, 4)
	for _, category := range []string{"writing", "style", "revision", "venue"} {
		if selected[category] {
			out = append(out, category)
		}
	}
	return out
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}
