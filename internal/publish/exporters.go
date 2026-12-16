package publish

import (
	"archive/zip"
	"bytes"
	"fmt"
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

func ExportMarkdown(title string, sections []ExportSection, figures []FigureAsset, cards []research.PaperCard) string {
	secs := sortedSections(sections)
	var sb strings.Builder
	if strings.TrimSpace(title) == "" {
		title = "Untitled Research Manuscript"
	}
	sb.WriteString("# " + title + "\n\n")
	for _, s := range secs {
		sb.WriteString("## " + s.Title + "\n\n")
		sb.WriteString(strings.TrimSpace(s.Content) + "\n\n")
		for _, f := range figures {
			if f.SectionID == s.ID && f.Format == "mermaid" {
				sb.WriteString(fmt.Sprintf("### Figure: %s\n\n```mermaid\n%s\n```\n*%s*\n\n", f.Title, f.Code, f.Caption))
			}
		}
	}
	if len(cards) > 0 {
		sb.WriteString("## References\n\n")
		for i, c := range cards {
			sb.WriteString(fmt.Sprintf("%d. [%s] %s (%d). *%s*. %s\n", i+1, c.CiteKey, c.Authors, c.Year, c.Title, c.URL))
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
