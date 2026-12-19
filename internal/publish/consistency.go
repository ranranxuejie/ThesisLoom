package publish

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"thesisloom/internal/verify"
)

type ConsistencyIssue struct {
	MetricHint  string   `json:"metric_hint"`
	Occurrences []string `json:"occurrences"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"` // error | warning | info
}

// pctPattern 抓「指标 + 百分比」；numPattern 抓「指标 + 带小数/两位以上的数值」。
var (
	pctPattern     = regexp.MustCompile(`([A-Za-z_\p{Han}][A-Za-z0-9_\-\p{Han}]{1,18})\s*(?:=|is|of|为|达到)?\s*(\d+(?:\.\d+)?%)`)
	numPattern     = regexp.MustCompile(`([A-Za-z_\p{Han}][A-Za-z0-9_\-\p{Han}]{1,18})\s*(?:=|为|达到|是)\s*(\d+\.\d+|\d{2,}(?:\.\d+)?%?)`)
	reAllRawFloats = regexp.MustCompile(`\d+(?:\.\d+)?`)
)

// isNoisyMetricHint 过滤掉纯数字、单/双字符后缀（如 ad/pr/ms/f1/812/5.1）和泛化动词，避免海量正则误报。
func isNoisyMetricHint(metric string) bool {
	m := strings.ToLower(strings.TrimSpace(metric))
	if len([]rune(m)) < 2 {
		return true
	}
	// 纯数字或数字-小数
	if _, err := strconv.ParseFloat(m, 64); err == nil {
		return true
	}
	noise := map[string]bool{
		"ad": true, "pr": true, "ms": true, "f1": true, "mb": true, "gb": true, "kb": true,
		"hz": true, "db": true, "pt": true, "ts": true, "net": true, "xl": true, "vs": true,
		"的": true, "为": true, "和": true, "与": true, "在": true, "至": true, "由": true,
		"提升": true, "下降": true, "降低": true, "增加": true, "减少": true, "达到": true, "约为": true,
		"平均": true, "最大": true, "最小": true, "延迟": true, "耗时": true, "参数量": true, "准确率": true,
	}
	return noise[m]
}

// isDerivedFromRaw 检查正文中的差值/比值/百分比变化是否可由材料中的两个原始数值合法推算得出。
func isDerivedFromRaw(tok string, rawFloats []float64) bool {
	s := strings.TrimSuffix(strings.TrimSpace(tok), "%")
	val, err := strconv.ParseFloat(s, 64)
	if err != nil || val == 0 {
		return false
	}
	isPct := strings.HasSuffix(strings.TrimSpace(tok), "%")
	n := len(rawFloats)
	if n > 240 {
		n = 240
	}
	for i := 0; i < n; i++ {
		a := rawFloats[i]
		if math.Abs(a-val) <= 0.015 {
			return true
		}
		if isPct && math.Abs(a*100-val) <= 0.15 {
			return true
		}
		for j := i + 1; j < n; j++ {
			b := rawFloats[j]
			if math.Abs(math.Abs(a-b)-val) <= 0.015 {
				return true
			}
			if isPct {
				if b > 0 && math.Abs(math.Abs(a-b)/b*100-val) <= 0.25 {
					return true
				}
				if a > 0 && math.Abs(math.Abs(a-b)/a*100-val) <= 0.25 {
					return true
				}
				if math.Abs(math.Abs(a-b)*100-val) <= 0.25 {
					return true
				}
			} else {
				if b > 0 && math.Abs(a/b-val) <= 0.05 {
					return true
				}
				if a > 0 && math.Abs(b/a-val) <= 0.05 {
					return true
				}
			}
		}
	}
	return false
}

// AuditNumericConsistency 只报两类真问题：
//  1. 同一指标在正文不同章节出现不同数值（跨节不一致）；
//  2. 正文里的结果数值在用户材料中找不到（不可溯源）。
//
// 不再把材料内部的「不同轮次/不同设置」数值当成矛盾，避免大量误报。
func AuditNumericConsistency(sections map[string]string, rawMaterials string) []ConsistencyIssue {
	type occ struct {
		sections []string
		raw      bool
	}
	metricVals := make(map[string]map[string]*occ)
	rawText := normalizeNums(rawMaterials)
	var rawFloats []float64
	if strings.TrimSpace(rawText) != "" {
		fSeen := map[string]bool{}
		for _, m := range reAllRawFloats.FindAllString(rawText, -1) {
			if fSeen[m] {
				continue
			}
			fSeen[m] = true
			if v, err := strconv.ParseFloat(m, 64); err == nil {
				rawFloats = append(rawFloats, v)
			}
		}
	}

	add := func(metric, val, section string, fromRaw bool) {
		metric = strings.ToLower(strings.TrimSpace(metric))
		val = strings.TrimSpace(val)
		if metric == "" || val == "" || isNoisyMetricHint(metric) {
			return
		}
		if metricVals[metric] == nil {
			metricVals[metric] = make(map[string]*occ)
		}
		o := metricVals[metric][val]
		if o == nil {
			o = &occ{}
			metricVals[metric][val] = o
		}
		if fromRaw {
			o.raw = true
		} else {
			o.sections = appendUnique(o.sections, section)
		}
	}

	for _, re := range []*regexp.Regexp{pctPattern, numPattern} {
		for _, m := range re.FindAllStringSubmatch(rawMaterials, -1) {
			add(m[1], m[2], "raw_materials", true)
		}
	}
	var secIDs []string
	for id := range sections {
		secIDs = append(secIDs, id)
	}
	sort.Strings(secIDs)
	for _, id := range secIDs {
		text := sections[id]
		for _, re := range []*regexp.Regexp{pctPattern, numPattern} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				add(m[1], m[2], id, false)
			}
		}
	}

	var issues []ConsistencyIssue
	seen := map[string]bool{}

	// 0) 数值比较方向倒置检查（例如「耗时 4.82 h 仅快于 3.65 h」）——确定性高危错误
	for _, id := range secIDs {
		for _, di := range verify.CheckDirectionalComparisons(id, sections[id]) {
			key := fmt.Sprintf("dir:%s:%.4g:%.4g", id, di.LeftVal, di.RightVal)
			if seen[key] {
				continue
			}
			seen[key] = true
			issues = append(issues, ConsistencyIssue{
				MetricHint:  fmt.Sprintf("方向倒置(%s)", di.Operator),
				Occurrences: []string{id},
				Description: di.Reason + " 原句：" + di.Sentence,
				Severity:    "error",
			})
		}
	}

	// 1) 跨章节不一致（仅报告正文中同一个具名指标出现不同数值，且至少有一个不在原始材料中）
	for metric, valMap := range metricVals {
		var manuscriptVals []string
		allInRaw := true
		for val, o := range valMap {
			if len(o.sections) > 0 {
				manuscriptVals = append(manuscriptVals, val)
				if !o.raw && !strings.Contains(rawText, normalizeNumToken(val)) {
					allInRaw = false
				}
			}
		}
		// 若多处数值均来自用户原始材料（例如不同数据集/消融变体的同名指标），不误报为矛盾
		if len(manuscriptVals) <= 1 || (strings.TrimSpace(rawText) != "" && allInRaw) {
			continue
		}
		var occs []string
		for _, val := range manuscriptVals {
			o := valMap[val]
			occs = append(occs, fmt.Sprintf("%s (%s)", val, strings.Join(o.sections, ", ")))
		}
		sort.Strings(occs)
		key := "metric:" + metric
		if seen[key] {
			continue
		}
		seen[key] = true
		issues = append(issues, ConsistencyIssue{
			MetricHint:  metric,
			Occurrences: occs,
			Description: fmt.Sprintf("指标 %q 在正文不同章节出现不同数值，请统一为材料中的口径。", metric),
			Severity:    "warning",
		})
	}

	// 2) 正文结果数值不可溯源（仅在用户已提供材料时执行，并允许合法的差值/比值/相对变化推算）
	if strings.TrimSpace(rawText) != "" {
		for _, id := range secIDs {
			var tokens []string
			for _, re := range []*regexp.Regexp{pctPattern, numPattern} {
				for _, m := range re.FindAllStringSubmatch(sections[id], -1) {
					if isNoisyMetricHint(m[1]) {
						continue
					}
					tokens = append(tokens, m[2])
				}
			}
			for _, tok := range tokens {
				t := normalizeNumToken(tok)
				if t == "" || strings.Contains(rawText, t) || isDerivedFromRaw(t, rawFloats) {
					continue
				}
				key := "token:" + t
				if seen[key] {
					continue
				}
				seen[key] = true
				issues = append(issues, ConsistencyIssue{
					MetricHint:  t,
					Occurrences: []string{id},
					Description: fmt.Sprintf("数值 %s 在用户材料中找不到且无法由原始数值直接推算；请核对原始实验结果。", t),
					Severity:    "warning",
				})
			}
		}
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity == "error"
		}
		return issues[i].MetricHint < issues[j].MetricHint
	})
	if issues == nil {
		issues = []ConsistencyIssue{}
	}
	return issues
}

// normalizeNums 把材料里的数字统一成可比对的形式（全角百分号、千分位、空格）。
func normalizeNums(s string) string {
	r := strings.NewReplacer(
		"，", ",", "％", "%", "　", " ", ",", "", "\u00a0", " ",
	)
	return r.Replace(s)
}

func normalizeNumToken(tok string) string {
	t := strings.TrimSpace(strings.ReplaceAll(tok, "％", "%"))
	t = strings.ReplaceAll(t, ",", "")
	return t
}

func appendUnique(list []string, v string) []string {
	for _, item := range list {
		if item == v {
			return list
		}
	}
	return append(list, v)
}
