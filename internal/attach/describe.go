package attach

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/llm"
)

var (
	reTableLoc = regexp.MustCompile(`(?i)(表|table)\s*([0-9]+(?:\.[0-9]+)*)`)
	reFigLoc   = regexp.MustCompile(`(?i)(图|fig(?:ure)?\.?)\s*([0-9]+(?:\.[0-9]+)*)`)
	reSecLoc   = regexp.MustCompile(`(?i)(§|section|第)\s*([0-9]+(?:\.[0-9]+)*)\s*(节|章)?`)
	rePageLoc  = regexp.MustCompile(`(?i)(p\.|page|第)\s*([0-9]+)\s*(页)?`)
	reMetric   = regexp.MustCompile(`(?i)(accuracy|f1|precision|recall|auc|mae|rmse|map|top-?1|acc|参数量|时延|flops|ms|%)`)
)

// Describe 生成「模型对附件的详细定位描述」。模型不可用时回退到确定性启发式，
// 保证附件卡片永远有可用信息，而不是空白。
func (s *Store) Describe(ctx context.Context, a Attachment, baseReq llm.CallRequest, model string) Positioning {
	text := s.ReadText(a)
	if p, err := describeWithLLM(ctx, a, text, baseReq, model); err == nil && strings.TrimSpace(p.Summary) != "" {
		p.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
		p.Model = model
		if len(p.Tags) == 0 {
			p.Tags = deriveTags(a, p)
		}
		p.Tags = normalizeTags(p.Tags)
		return p
	}
	p := heuristicPositioning(a, text)
	p.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	return p
}

func describeWithLLM(ctx context.Context, a Attachment, text string, baseReq llm.CallRequest, model string) (Positioning, error) {
	if strings.TrimSpace(text) == "" || strings.TrimSpace(model) == "" {
		return Positioning{}, fmt.Errorf("no text or model")
	}
	req := baseReq
	req.Model = model
	req.SystemInput = "You are a research-material librarian for an academic writing agent. " +
		"Given one reference file, produce a precise machine-usable positioning record so another agent can decide whether to attach it to a writing task. " +
		"Return STRICT JSON only, no markdown fences."
	req.UserInput = fmt.Sprintf(`File name: %s
File type: %s
Text (truncated): 
%s

Return JSON with this exact shape:
{"summary":"一句话说明这份材料是什么、能支撑论文的哪个部分（<=120字）","kind":"method|data|result|prior_work|figure|guideline|mixed|other","tags":["2-5个短标签，如 数据集/基线/消融/写作规范"],"key_facts":["可直接引用的关键事实/数字，最多6条"],"use_for":["可支撑的章节或任务，如 引言相关工作/方法/实验设置/结果分析/讨论"],"locators":[{"kind":"section|table|figure|page|quote","label":"Table 3 / §4.2 / p.7","range":"","quote":"该定位点的一句原文，<=60字"}],"confidence":0.0}`,
		a.Name, a.Kind, firstRunes(text, 9000))
	cfg := appcfg.Load()
	maxOut := cfg.MaxOutputTokens
	if maxOut < 4096 {
		maxOut = 4096
	}
	if maxOut > 8192 {
		maxOut = 8192
	}
	timeoutSec := cfg.RequestTimeout
	if timeoutSec < 60 {
		timeoutSec = 60
	}
	if timeoutSec > 180 {
		timeoutSec = 180
	}
	req.MaxCompletionTokens = maxOut
	req.Timeout = time.Duration(timeoutSec) * time.Second
	req.MaxRetries = 1
	req.Node = "attachment_describe"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return Positioning{}, err
	}
	raw := stripJSONFence(resp.Content)
	var p Positioning
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Positioning{}, err
	}
	if strings.TrimSpace(p.Kind) == "" {
		p.Kind = "other"
	}
	if p.Confidence <= 0 || p.Confidence > 1 {
		p.Confidence = 0.7
	}
	return p, nil
}

func stripJSONFence(s string) string {
	t := strings.TrimSpace(s)
	// 推理模型可能输出 <think>...</think> 思考段，剥离后再抽 JSON
	if endThink := strings.Index(t, "</think>"); endThink >= 0 {
		t = strings.TrimSpace(t[endThink+len("</think>"):])
	}
	if strings.HasPrefix(t, "```") {
		if i := strings.Index(t, "\n"); i > 0 {
			t = t[i+1:]
		}
		t = strings.TrimSuffix(strings.TrimSpace(t), "```")
	}
	start := strings.Index(t, "{")
	end := strings.LastIndex(t, "}")
	if start >= 0 && end > start {
		t = t[start : end+1]
	}
	return strings.TrimSpace(t)
}

// heuristicPositioning 是无模型时的确定性兜底：按文件名与正文关键词判断用途，
// 并用正则抽取表格/图/小节/页码等定位锚点。
func heuristicPositioning(a Attachment, text string) Positioning {
	lower := strings.ToLower(a.Name + "\n" + firstRunes(text, 4000))
	kind := "other"
	useFor := []string{"背景材料"}
	switch {
	case strings.Contains(lower, "dataset") || strings.Contains(lower, "数据集") || strings.Contains(lower, "benchmark") || strings.Contains(lower, "数据说明"):
		kind, useFor = "data", []string{"实验设置", "数据描述", "结果分析"}
	case strings.Contains(lower, "baseline") || strings.Contains(lower, "related work") || strings.Contains(lower, "综述") || strings.Contains(lower, "文献"):
		kind, useFor = "prior_work", []string{"引言", "相关工作", "讨论"}
	case strings.Contains(lower, "table") || strings.Contains(lower, "结果") || strings.Contains(lower, "result") || strings.Contains(lower, "ablation") || strings.Contains(lower, "消融"):
		kind, useFor = "result", []string{"实验结果", "消融分析", "讨论"}
	case strings.Contains(lower, "framework") || strings.Contains(lower, "method") || strings.Contains(lower, "算法") || strings.Contains(lower, "方法") || strings.Contains(lower, "architecture"):
		kind, useFor = "method", []string{"方法", "模型设计", "实现细节"}
	case strings.Contains(lower, "figure") || strings.Contains(lower, "图") || a.Kind == "image":
		kind, useFor = "figure", []string{"结果展示", "图注", "方法示意"}
	case strings.Contains(lower, "guideline") || strings.Contains(lower, "style") || strings.Contains(lower, "规范") || strings.Contains(lower, "指南") || strings.Contains(lower, "要求"):
		kind, useFor = "guideline", []string{"写作规范", "格式要求", "投稿约束"}
	}
	p := Positioning{Kind: kind, UseFor: useFor, Confidence: 0.35}
	first := firstRunes(text, 200)
	p.Summary = fmt.Sprintf("%s（%s 附件，%d 字）。开头内容：%s", a.Name, a.Kind, a.Chars, first)
	p.KeyFacts = extractFacts(text, 6)
	p.Locators = extractLocators(text)
	if len(p.Locators) == 0 && strings.TrimSpace(text) != "" {
		p.Locators = []Locator{{Kind: "whole", Label: "全文", Quote: firstRunes(text, 60)}}
	}
	p.Tags = deriveTags(a, p)
	return p
}

// deriveTags 从附件类型 + 用途推导 2–5 个短标签（模型没给标签时的兜底）。
func deriveTags(a Attachment, p Positioning) []string {
	tags := []string{}
	if strings.TrimSpace(a.Kind) != "" {
		tags = append(tags, a.Kind)
	}
	switch p.Kind {
	case "data":
		tags = append(tags, "数据集")
	case "result":
		tags = append(tags, "结果")
	case "method":
		tags = append(tags, "方法")
	case "prior_work":
		tags = append(tags, "文献")
	case "guideline":
		tags = append(tags, "规范")
	}
	for _, u := range p.UseFor {
		tags = append(tags, u)
		if len(tags) >= 5 {
			break
		}
	}
	return normalizeTags(tags)
}

// normalizeTags 去重、去空白，最多保留 5 个标签。
func normalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= 5 {
			break
		}
	}
	return out
}

func extractFacts(text string, limit int) []string {
	var facts []string
	for _, ln := range strings.Split(text, "\n") {
		t := strings.TrimSpace(ln)
		if len([]rune(t)) < 12 || len([]rune(t)) > 160 {
			continue
		}
		if !reMetric.MatchString(t) && !strings.ContainsAny(t, "0123456789") {
			continue
		}
		facts = append(facts, t)
		if len(facts) >= limit {
			break
		}
	}
	return facts
}

func extractLocators(text string) []Locator {
	seen := map[string]bool{}
	var out []Locator
	add := func(kind, label, quote string) {
		if label == "" || seen[kind+"|"+label] {
			return
		}
		seen[kind+"|"+label] = true
		out = append(out, Locator{Kind: kind, Label: label, Quote: quote})
	}
	for _, m := range reTableLoc.FindAllStringSubmatch(text, 6) {
		add("table", "Table "+m[2], sentenceAround(text, m[0]))
	}
	for _, m := range reFigLoc.FindAllStringSubmatch(text, 6) {
		add("figure", "Fig. "+m[2], sentenceAround(text, m[0]))
	}
	for _, m := range reSecLoc.FindAllStringSubmatch(text, 6) {
		add("section", "§"+m[2], sentenceAround(text, m[0]))
	}
	for _, m := range rePageLoc.FindAllStringSubmatch(text, 4) {
		add("page", "p."+m[2], "")
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func sentenceAround(text, needle string) string {
	idx := strings.Index(text, needle)
	if idx < 0 {
		return ""
	}
	start := idx - 60
	if start < 0 {
		start = 0
	}
	end := idx + 80
	if end > len(text) {
		end = len(text)
	}
	return strings.TrimSpace(strings.ReplaceAll(text[start:end], "\n", " "))
}
