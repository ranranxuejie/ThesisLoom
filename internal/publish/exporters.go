package publish

import (
	"archive/zip"
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"thesisloom/internal/research"
)

type ExportSection struct {
	ID      string
	Title   string
	Order   int
	Content string
}

func ExportBibTeX(cards []research.PaperCard) string {
	if len(cards) == 0 {
		return "% No verified PaperCards available yet.\n"
	}
	var sb strings.Builder
	for _, c := range cards {
		bib := strings.TrimSpace(c.BibTeX)
		if bib == "" {
			bib = research.BuildBibTeX(c)
		}
		sb.WriteString(bib)
		sb.WriteString("\n\n")
	}
	return sb.String()
}

func formatAuthorsShort(authors string) string {
	parts := strings.Split(authors, ",")
	if len(parts) <= 6 {
		return strings.TrimSpace(authors)
	}
	return strings.TrimSpace(parts[0]) + " et al."
}

func hasCJKText(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func ExportMarkdown(title string, sections []ExportSection, figures []FigureAsset, cards []research.PaperCard) string {
	secs := sortedSections(sections)
	var sb strings.Builder
	if strings.TrimSpace(title) == "" {
		title = "Untitled Research Manuscript"
	}
	// 建立按正文中首次引用顺序编号的参考文献映射（只导出被正文引用的文献，杜绝无关噪音文献混入）
	cardByKey := map[string]research.PaperCard{}
	for _, c := range cards {
		k := strings.ToLower(strings.TrimSpace(c.CiteKey))
		if k != "" {
			if _, exists := cardByKey[k]; !exists {
				cardByKey[k] = c
			}
		}
	}
	citeNum := map[string]int{}
	citedCards := make([]research.PaperCard, 0, len(cards))
	for _, s := range secs {
		for _, m := range reIEEECite.FindAllStringSubmatch(s.Content, -1) {
			if len(m) < 2 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(m[1]))
			if _, ok := citeNum[k]; !ok {
				if c, exists := cardByKey[k]; exists {
					citedCards = append(citedCards, c)
					citeNum[k] = len(citedCards)
				}
			}
		}
	}

	sb.WriteString("# " + title + "\n\n")
	isZH := hasCJKText(title)
	reSubSec3 := regexp.MustCompile(`^\d+\.\d+\.\d+\b`)
	reSubSec2 := regexp.MustCompile(`^\d+\.\d+\b`)
	for _, s := range secs {
		if hasCJKText(s.Title) || hasCJKText(s.Content) {
			isZH = true
		}
		trimmedTitle := strings.TrimSpace(s.Title)
		headingPrefix := "## "
		if reSubSec3.MatchString(trimmedTitle) {
			headingPrefix = "#### "
		} else if reSubSec2.MatchString(trimmedTitle) {
			headingPrefix = "### "
		}
		sb.WriteString(headingPrefix + trimmedTitle + "\n\n")
		body := strings.TrimSpace(s.Content)
		// 归一化异常 5 级以上井号标题
		body = regexp.MustCompile(`(?m)^#{5,}\s+`).ReplaceAllString(body, "### ")
		// 将 [cite:key] 渲染为标准编号 [N]
		body = reIEEECite.ReplaceAllStringFunc(body, func(m string) string {
			sub := reIEEECite.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			k := strings.ToLower(strings.TrimSpace(sub[1]))
			if n, ok := citeNum[k]; ok {
				return fmt.Sprintf("[%d]", n)
			}
			return m
		})
		sb.WriteString(body + "\n\n")
	}
	if len(citedCards) > 0 {
		if isZH {
			sb.WriteString("## 参考文献\n\n")
		} else {
			sb.WriteString("## References\n\n")
		}
		for i, c := range citedCards {
			sb.WriteString(fmt.Sprintf("[%d] %s (%d). *%s*. %s %s\n", i+1, formatAuthorsShort(c.Authors), c.Year, c.Title, c.Venue, c.URL))
		}
	}
	return sb.String()
}

func ExportLaTeX(title, templateName string, sections []ExportSection, cards []research.PaperCard) string {
	secs := sortedSections(sections)
	if strings.TrimSpace(title) == "" {
		title = "Untitled Research Manuscript"
	}
	docClass := `\documentclass[11pt]{article}`
	extraPkg := `\usepackage[utf8]{inputenc}`
	switch strings.ToLower(strings.TrimSpace(templateName)) {
	case "ieee":
		docClass = `\documentclass[conference]{IEEEtran}`
	case "acm":
		docClass = `\documentclass[sigconf]{acmart}`
	case "chinese_thesis":
		docClass = `\documentclass[12pt,a4paper]{ctexart}`
		extraPkg = `\usepackage{amsmath,graphicx,hyperref}`
	}
	var sb strings.Builder
	sb.WriteString(docClass + "\n" + extraPkg + "\n" + `\usepackage{booktabs}` + "\n")
	sb.WriteString(fmt.Sprintf(`\title{%s}`+"\n", escapeTeX(title)))
	sb.WriteString(`\author{ThesisLoom Studio}` + "\n" + `\begin{document}` + "\n" + `\maketitle` + "\n\n")
	for _, s := range secs {
		sb.WriteString(fmt.Sprintf(`\section{%s}`+"\n\n%s\n\n", escapeTeX(s.Title), strings.TrimSpace(s.Content)))
	}
	if len(cards) > 0 {
		sb.WriteString(`\begin{thebibliography}{99}` + "\n")
		for _, c := range cards {
			sb.WriteString(fmt.Sprintf(`\bibitem{%s} %s. %s (%d). %s.`+"\n",
				c.CiteKey, escapeTeX(c.Authors), escapeTeX(c.Title), c.Year, escapeTeX(c.URL)))
		}
		sb.WriteString(`\end{thebibliography}` + "\n")
	}
	sb.WriteString(`\end{document}` + "\n")
	return sb.String()
}

func ExportDOCX(title string, sections []ExportSection, cards []research.PaperCard) ([]byte, error) {
	secs := sortedSections(sections)
	if strings.TrimSpace(title) == "" {
		title = "Untitled Research Manuscript"
	}
	var body strings.Builder
	body.WriteString(docxPara(title, "Heading1"))
	for _, s := range secs {
		body.WriteString(docxPara(s.Title, "Heading2"))
		for _, line := range strings.Split(strings.ReplaceAll(s.Content, "\r\n", "\n"), "\n") {
			t := strings.TrimSpace(line)
			if t == "" {
				continue
			}
			body.WriteString(docxPara(t, "Normal"))
		}
	}
	if len(cards) > 0 {
		body.WriteString(docxPara("References", "Heading2"))
		for i, c := range cards {
			body.WriteString(docxPara(fmt.Sprintf("[%d] (%s) %s. %s (%d). %s", i+1, c.CiteKey, c.Authors, c.Title, c.Year, c.URL), "Normal"))
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:rPr><w:b/><w:sz w:val="36"/></w:rPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:rPr><w:b/><w:sz w:val="28"/></w:rPr></w:style>
</w:styles>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `<w:sectPr/></w:body></w:document>`,
	}
	for name, content := range files {
		fw, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func docxPara(text, style string) string {
	return fmt.Sprintf(`<w:p><w:pPr><w:pStyle w:val="%s"/></w:pPr><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, style, escapeXML(text))
}

func sortedSections(in []ExportSection) []ExportSection {
	out := append([]ExportSection(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func escapeTeX(s string) string {
	r := strings.NewReplacer(`&`, `\&`, `%`, `\%`, `$`, `\$`, `#`, `\#`, `_`, `\_`)
	return r.Replace(s)
}
