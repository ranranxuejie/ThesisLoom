package verify

import (
	"fmt"
	"strings"
	"unicode"
)

var figurePromptMarkers = []string{
	"AI 绘图提示词", "AI drawing prompt", "AI 绘图", "绘图提示词",
	"图片占位符", "结构化占位", "占位说明", "待绘制", "图像占位",
	"可直接复制生成", "建议放置内容", "drawing prompt", "image prompt",
}

// stripFigurePrompts removes intentional figure placeholders and AI drawing
// prompts from the language-ratio calculation. Those blocks are a required
// deliverable when the user has not supplied a figure, and may legitimately be
// in English even in a Chinese paper.
func stripFigurePrompts(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var kept []string
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			kept = append(kept, line)
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			continue
		}
		skip := false
		for _, marker := range figurePromptMarkers {
			if strings.Contains(trimmed, marker) {
				skip = true
				break
			}
		}
		if !skip {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// AuditLanguageConsistency catches a whole section written in a different
// language than the paper's declared language. It uses a conservative ratio:
// technical names and formulas contribute Latin letters, so only sections with
// almost no CJK characters are flagged for a Chinese paper.
func AuditLanguageConsistency(sections []SectionInput, expected string) []FactIssue {
	wantChinese := strings.Contains(strings.ToLower(expected), "chinese") ||
		strings.Contains(strings.ToLower(expected), "zh") || strings.Contains(expected, "中文") ||
		strings.Contains(expected, "汉语")
	wantEnglish := strings.Contains(strings.ToLower(expected), "english") || strings.Contains(strings.ToLower(expected), "en")
	if !wantChinese && !wantEnglish {
		return nil
	}
	var out []FactIssue
	for _, sec := range sections {
		body := strings.TrimSpace(stripFigurePrompts(sec.Content))
		if body == "" {
			continue
		}
		cjk, latin := 0, 0
		for _, r := range body {
			switch {
			case unicode.Is(unicode.Han, r):
				cjk++
			case r < 128 && unicode.IsLetter(r):
				latin++
			}
		}
		total := cjk + latin
		if total < 120 {
			continue
		}
		ratio := float64(cjk) / float64(total)
		if wantChinese && ratio < 0.20 {
			out = append(out, FactIssue{
				Kind: "language_mismatch", SectionID: sec.ID, Dataset: "", Model: "", Metric: "",
				Found: fmt.Sprintf("CJK ratio %.2f", ratio), Expected: "Chinese prose",
				Sentence: clipRunes(body, 180), Severity: "warning",
			})
		}
		if wantEnglish && ratio > 0.45 {
			out = append(out, FactIssue{
				Kind: "language_mismatch", SectionID: sec.ID, Dataset: "", Model: "", Metric: "",
				Found: fmt.Sprintf("CJK ratio %.2f", ratio), Expected: "English prose",
				Sentence: clipRunes(body, 180), Severity: "warning",
			})
		}
	}
	return out
}
