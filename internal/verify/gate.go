package verify

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// SectionInput 是提交给完备性与逻辑门禁检查的有序章节视图。
type SectionInput struct {
	ID      string
	Title   string
	Content string
}

// DirectionalIssue 记录比较句中出现数值方向倒置的致命事实错误（例如「4.82 h 仅快于 3.65 h」）。
type DirectionalIssue struct {
	SectionID string  `json:"section_id"`
	Sentence  string  `json:"sentence"`
	LeftVal   float64 `json:"left_val"`
	RightVal  float64 `json:"right_val"`
	Unit      string  `json:"unit"`
	Operator  string  `json:"operator"`
	Reason    string  `json:"reason"`
}

// GateReport 是撰稿后 / 审稿前的确定性门禁报告。
type GateReport struct {
	EmptySections     []string           `json:"empty_sections,omitempty"`
	ShortSections     []string           `json:"short_sections,omitempty"`
	TruncatedSections []string           `json:"truncated_sections,omitempty"`
	DirectionalIssues []DirectionalIssue `json:"directional_issues,omitempty"`
	MissingFigures    []string           `json:"missing_figures,omitempty"`
	UncitedBibKeys    []string           `json:"uncited_bib_keys,omitempty"`
}

var (
	// 匹配「主语数值+单位」：如 "为 4.82 h"、"达到 0.812"、"耗时 3.84 ms"
	reSubjectNumUnit = regexp.MustCompile(`(?:为|是|达|达到|耗时|延迟|仅|约|需要)\s*(\d+(?:\.\d+)?)\s*(ms|s|h|小时|分钟|min|%|MB|GB|KB|M|K|W|Hz|倍|×)?`)
	// 匹配比较算子与随后的对照数值（允许中间夹杂模型/方法名）
	reCompNumUnit = regexp.MustCompile(`(仅快于|快于|慢于|低于|高于|小于|大于|少于|多于|faster than|slower than|lower than|higher than)[^。！？；;\n]{0,42}?(\d+(?:\.\d+)?)\s*(ms|s|h|小时|分钟|min|%|MB|GB|KB|M|K|W|Hz|倍|×)?`)
	reImgEmbed    = regexp.MustCompile(`!\[[^\]]*\]\(([^)]+)\)`)
)

// SplitSentencesSafe 按句切分，但不切开小数点（0.0842）与常见缩写（Fig. / Eq. / vs. / et al.）。
func SplitSentencesSafe(text string) []string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	var cur strings.Builder
	runes := []rune(s)
	n := len(runes)
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	for i := 0; i < n; i++ {
		r := runes[i]
		if r == '\n' {
			flush()
			continue
		}
		cur.WriteRune(r)
		if r == '。' || r == '！' || r == '？' || r == '!' || r == '?' {
			flush()
			continue
		}
		if r == '.' {
			prevDigit := i > 0 && runes[i-1] >= '0' && runes[i-1] <= '9'
			nextDigit := i+1 < n && runes[i+1] >= '0' && runes[i+1] <= '9'
			if prevDigit && nextDigit {
				continue
			}
			// 英文常见缩写 Fig. / Eq. / Tab. / al. / vs. / e.g. / i.e.
			soFar := strings.ToLower(cur.String())
			if strings.HasSuffix(soFar, "fig.") || strings.HasSuffix(soFar, "eq.") ||
				strings.HasSuffix(soFar, "tab.") || strings.HasSuffix(soFar, "al.") ||
				strings.HasSuffix(soFar, "vs.") || strings.HasSuffix(soFar, "e.g.") ||
				strings.HasSuffix(soFar, "i.e.") || strings.HasSuffix(soFar, "sec.") {
				continue
			}
			// 句末英文句号后面通常是空白或结尾
			if i+1 == n || runes[i+1] == ' ' || runes[i+1] == '\t' {
				flush()
			}
		}
	}
	flush()
	return out
}

func normUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "小时":
		return "h"
	case "分钟":
		return "min"
	case "倍":
		return "×"
	default:
		return strings.ToLower(strings.TrimSpace(u))
	}
}

// CheckDirectionalComparisons 确定性检查单节正文中的数值比较方向倒置错误。
func CheckDirectionalComparisons(sectionID, content string) []DirectionalIssue {
	var issues []DirectionalIssue
	for _, sent := range SplitSentencesSafe(content) {
		if strings.HasPrefix(sent, "#") || strings.HasPrefix(sent, "|") {
			continue
		}
		subj := reSubjectNumUnit.FindStringSubmatchIndex(sent)
		if subj == nil {
			continue
		}
		leftVal, err := strconv.ParseFloat(sent[subj[2]:subj[3]], 64)
		if err != nil {
			continue
		}
		leftUnit := ""
		if subj[4] >= 0 && subj[5] > subj[4] {
			leftUnit = normUnit(sent[subj[4]:subj[5]])
		}
		tail := sent[subj[1]:]
		for _, cm := range reCompNumUnit.FindAllStringSubmatch(tail, -1) {
			op := strings.TrimSpace(cm[1])
			rightVal, err2 := strconv.ParseFloat(cm[2], 64)
			if err2 != nil {
				continue
			}
			rightUnit := normUnit(cm[3])
			// 仅当单位严格一致（同为时间/同为延迟/同为百分比/同为无量纲）时才判方向，防止跨量纲误报
			if leftUnit != rightUnit {
				continue
			}
			// 快于/低于/小于/少于 要求 left < right（耗时更短或数值更小）；慢于/高于/大于/多于 要求 left > right
			opLow := strings.ToLower(op)
			expectLess := opLow == "仅快于" || opLow == "快于" || opLow == "低于" || opLow == "小于" || opLow == "少于" || opLow == "faster than" || opLow == "lower than"
			expectMore := opLow == "慢于" || opLow == "高于" || opLow == "大于" || opLow == "多于" || opLow == "slower than" || opLow == "higher than"
			// 对「快于/慢于」限定在时间/延迟类单位上，避免把吞吐量 fps/samples/s 混淆
			if (opLow == "仅快于" || opLow == "快于" || opLow == "慢于" || opLow == "faster than" || opLow == "slower than") &&
				leftUnit != "h" && leftUnit != "ms" && leftUnit != "s" && leftUnit != "min" {
				continue
			}
			bad := (expectLess && leftVal >= rightVal) || (expectMore && leftVal <= rightVal)
			if bad {
				issues = append(issues, DirectionalIssue{
					SectionID: sectionID,
					Sentence:  clipRunes(sent, 200),
					LeftVal:   leftVal,
					RightVal:  rightVal,
					Unit:      leftUnit,
					Operator:  op,
					Reason: fmt.Sprintf("数值比较方向错误：主语数值 %.4g %s 却表述为「%s」对照值 %.4g %s，与数学大小关系相反。",
						leftVal, leftUnit, op, rightVal, rightUnit),
				})
			}
		}
	}
	return issues
}

// VerifyManuscriptGate 在撰稿结束或审稿启动前执行完备性、截断、比较逻辑与图表/BibTeX 覆盖审计。
func VerifyManuscriptGate(sections []SectionInput, fs FactSheet) GateReport {
	var rep GateReport
	var fullText strings.Builder
	for _, s := range sections {
		body := strings.TrimSpace(s.Content)
		fullText.WriteString("\n")
		fullText.WriteString(body)
		n := len([]rune(body))
		if n == 0 {
			rep.EmptySections = append(rep.EmptySections, s.ID)
			continue
		}
		if n < 120 {
			rep.ShortSections = append(rep.ShortSections, s.ID)
		}
		if endsMidSentence(body) {
			rep.TruncatedSections = append(rep.TruncatedSections, s.ID)
		}
		rep.DirectionalIssues = append(rep.DirectionalIssues, CheckDirectionalComparisons(s.ID, body)...)
	}
	all := fullText.String()
	lowAll := strings.ToLower(all)
	// 检查清单中的图片文件是否已在正文嵌入或显式提及
	for _, fig := range fs.Figures {
		fLow := strings.ToLower(fig)
		if strings.HasSuffix(fLow, ".png") || strings.HasSuffix(fLow, ".jpg") || strings.HasSuffix(fLow, ".svg") {
			base := fLow
			if idx := strings.LastIndex(base, "/"); idx >= 0 {
				base = base[idx+1:]
			}
			if !strings.Contains(lowAll, fLow) && !strings.Contains(lowAll, base) {
				rep.MissingFigures = append(rep.MissingFigures, fig)
			}
		}
	}
	for _, key := range fs.BibKeys {
		if !strings.Contains(lowAll, strings.ToLower(key)) {
			rep.UncitedBibKeys = append(rep.UncitedBibKeys, key)
		}
	}
	return rep
}

func endsMidSentence(body string) bool {
	r := []rune(strings.TrimSpace(body))
	if len(r) == 0 {
		return false
	}
	last := r[len(r)-1]
	return last == '，' || last == ',' || last == '、' || last == '：' || last == ':' || last == '（' || last == '(' || last == '；' || last == ';'
}

// RenderPromptBlock 把门禁问题渲染为可注入审稿或返工提示的结构化摘要。
func (g GateReport) RenderPromptBlock() string {
	if len(g.EmptySections) == 0 && len(g.TruncatedSections) == 0 && len(g.DirectionalIssues) == 0 && len(g.MissingFigures) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Automated_Manuscript_Gate_Findings>\n")
	if len(g.EmptySections) > 0 {
		sb.WriteString("- 【严重缺章】以下章节正文为空：" + strings.Join(g.EmptySections, ", ") + "\n")
	}
	if len(g.TruncatedSections) > 0 {
		sb.WriteString("- 【疑似截断】以下章节以逗号/冒号等未完结标点结尾：" + strings.Join(g.TruncatedSections, ", ") + "\n")
	}
	for _, d := range g.DirectionalIssues {
		sb.WriteString(fmt.Sprintf("- 【数值方向倒置 · %s】%s（原句：%s）\n", d.SectionID, d.Reason, d.Sentence))
	}
	if len(g.MissingFigures) > 0 {
		sb.WriteString("- 【遗漏插图】材料清单中以下图片尚未在正文嵌入或引用：" + strings.Join(g.MissingFigures, ", ") + "\n")
	}
	if len(g.UncitedBibKeys) > 0 && len(g.UncitedBibKeys) <= 8 {
		sb.WriteString("- 【未引用文献】已导入 BibTeX 中以下条目尚未引用：" + strings.Join(g.UncitedBibKeys, ", ") + "\n")
	}
	sb.WriteString("</Automated_Manuscript_Gate_Findings>")
	return sb.String()
}
