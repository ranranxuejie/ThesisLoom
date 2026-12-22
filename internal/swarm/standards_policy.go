package swarm

import "strings"

// standardCategoriesForText keeps long, task-specific writing standards out of
// every chat turn. The full standards library remains visible and editable;
// only prompt injection is lazy.
func standardCategoriesForText(mode PaperMode, userText string) []string {
	low := strings.ToLower(userText)
	selected := map[string]bool{
		"writing":   true,
		"logic":     true,
		"evidence":  true,
		"style":     true,
		"integrity": true,
	}
	sectionMatched := false
	sectionRules := []struct {
		category string
		needles  []string
	}{
		{"abstract", []string{"摘要", "abstract", "标题", "title", "关键词", "keyword", "highlights", "亮点", "graphical abstract"}},
		{"intro", []string{"引言", "introduction", "绪论", "研究背景", "research background", "研究问题", "research question", "动机", "motivation"}},
		{"related", []string{"相关工作", "related work", "文献综述", "literature review", "综述", "研究现状", "文献回顾", "literature"}},
		{"method", []string{"方法", "method", "methodology", "模型", "model", "算法", "algorithm", "公式", "formulation", "架构", "architecture", "系统", "system", "实现", "implementation", "实验设计", "experimental design", "问题定义", "problem formulation"}},
		{"results", []string{"结果", "result", "实验", "experiment", "评估", "evaluation", "评测", "benchmark", "消融", "ablation", "指标", "metric", "对比", "comparison", "案例", "case study"}},
		{"discussion", []string{"讨论", "discussion", "局限", "limitation", "边界", "boundary", "意义", "implication", "解释", "interpretation", "未来工作", "future work"}},
		{"conclusion", []string{"结论", "conclusion", "总结", "summary", "收尾", "结语"}},
	}
	for _, rule := range sectionRules {
		if containsAny(low, rule.needles...) {
			selected[rule.category] = true
			sectionMatched = true
		}
	}
	fullPaper := containsAny(low, "全文", "整篇", "完整初稿", "所有章节", "整稿", "全稿", "full paper", "complete draft", "all sections", "写一篇论文", "撰写全文", "full manuscript")
	if fullPaper {
		for _, rule := range sectionRules {
			selected[rule.category] = true
		}
		sectionMatched = true
	}
	reviewIntent := containsAny(low, "审稿", "评审", "review", "rebuttal", "改稿", "修订", "润色", "revision", "polish")
	venueIntent := containsAny(low, "投稿", "期刊", "会议", "ieee", "acm", "格式", "模板", "venue", "journal", "conference", "提交", "submission", "camera-ready", "checklist", "报告规范")
	if mode == ModeRevision || mode == ModePolish || reviewIntent {
		selected["revision"] = true
		selected["venue"] = true
	}
	if mode == ModeRevision || mode == ModePolish || venueIntent {
		selected["venue"] = true
	}
	if (mode == ModeRevision || mode == ModePolish || reviewIntent) && !sectionMatched {
		for _, rule := range sectionRules {
			selected[rule.category] = true
		}
	}
	out := make([]string, 0, 14)
	for _, category := range []string{"writing", "abstract", "intro", "related", "method", "results", "discussion", "conclusion", "logic", "evidence", "style", "revision", "venue", "integrity"} {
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
