package publish

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type ConsistencyIssue struct {
	MetricHint  string   `json:"metric_hint"`
	Occurrences []string `json:"occurrences"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"` // warning | info
}

// pctPattern 抓「指标 + 百分比」；numPattern 抓「指标 + 带小数/两位以上的数值」。
// 后者覆盖 92.18、96.42、1.24M 这类结果值，避免只审计百分比而漏掉主结果。
var (
	pctPattern = regexp.MustCompile(`([A-Za-z0-9_\p{Han}]{2,16})\s*(?:=|is|of|为|达到|提升|下降)?\s*(\d+(?:\.\d+)?%)`)
	numPattern = regexp.MustCompile(`([A-Za-z0-9_\p{Han}]{2,16})\s*(?:=|为|达到|是|提升|下降|降至|升至)\s*(\d+\.\d+|\d{2,}(?:\.\d+)?%?)`)
)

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

	add := func(metric, val, section string, fromRaw bool) {
		metric = strings.ToLower(strings.TrimSpace(metric))
		val = strings.TrimSpace(val)
		if metric == "" || val == "" {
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

	// 1) 跨章节不一致
	for metric, valMap := range metricVals {
		var manuscriptVals []string
		for val, o := range valMap {
			if len(o.sections) > 0 {
				manuscriptVals = append(manuscriptVals, val)
			}
		}
		if len(manuscriptVals) <= 1 {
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

	// 2) 正文结果数值不可溯源（只检查带指标上下文的数值，避免把章节号/年份误判）
	for _, id := range secIDs {
		var tokens []string
		for _, re := range []*regexp.Regexp{pctPattern, numPattern} {
			for _, m := range re.FindAllStringSubmatch(sections[id], -1) {
				tokens = append(tokens, m[2])
			}
		}
		for _, tok := range tokens {
			t := normalizeNumToken(tok)
			if t == "" || strings.Contains(rawText, t) {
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
				Description: fmt.Sprintf("数值 %s 在用户材料中找不到，可能是改写/推算/笔误；请核对原始实验结果。", t),
				Severity:    "warning",
			})
		}
	}
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].MetricHint < issues[j].MetricHint })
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
