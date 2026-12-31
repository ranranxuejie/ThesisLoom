package publish

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/research"
)

// AuthorInfo 描述论文作者及其单位编号、通讯标识与 ORCID。
type AuthorInfo struct {
	Name           string `json:"name"`
	AffiliationID  string `json:"affiliation_id,omitempty"`  // 如 "1" 或 "1,2"
	AffiliationIDs string `json:"affiliation_ids,omitempty"` // 兼容旧字段
	Email          string `json:"email,omitempty"`
	ORCID          string `json:"orcid,omitempty"`
	Corresponding  bool   `json:"corresponding,omitempty"`
	EqualContrib   bool   `json:"equal_contrib,omitempty"`
}

// AffiliationInfo 描述作者所属机构。
type AffiliationInfo struct {
	ID          string `json:"id"`
	Institution string `json:"institution,omitempty"`
	Department  string `json:"department,omitempty"`
	City        string `json:"city,omitempty"`
	Country     string `json:"country,omitempty"`
	Name        string `json:"name,omitempty"`
	Location    string `json:"location,omitempty"`
}

// PaperMetadata 是策略 8 的完整学术出版元数据（作者/机构/基金/致谢/伦理/CRediT/数据可用性等）。
type PaperMetadata struct {
	ShortTitle          string            `json:"short_title,omitempty"`
	TargetVenue         string            `json:"target_venue,omitempty"`
	Authors             []AuthorInfo      `json:"authors,omitempty"`
	Affiliations        []AffiliationInfo `json:"affiliations,omitempty"`
	Keywords            []string          `json:"keywords,omitempty"`
	Funding             string            `json:"funding,omitempty"`
	Acknowledgements    string            `json:"acknowledgements,omitempty"`
	AuthorContributions string            `json:"author_contributions,omitempty"`
	CompetingInterests  string            `json:"competing_interests,omitempty"`
	DataAvailability    string            `json:"data_availability,omitempty"`
	EthicsStatement     string            `json:"ethics_statement,omitempty"`
	SelectedTemplateID  string            `json:"selected_template_id,omitempty"`
}

// VenueTemplate 是由 AI 按目标期刊要求实时生成或内置的参数化出版模板。
type VenueTemplate struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Venue         string `json:"venue"`
	Description   string `json:"description"`
	SourceNote    string `json:"source_note,omitempty"`
	HTMLTemplate  string `json:"html_template"`
	LaTeXTemplate string `json:"latex_template,omitempty"`
	Builtin       bool   `json:"builtin,omitempty"`
	UpdatedAt     string `json:"updated_at"`
}

// BuiltinVenueTemplates 返回开箱即用的基础期刊模板，同时允许 AI 任务中实时构建任意新期刊模板。
func BuiltinVenueTemplates() []VenueTemplate {
	now := time.Now().UTC().Format(time.RFC3339)
	return []VenueTemplate{
		{
			ID: "tpl_ieee_trans", Name: "IEEE Transactions（双栏标准）", Venue: "IEEE Transactions",
			Description: "双栏 Times 排版、标题居中、作者上标与首页通讯/基金栏、罗马数字节号、IEEE 编号参考文献与文末声明。",
			Builtin:     true, UpdatedAt: now,
			HTMLTemplate: defaultVenueHTMLTemplate(true, "Times New Roman, 'Noto Serif SC', SimSun, serif", "10pt"),
			LaTeXTemplate: `\documentclass[journal]{IEEEtran}
\usepackage{amsmath,amssymb,graphicx,booktabs,hyperref}
\title{{{TITLE}}}
\author{{{AUTHORS_LATEX}}\thanks{{{FUNDING_LATEX}}}}
\begin{document}
\maketitle
\begin{abstract}
{{ABSTRACT_LATEX}}
\end{abstract}
\begin{IEEEkeywords}
{{KEYWORDS_LATEX}}
\end{IEEEkeywords}
{{BODY_LATEX}}
{{DECLARATIONS_LATEX}}
\bibliographystyle{IEEEtran}
\bibliography{references}
\end{document}`,
		},
		{
			ID: "tpl_nature_single", Name: "Nature / Science 风格（单栏现代）", Venue: "Nature Portfolio",
			Description: "单栏宽行距、无衬线标题、作者与单位清晰分列、文末集中呈现 Data/Code Availability、Acknowledgements、Author Contributions 与 Competing Interests。",
			Builtin:     true, UpdatedAt: now,
			HTMLTemplate: defaultVenueHTMLTemplate(false, "'Georgia', 'Noto Serif SC', serif", "10.5pt"),
			LaTeXTemplate: `\documentclass[11pt,a4paper]{article}
\usepackage[margin=2.4cm]{geometry}
\usepackage{amsmath,amssymb,graphicx,booktabs,hyperref}
\title{{{TITLE}}}
\author{{{AUTHORS_LATEX}}}
\date{}
\begin{document}
\maketitle
\begin{abstract}
{{ABSTRACT_LATEX}}
\end{abstract}
\textbf{Keywords:} {{KEYWORDS_LATEX}}
{{BODY_LATEX}}
{{DECLARATIONS_LATEX}}
\bibliographystyle{unsrt}
\bibliography{references}
\end{document}`,
		},
		{
			ID: "tpl_cn_journal", Name: "中文核心期刊 / 学位论文（ctexart）", Venue: "中文学术期刊",
			Description: "宋体正文+黑体标题、中英文关键词、首页基金资助标注、规范三线表与 GB/T 7714 顺序编码参考文献。",
			Builtin:     true, UpdatedAt: now,
			HTMLTemplate: defaultVenueHTMLTemplate(false, "'Noto Serif SC', 'SimSun', 'Songti SC', serif", "10.5pt"),
			LaTeXTemplate: `\documentclass[12pt,a4paper]{ctexart}
\usepackage[margin=2.5cm]{geometry}
\usepackage{amsmath,amssymb,graphicx,booktabs,hyperref}
\title{{{TITLE}}}
\author{{{AUTHORS_LATEX}}\thanks{{{FUNDING_LATEX}}}}
\date{}
\begin{document}
\maketitle
\begin{abstract}
{{ABSTRACT_LATEX}}
\end{abstract}
\noindent\textbf{关键词：}{{KEYWORDS_LATEX}}
{{BODY_LATEX}}
{{DECLARATIONS_LATEX}}
\bibliographystyle{gbt7714-numerical}
\bibliography{references}
\end{document}`,
		},
	}
}

func defaultVenueHTMLTemplate(twoCol bool, fontFamily, fontSize string) string {
	cols := "1"
	if twoCol {
		cols = "2"
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>{{TITLE}}</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/katex.min.css">
<style>
@page { size: A4; margin: 18mm 16mm; }
body { font-family: %s; font-size: %s; line-height: 1.55; color: #111827; max-width: 900px; margin: 24px auto; padding: 0 20px 48px; }
header.paper-front { text-align: center; border-bottom: 1px solid #cbd5e1; padding-bottom: 14px; margin-bottom: 18px; }
h1.paper-title { font-size: 20pt; line-height: 1.25; margin: 0 0 10px; font-weight: 700; }
.authors-line { font-size: 11pt; font-weight: 600; margin-bottom: 6px; }
.affiliations-line { font-size: 9.2pt; color: #475569; margin-bottom: 4px; }
.corresponding-line { font-size: 8.8pt; color: #64748b; }
.abstract-box { background: #f8fafc; border-left: 3px solid #0f2942; padding: 10px 14px; margin: 14px 0; font-size: 9.6pt; }
.keywords-line { font-size: 9.2pt; margin: 8px 0 16px; color: #334155; }
main.paper-body { column-count: %s; column-gap: 7mm; text-align: justify; }
main.paper-body h2 { font-size: 12.5pt; margin: 14px 0 6px; break-after: avoid; border-bottom: 0.6pt solid #e2e8f0; padding-bottom: 2px; }
main.paper-body h3 { font-size: 10.8pt; margin: 10px 0 4px; break-after: avoid; }
main.paper-body p { margin: 0 0 7px; text-indent: 1.6em; }
figure.paper-fig { margin: 10px 0; break-inside: avoid; text-align: center; }
figure.paper-fig img { max-width: 100%%; height: auto; border: 0.5pt solid #e2e8f0; }
figure.paper-fig figcaption { font-size: 8.8pt; color: #334155; margin-top: 4px; text-align: left; }
table.ieee-table { width: 100%%; border-collapse: collapse; margin: 10px 0; font-size: 8.6pt; break-inside: avoid; border-top: 1.4pt solid #0f172a; border-bottom: 1.4pt solid #0f172a; }
table.ieee-table th { border-bottom: 0.8pt solid #334155; padding: 4px 6px; text-align: left; }
table.ieee-table td { padding: 3.5px 6px; }
.declarations-box { margin-top: 18px; padding-top: 12px; border-top: 1px solid #cbd5e1; font-size: 9.2pt; }
.declarations-box h3 { font-size: 10.5pt; margin: 10px 0 4px; }
.references-box { margin-top: 18px; font-size: 9pt; }
.references-box ol { padding-left: 20px; }
.references-box li { margin-bottom: 4px; }
@media print { body { max-width: none; margin: 0; padding: 0; } }
</style></head><body>
<header class="paper-front">
  <h1 class="paper-title">{{TITLE}}</h1>
  {{AUTHORS_HTML}}
  {{AFFILIATIONS_HTML}}
  {{CORRESPONDING_HTML}}
</header>
{{ABSTRACT_HTML}}
{{KEYWORDS_HTML}}
<main class="paper-body">{{BODY_HTML}}</main>
{{DECLARATIONS_HTML}}
{{REFERENCES_HTML}}
<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/katex.min.js"></script>
<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/contrib/auto-render.min.js" onload="renderMathInElement(document.body,{delimiters:[{left:'$$',right:'$$',display:true},{left:'\\[',right:'\\]',display:true},{left:'$',right:'$',display:false},{left:'\\(',right:'\\)',display:false}],throwOnError:false});"></script>
</body></html>`, fontFamily, fontSize, cols)
}

// GlobalVenueTemplatesDir 返回跨项目复用的全局期刊模板库目录。
func GlobalVenueTemplatesDir() string {
	return filepath.Join(paths.WorkspaceRoot(), "venue_templates_library")
}

func loadTemplatesFromDir(dir string) []VenueTemplate {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var res []VenueTemplate
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err2 := os.ReadFile(filepath.Join(dir, e.Name()))
		if err2 != nil {
			continue
		}
		var t VenueTemplate
		if json.Unmarshal(raw, &t) == nil && strings.TrimSpace(t.ID) != "" {
			res = append(res, t)
		}
	}
	return res
}

// ListVenueTemplates 列出内置模板 + 全局模板库 + 当前项目动态构建并保存的模板（按 ID 去重）。
func ListVenueTemplates(projectDir string) []VenueTemplate {
	out := BuiltinVenueTemplates()
	seen := make(map[string]bool, len(out)+8)
	for _, t := range out {
		seen[t.ID] = true
	}
	for _, dir := range []string{GlobalVenueTemplatesDir(), filepath.Join(projectDir, "templates")} {
		for _, t := range loadTemplatesFromDir(dir) {
			if seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out
}

// FindVenueTemplateByName 在内置与全局/项目模板库中按期刊名匹配已有模板（避免重复生成）。
func FindVenueTemplateByName(projectDir, venueName string) (VenueTemplate, bool) {
	q := strings.ToLower(strings.TrimSpace(venueName))
	if q == "" {
		return VenueTemplate{}, false
	}
	all := ListVenueTemplates(projectDir)
	// 先做精确名称/期刊匹配
	for _, t := range all {
		tv := strings.ToLower(strings.TrimSpace(t.Venue))
		tn := strings.ToLower(strings.TrimSpace(t.Name))
		if tv == q || tn == q {
			return t, true
		}
	}
	// 再做高置信子串匹配（至少 4 字符防止误命中）
	if len(q) >= 4 {
		for _, t := range all {
			tv := strings.ToLower(strings.TrimSpace(t.Venue))
			tn := strings.ToLower(strings.TrimSpace(t.Name))
			if (tv != "" && (strings.Contains(q, tv) || strings.Contains(tv, q))) ||
				(tn != "" && (strings.Contains(q, tn) || strings.Contains(tn, q))) {
				return t, true
			}
		}
	}
	return VenueTemplate{}, false
}

// SaveVenueTemplate 把动态生成的期刊模板同时落盘到当前项目目录与全局模板库（供后续项目直接复用）。
func SaveVenueTemplate(projectDir string, tmpl VenueTemplate) (VenueTemplate, error) {
	if strings.TrimSpace(tmpl.Name) == "" {
		return tmpl, fmt.Errorf("模板名称不能为空")
	}
	if strings.TrimSpace(tmpl.ID) == "" {
		tmpl.ID = fmt.Sprintf("tpl_custom_%d", time.Now().UnixNano())
	}
	tmpl.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if !strings.Contains(tmpl.HTMLTemplate, "{{BODY_HTML}}") {
		tmpl.HTMLTemplate = defaultVenueHTMLTemplate(false, "Times New Roman, 'Noto Serif SC', serif", "10.5pt")
	}
	raw, err := json.MarshalIndent(tmpl, "", "  ")
	if err != nil {
		return tmpl, err
	}
	raw = append(raw, '\n')
	// 写入全局模板库（缓存供下次复用）
	gdir := GlobalVenueTemplatesDir()
	if os.MkdirAll(gdir, 0o755) == nil {
		_ = os.WriteFile(filepath.Join(gdir, tmpl.ID+".json"), raw, 0o644)
	}
	// 写入当前项目模板目录
	dir := filepath.Join(projectDir, "templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return tmpl, err
	}
	return tmpl, os.WriteFile(filepath.Join(dir, tmpl.ID+".json"), raw, 0o644)
}

// BuildDynamicVenueTemplate 由大模型根据目标期刊/会议格式规范（可结合联网检索结果）实时构建 HTML+LaTeX 参数化模板。
func BuildDynamicVenueTemplate(ctx context.Context, venueName, requirements string, baseReq llm.CallRequest, model string) (VenueTemplate, error) {
	venue := strings.TrimSpace(venueName)
	if venue == "" {
		return VenueTemplate{}, fmt.Errorf("请指定目标期刊或会议名称")
	}
	req := baseReq
	if strings.TrimSpace(model) != "" {
		req.Model = model
	}
	req.SystemInput = `You are a scientific journal typesetting engineer.
Given a target journal/conference and formatting guidelines, build a ready-to-fill publication template in STRICT JSON:
{"name": "Readable Template Name", "venue": "...", "description": "Short summary of column layout, fonts, front-matter, declarations, citation style", "source_note": "Key venue rules followed", "html_template": "Full standalone HTML5 document with @page and @media print CSS", "latex_template": "Full compilable LaTeX document"}

MANDATORY PLACEHOLDERS in html_template (do NOT hardcode fake authors or fake text):
{{TITLE}}, {{AUTHORS_HTML}}, {{AFFILIATIONS_HTML}}, {{CORRESPONDING_HTML}}, {{ABSTRACT_HTML}}, {{KEYWORDS_HTML}}, {{BODY_HTML}}, {{DECLARATIONS_HTML}}, {{REFERENCES_HTML}}.

MANDATORY PLACEHOLDERS in latex_template:
{{TITLE}}, {{AUTHORS_LATEX}}, {{FUNDING_LATEX}}, {{ABSTRACT_LATEX}}, {{KEYWORDS_LATEX}}, {{BODY_LATEX}}, {{DECLARATIONS_LATEX}}.`
	req.UserInput = fmt.Sprintf("Target Venue: %s\nFormatting & Declaration Requirements:\n%s\n\nGenerate the parameterized HTML5 print template and LaTeX template strictly as JSON.", venue, strings.TrimSpace(requirements))
	cfg := appcfg.Load()
	maxOut := cfg.MaxOutputTokens
	if maxOut < 6144 {
		maxOut = 6144
	}
	if maxOut > 12288 {
		maxOut = 12288
	}
	req.MaxCompletionTokens = maxOut
	req.Timeout = time.Duration(maxIntPub(cfg.RequestTimeout, 120)) * time.Second
	req.Node = "venue_template_builder"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return VenueTemplate{}, err
	}
	raw := strings.TrimSpace(resp.Content)
	if idx := strings.Index(raw, "</think>"); idx >= 0 {
		raw = strings.TrimSpace(raw[idx+len("</think>"):])
	}
	if i, j := strings.Index(raw, "{"), strings.LastIndex(raw, "}"); i >= 0 && j > i {
		raw = raw[i : j+1]
	}
	var parsed VenueTemplate
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || strings.TrimSpace(parsed.HTMLTemplate) == "" {
		// 若 JSON 失败则基于期刊风格启发式回退（双栏 IEEE/ACM/CVPR vs 单栏 Nature/中文期刊）
		twoCol := strings.Contains(strings.ToLower(venue), "ieee") || strings.Contains(strings.ToLower(venue), "acm") || strings.Contains(strings.ToLower(venue), "cvpr")
		parsed = VenueTemplate{
			Name:          venue + "（动态模板）",
			Venue:         venue,
			Description:   "按 " + venue + " 要求构建的动态出版模板",
			SourceNote:    requirements,
			HTMLTemplate:  defaultVenueHTMLTemplate(twoCol, "Times New Roman, 'Noto Serif SC', serif", "10pt"),
			LaTeXTemplate: BuiltinVenueTemplates()[0].LaTeXTemplate,
		}
	}
	if strings.TrimSpace(parsed.Name) == "" {
		parsed.Name = venue
	}
	if strings.TrimSpace(parsed.Venue) == "" {
		parsed.Venue = venue
	}
	parsed.ID = fmt.Sprintf("tpl_%d", time.Now().UnixNano())
	parsed.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return parsed, nil
}

var reMDImgPub = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)

func isChineseManuscript(title, absText string) bool {
	sample := title + " " + absText
	cjk, total := 0, 0
	for _, r := range sample {
		if r <= ' ' {
			continue
		}
		total++
		if r >= 0x4E00 && r <= 0x9FFF {
			cjk++
		}
	}
	return total > 0 && cjk*5 >= total
}

// RenderWithVenueTemplate 把真实论文元数据、章节正文、图片与编号参考文献确定性填充到目标期刊模板中。
func RenderWithVenueTemplate(tmpl VenueTemplate, title string, meta PaperMetadata, sections []ExportSection, cards []research.PaperCard) (htmlDoc string, latexDoc string) {
	secs := sortedSections(sections)
	if strings.TrimSpace(title) == "" {
		title = "Untitled Research Manuscript"
	}
	// 建立按出现顺序编号的参考文献映射
	cardByKey := map[string]research.PaperCard{}
	for _, c := range cards {
		if k := strings.ToLower(strings.TrimSpace(c.CiteKey)); k != "" {
			if _, ok := cardByKey[k]; !ok {
				cardByKey[k] = c
			}
		}
	}
	citeIdx := map[string]int{}
	var cited []research.PaperCard
	for _, s := range secs {
		for _, m := range reIEEECite.FindAllStringSubmatch(s.Content, -1) {
			if len(m) < 2 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(m[1]))
			if _, ok := citeIdx[k]; !ok {
				if c, ex := cardByKey[k]; ex {
					cited = append(cited, c)
					citeIdx[k] = len(cited)
				}
			}
		}
	}
	var absText string
	var bodyHTML, bodyLaTeX strings.Builder
	for _, s := range secs {
		low := strings.ToLower(strings.TrimSpace(s.ID + " " + s.Title))
		if absText == "" && (strings.Contains(low, "abstract") || strings.Contains(low, "摘要")) {
			absText = strings.TrimSpace(s.Content)
			continue
		}
		fmt.Fprintf(&bodyHTML, "<h2>%s</h2>\n%s\n", html.EscapeString(s.Title), venueSectionBodyHTML(s.Content, citeIdx))
		fmt.Fprintf(&bodyLaTeX, "\\section{%s}\n%s\n\n", s.Title, strings.TrimSpace(s.Content))
	}
	authorsHTML, affHTML, corrHTML, authorsLaTeX := formatAuthorsAndAffs(meta)
	zh := isChineseManuscript(title, absText)
	htmlTpl := tmpl.HTMLTemplate
	if !strings.Contains(htmlTpl, "{{BODY_HTML}}") {
		htmlTpl = defaultVenueHTMLTemplate(false, "Times New Roman, 'Noto Serif SC', serif", "10.5pt")
	}
	absHTML := ""
	if absText != "" {
		// 若自定义模板已在 {{ABSTRACT_HTML}} 前自带 Abstract— / Abstract&mdash;，不重复叠加前缀
		absSlot := strings.Index(htmlTpl, "{{ABSTRACT_HTML}}")
		preAbs := ""
		if absSlot > 0 {
			preAbs = htmlTpl[:absSlot]
		}
		tplHasAbsLabel := strings.Contains(preAbs, "Abstract—") || strings.Contains(preAbs, "Abstract&mdash;") || strings.Contains(preAbs, "Abstract&#8212;")
		if tplHasAbsLabel {
			absHTML = fmt.Sprintf(`<section class="abstract-box">%s</section>`, ieeeInlineHTML(absText, citeIdx))
		} else if zh {
			absHTML = fmt.Sprintf(`<section class="abstract-box"><strong>摘要：</strong>%s</section>`, ieeeInlineHTML(absText, citeIdx))
		} else {
			absHTML = fmt.Sprintf(`<section class="abstract-box"><strong>Abstract—</strong>%s</section>`, ieeeInlineHTML(absText, citeIdx))
		}
	}
	kwHTML, kwLaTeX := "", strings.Join(meta.Keywords, ", ")
	if len(meta.Keywords) > 0 {
		kwSlot := strings.Index(htmlTpl, "{{KEYWORDS_HTML}}")
		preKw := ""
		if kwSlot > 0 {
			preKw = htmlTpl[:kwSlot]
		}
		tplHasKwLabel := strings.Contains(preKw, "Index Terms—") || strings.Contains(preKw, "Index Terms&mdash;") || strings.Contains(preKw, "Index Terms&#8212;")
		if tplHasKwLabel {
			kwHTML = fmt.Sprintf(`<div class="keywords-line">%s</div>`, html.EscapeString(strings.Join(meta.Keywords, "; ")))
		} else if zh {
			kwHTML = fmt.Sprintf(`<div class="keywords-line"><strong>关键词：</strong>%s</div>`, html.EscapeString(strings.Join(meta.Keywords, "；")))
		} else {
			kwHTML = fmt.Sprintf(`<div class="keywords-line"><strong>Index Terms—</strong>%s</div>`, html.EscapeString(strings.Join(meta.Keywords, ", ")))
		}
	}
	declHTML, declLaTeX := formatDeclarations(meta, zh)
	refHTML := formatReferencesHTML(cited, zh)

	htmlDoc = strings.NewReplacer(
		"{{TITLE}}", html.EscapeString(title),
		"{{AUTHORS_HTML}}", authorsHTML,
		"{{AFFILIATIONS_HTML}}", affHTML,
		"{{CORRESPONDING_HTML}}", corrHTML,
		"{{ABSTRACT_HTML}}", absHTML,
		"{{KEYWORDS_HTML}}", kwHTML,
		"{{BODY_HTML}}", bodyHTML.String(),
		"{{DECLARATIONS_HTML}}", declHTML,
		"{{REFERENCES_HTML}}", refHTML,
	).Replace(htmlTpl)

	latTpl := tmpl.LaTeXTemplate
	if strings.TrimSpace(latTpl) == "" {
		latTpl = BuiltinVenueTemplates()[0].LaTeXTemplate
	}
	latexDoc = strings.NewReplacer(
		"{{TITLE}}", title,
		"{{AUTHORS_LATEX}}", authorsLaTeX,
		"{{FUNDING_LATEX}}", meta.Funding,
		"{{ABSTRACT_LATEX}}", absText,
		"{{KEYWORDS_LATEX}}", kwLaTeX,
		"{{BODY_LATEX}}", bodyLaTeX.String(),
		"{{DECLARATIONS_LATEX}}", declLaTeX,
	).Replace(latTpl)
	return htmlDoc, latexDoc
}

func venueSectionBodyHTML(md string, citeIdx map[string]int) string {
	// 把独立行的 Markdown 图片 ![caption](url) 转成 <figure> 块，其余复用 ieeeSectionBodyHTML
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder
	var chunk []string
	flush := func() {
		if len(chunk) == 0 {
			return
		}
		out.WriteString(ieeeSectionBodyHTML(strings.Join(chunk, "\n"), citeIdx))
		chunk = nil
	}
	for _, ln := range lines {
		if m := reMDImgPub.FindStringSubmatch(strings.TrimSpace(ln)); m != nil && strings.TrimSpace(ln) == m[0] {
			flush()
			fmt.Fprintf(&out, `<figure class="paper-fig"><img src="%s" alt="%s"/><figcaption>%s</figcaption></figure>`+"\n",
				html.EscapeString(m[2]), html.EscapeString(m[1]), html.EscapeString(m[1]))
			continue
		}
		chunk = append(chunk, ln)
	}
	flush()
	return out.String()
}

func formatAuthorsAndAffs(meta PaperMetadata) (authorsHTML, affHTML, corrHTML, authorsLaTeX string) {
	var aParts, aLat, corrParts []string
	for _, a := range meta.Authors {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			continue
		}
		sup := strings.TrimSpace(a.AffiliationID)
		if sup == "" {
			sup = strings.TrimSpace(a.AffiliationIDs)
		}
		star := ""
		if a.Corresponding {
			star = "*"
			cInfo := name
			if a.Email != "" {
				cInfo += " (" + a.Email + ")"
			}
			if a.ORCID != "" {
				cInfo += " [ORCID: " + a.ORCID + "]"
			}
			corrParts = append(corrParts, cInfo)
		}
		if sup != "" || star != "" {
			aParts = append(aParts, fmt.Sprintf("%s<sup>%s%s</sup>", html.EscapeString(name), html.EscapeString(sup), star))
		} else {
			aParts = append(aParts, html.EscapeString(name))
		}
		aLat = append(aLat, name)
	}
	if len(aParts) > 0 {
		authorsHTML = `<div class="authors-line">` + strings.Join(aParts, ", ") + `</div>`
	}
	var affParts []string
	for _, af := range meta.Affiliations {
		parts := []string{}
		for _, p := range []string{af.Department, af.Institution, af.Name, af.City, af.Country, af.Location} {
			if t := strings.TrimSpace(p); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) == 0 {
			continue
		}
		affParts = append(affParts, fmt.Sprintf("<sup>%s</sup>%s", html.EscapeString(af.ID), html.EscapeString(strings.Join(parts, ", "))))
	}
	if len(affParts) > 0 {
		affHTML = `<div class="affiliations-line">` + strings.Join(affParts, " &nbsp;·&nbsp; ") + `</div>`
	}
	if len(corrParts) > 0 {
		corrHTML = `<div class="corresponding-line">* Corresponding author: ` + html.EscapeString(strings.Join(corrParts, "; ")) + `</div>`
	}
	authorsLaTeX = strings.Join(aLat, ` \and `)
	return
}

func formatDeclarations(meta PaperMetadata, zh bool) (string, string) {
	rows := []struct{ en, cn, body string }{
		{"Funding", "基金资助", meta.Funding},
		{"Acknowledgements", "致谢", meta.Acknowledgements},
		{"Author Contributions (CRediT)", "作者贡献", meta.AuthorContributions},
		{"Competing Interests", "利益冲突声明", meta.CompetingInterests},
		{"Data and Code Availability", "数据与代码可用性", meta.DataAvailability},
		{"Ethics Statement", "伦理声明", meta.EthicsStatement},
	}
	var hb, lb strings.Builder
	any := false
	heading := "Declarations &amp; Statements"
	if zh {
		heading = "声明与致谢"
	}
	for _, r := range rows {
		if strings.TrimSpace(r.body) == "" {
			continue
		}
		if !any {
			hb.WriteString(`<section class="declarations-box"><h2>` + heading + `</h2>`)
			any = true
		}
		label := r.en
		if zh {
			label = r.cn
		}
		fmt.Fprintf(&hb, "<h3>%s</h3><p>%s</p>\n", html.EscapeString(label), html.EscapeString(r.body))
		fmt.Fprintf(&lb, "\\subsection*{%s}\n%s\n\n", label, strings.TrimSpace(r.body))
	}
	if any {
		hb.WriteString("</section>")
	}
	return hb.String(), lb.String()
}

func formatReferencesHTML(cited []research.PaperCard, zh bool) string {
	if len(cited) == 0 {
		return ""
	}
	heading := "References"
	if zh {
		heading = "参考文献"
	}
	var sb strings.Builder
	sb.WriteString(`<section class="references-box"><h2>` + heading + `</h2><ol>`)
	for _, c := range cited {
		fmt.Fprintf(&sb, "<li>%s (%d). <em>%s</em>. %s</li>\n",
			html.EscapeString(formatAuthorsShort(c.Authors)), c.Year, html.EscapeString(c.Title), html.EscapeString(c.Venue))
	}
	sb.WriteString("</ol></section>")
	return sb.String()
}

func maxIntPub(a, b int) int {
	if a > b {
		return a
	}
	return b
}
