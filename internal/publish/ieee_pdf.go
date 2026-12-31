package publish

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"mime"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/research"
)

var (
	reIEEEBold    = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reIEEECite    = regexp.MustCompile(`\[cite:([^\]]+)\]`)
	reIEEECode    = regexp.MustCompile("`([^`\\n]+)`")
	reIEEEHeading = regexp.MustCompile(`^(#{1,8})\s+(.+)$`)
	reIEEEImage   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)
)

func ieeeInlineHTML(raw string, citeIndex map[string]int) string {
	s := html.EscapeString(raw)
	s = reIEEECite.ReplaceAllStringFunc(s, func(m string) string {
		sub := reIEEECite.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		key := strings.ToLower(strings.TrimSpace(sub[1]))
		if n, ok := citeIndex[key]; ok {
			return fmt.Sprintf("[%d]", n)
		}
		return fmt.Sprintf("[%s]", sub[1])
	})
	s = reIEEEBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = reIEEECode.ReplaceAllString(s, "<code>$1</code>")
	return s
}

func ieeeSectionBodyHTML(md string, citeIndex map[string]int) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder
	i := 0
	for i < len(lines) {
		tr := strings.TrimSpace(lines[i])
		if tr == "" {
			i++
			continue
		}
		if strings.HasPrefix(tr, ieeeImageTokenPrefix) {
			out.WriteString(tr + "\n")
			i++
			continue
		}
		if hm := reIEEEHeading.FindStringSubmatch(tr); hm != nil {
			lv := len(hm[1])
			if lv < 3 {
				lv = 3
			}
			if lv > 4 {
				lv = 4
			}
			fmt.Fprintf(&out, "<h%d>%s</h%d>\n", lv, ieeeInlineHTML(hm[2], citeIndex), lv)
			i++
			continue
		}
		if strings.HasPrefix(tr, ">") {
			var ql []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				ql = append(ql, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
				i++
			}
			joined := strings.Join(ql, "\n")
			cls := "ieee-quote"
			if strings.Contains(joined, "图片占位符") {
				cls = "ieee-figbox"
			}
			out.WriteString("<div class=\"" + cls + "\">")
			for _, q := range ql {
				if q != "" {
					fmt.Fprintf(&out, "<p>%s</p>", ieeeInlineHTML(q, citeIndex))
				}
			}
			out.WriteString("</div>\n")
			continue
		}
		// GFM table
		if strings.Contains(tr, "|") && i+1 < len(lines) && strings.Contains(lines[i+1], "---") && strings.Contains(lines[i+1], "|") {
			splitRow := func(ln string) []string {
				ln = strings.Trim(strings.TrimSpace(ln), "|")
				parts := strings.Split(ln, "|")
				for j := range parts {
					parts[j] = strings.TrimSpace(parts[j])
				}
				return parts
			}
			headers := splitRow(lines[i])
			i += 2
			out.WriteString("<table class=\"ieee-table\"><thead><tr>")
			for _, h := range headers {
				fmt.Fprintf(&out, "<th>%s</th>", ieeeInlineHTML(h, citeIndex))
			}
			out.WriteString("</tr></thead><tbody>")
			for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
				out.WriteString("<tr>")
				for _, c := range splitRow(lines[i]) {
					fmt.Fprintf(&out, "<td>%s</td>", ieeeInlineHTML(c, citeIndex))
				}
				out.WriteString("</tr>")
				i++
			}
			out.WriteString("</tbody></table>\n")
			continue
		}
		// Display math $$ ... $$
		if strings.HasPrefix(tr, "$$") {
			var mb []string
			mb = append(mb, tr)
			if !strings.HasSuffix(tr, "$$") || len(tr) == 2 {
				i++
				for i < len(lines) {
					mb = append(mb, lines[i])
					if strings.Contains(lines[i], "$$") {
						break
					}
					i++
				}
			}
			i++
			fmt.Fprintf(&out, "<div class=\"ieee-math\">%s</div>\n", html.EscapeString(strings.Join(mb, "\n")))
			continue
		}
		// Unordered / Ordered lists
		if strings.HasPrefix(tr, "- ") || strings.HasPrefix(tr, "* ") {
			out.WriteString("<ul class=\"ieee-list\">\n")
			for i < len(lines) {
				lt := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(lt, "- ") && !strings.HasPrefix(lt, "* ") {
					break
				}
				fmt.Fprintf(&out, "<li>%s</li>\n", ieeeInlineHTML(strings.TrimSpace(lt[2:]), citeIndex))
				i++
			}
			out.WriteString("</ul>\n")
			continue
		}
		// Paragraph（确保无论遇到何种异常行都严格递增 i，杜绝死循环）
		var pl []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if len(pl) > 0 && (t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "$$") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ")) {
				break
			}
			if len(pl) > 0 && strings.Contains(t, "|") && i+1 < len(lines) && strings.Contains(lines[i+1], "---") {
				break
			}
			pl = append(pl, t)
			i++
		}
		if len(pl) > 0 {
			fmt.Fprintf(&out, "<p>%s</p>\n", ieeeInlineHTML(strings.Join(pl, " "), citeIndex))
		}
	}
	return out.String()
}

func toRoman(n int) string {
	vals := []int{10, 9, 5, 4, 1}
	syms := []string{"X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

const ieeeImageTokenPrefix = "IEEEIMAGETOKEN"

// embedFigureImages replaces Markdown image lines with data-URI <figure>
// blocks. The renderer runs headless Chrome from a temporary directory, so
// relative figure paths and the local API URL would otherwise not load.
func embedFigureImages(md, workspaceRoot string, counter *int, tokens map[string]string) string {
	return reIEEEImage.ReplaceAllStringFunc(md, func(match string) string {
		sub := reIEEEImage.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		alt := strings.TrimSpace(sub[1])
		src := figureDataURI(strings.TrimSpace(sub[2]), workspaceRoot)
		if src == "" {
			return match
		}
		token := fmt.Sprintf("%s%dX", ieeeImageTokenPrefix, *counter)
		*counter = *counter + 1
		tokens[token] = fmt.Sprintf(
			`<figure class="ieee-figure"><img src="%s" alt="%s"><figcaption>%s</figcaption></figure>`,
			src, html.EscapeString(alt), html.EscapeString(alt),
		)
		return "\n\n" + token + "\n\n"
	})
}

func figureDataURI(target, workspaceRoot string) string {
	u, err := url.Parse(target)
	if err != nil || u.Path != "/api/v4/figures/file" {
		return ""
	}
	project := filepath.Base(strings.TrimSpace(u.Query().Get("project")))
	name := filepath.Base(strings.TrimSpace(u.Query().Get("name")))
	if project == "" || project == "." || name == "" || name == "." {
		return ""
	}
	path := filepath.Join(workspaceRoot, "projects", project, "figures", name)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if mimeType == "" {
		mimeType = "image/png"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// ExportIEEEHTML 生成 IEEE Transactions 双栏学术排版 HTML（内置 KaTeX 数学公式自动渲染）。
func ExportIEEEHTML(title string, sections []ExportSection, cards []research.PaperCard, workspaceRoot string) string {
	ordered := append([]ExportSection(nil), sections...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Order < ordered[j].Order })

	// 按引用顺序为 PaperCards 编号
	citeIndex := map[string]int{}
	citedCards := make([]research.PaperCard, 0, len(cards))
	cardByKey := map[string]research.PaperCard{}
	for _, c := range cards {
		if k := strings.ToLower(strings.TrimSpace(c.CiteKey)); k != "" {
			cardByKey[k] = c
		}
	}
	for _, s := range ordered {
		for _, m := range reIEEECite.FindAllStringSubmatch(s.Content, -1) {
			if len(m) < 2 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(m[1]))
			if _, exists := citeIndex[k]; !exists {
				if c, ok := cardByKey[k]; ok {
					citedCards = append(citedCards, c)
					citeIndex[k] = len(citedCards)
				}
			}
		}
	}
	// 若正文未匹配到 cite_key，也附上已检索文献前 20 篇作为参考列表
	if len(citedCards) == 0 {
		for i, c := range cards {
			if i >= 20 {
				break
			}
			citedCards = append(citedCards, c)
			if k := strings.ToLower(strings.TrimSpace(c.CiteKey)); k != "" {
				citeIndex[k] = len(citedCards)
			}
		}
	}

	katexDir := filepath.Join(workspaceRoot, "desktop_ui", "node_modules", "katex", "dist")
	katexHead := ""
	if st, err := os.Stat(filepath.Join(katexDir, "katex.min.js")); err == nil && !st.IsDir() {
		base := "file:///" + filepath.ToSlash(katexDir)
		katexHead = fmt.Sprintf(
			`<link rel="stylesheet" href="%s/katex.min.css">
<script src="%s/katex.min.js"></script>
<script src="%s/contrib/auto-render.min.js"></script>`, base, base, base)
	}

	var body strings.Builder
	imageTokens := map[string]string{}
	imageCounter := 0
	secIdx := 0
	for _, s := range ordered {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		content := embedFigureImages(s.Content, workspaceRoot, &imageCounter, imageTokens)
		if strings.EqualFold(s.ID, "abstract") || strings.EqualFold(strings.TrimSpace(s.Title), "Abstract") {
			fmt.Fprintf(&body, `<div class="ieee-abstract"><strong>Abstract—</strong>%s</div>`+"\n",
				ieeeInlineHTML(strings.TrimSpace(content), citeIndex))
			continue
		}
		secIdx++
		cleanTitle := strings.TrimSpace(regexp.MustCompile(`^\d+[\.\s]+`).ReplaceAllString(strings.TrimSpace(s.Title), ""))
		fmt.Fprintf(&body, "<h2>%s. %s</h2>\n%s\n", toRoman(secIdx), html.EscapeString(strings.ToUpper(cleanTitle)), ieeeSectionBodyHTML(content, citeIndex))
	}

	if len(citedCards) > 0 {
		body.WriteString("<h2>REFERENCES</h2>\n<ol class=\"ieee-refs\">\n")
		for idx, c := range citedCards {
			fmt.Fprintf(&body, "<li>[%d] %s, \"%s,\" <em>%s</em>, %d.</li>\n",
				idx+1, html.EscapeString(c.Authors), html.EscapeString(c.Title), html.EscapeString(c.Venue), c.Year)
		}
		body.WriteString("</ol>\n")
	}
	bodyHTML := body.String()
	for token, replacement := range imageTokens {
		bodyHTML = strings.ReplaceAll(bodyHTML, token, replacement)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>%s</title>
%s
<style>
@page { size: A4; margin: 16mm 14mm 18mm 14mm; }
body { margin: 0; color: #111; font-family: "Times New Roman", "SimSun", "Noto Serif SC", serif; font-size: 9.5pt; line-height: 1.42; }
header.ieee-title { text-align: center; margin-bottom: 14pt; padding-bottom: 8pt; border-bottom: 0.5pt solid #ccc; }
header.ieee-title h1 { font-size: 18pt; line-height: 1.28; font-weight: 700; margin: 0 0 6pt; }
header.ieee-title .meta { font-size: 9pt; color: #444; }
main.ieee-cols { column-count: 2; column-gap: 16pt; text-align: justify; }
.ieee-abstract { font-size: 9pt; font-weight: 500; margin-bottom: 10pt; }
h2 { font-size: 10pt; font-weight: 700; text-align: center; letter-spacing: 0.4pt; margin: 12pt 0 5pt; break-after: avoid; }
h3 { font-size: 9.5pt; font-style: italic; font-weight: 700; margin: 8pt 0 3pt; break-after: avoid; }
h4 { font-size: 9.2pt; font-weight: 600; margin: 6pt 0 2pt; break-after: avoid; }
p { margin: 0 0 5pt; text-indent: 1.5em; }
.ieee-abstract p, .ieee-figbox p, .ieee-quote p { text-indent: 0; }
.ieee-math { margin: 6pt 0; text-align: center; overflow-x: auto; break-inside: avoid; }
.ieee-table { width: 100%%; border-collapse: collapse; margin: 8pt 0; font-size: 7.8pt; line-height: 1.3; border-top: 1.2pt solid #000; border-bottom: 1.2pt solid #000; break-inside: avoid; }
.ieee-table th { border-bottom: 0.6pt solid #000; padding: 3pt 4pt; text-align: left; font-weight: 700; }
.ieee-table td { padding: 2.5pt 4pt; border-bottom: 0.3pt solid #ddd; }
.ieee-figbox { border: 1pt dashed #2563eb; background: #f4f7ff; padding: 6pt 8pt; margin: 8pt 0; font-size: 8.2pt; line-height: 1.38; break-inside: avoid; }
.ieee-figure { margin: 8pt 0; break-inside: avoid; }
.ieee-figure img { width: 100%%; height: auto; display: block; }
.ieee-figure figcaption { font-size: 8pt; line-height: 1.35; margin-top: 3pt; color: #333; }
.ieee-quote { border-left: 2pt solid #888; padding-left: 6pt; margin: 6pt 0; font-size: 8.5pt; color: #333; }
ol.ieee-refs { list-style: none; padding: 0; margin: 4pt 0 0; font-size: 8pt; line-height: 1.32; }
ol.ieee-refs li { margin-bottom: 3pt; text-align: left; }
code { font-family: Consolas, monospace; font-size: 8pt; background: #f3f4f6; padding: 0 2pt; }
</style>
</head>
<body>
<header class="ieee-title">
  <h1>%s</h1>
  <div class="meta">ThesisLoom Academic Manuscript · IEEE Two-Column Render · %s</div>
</header>
<main class="ieee-cols">
%s
</main>
<script>
if (typeof renderMathInElement === "function") {
  renderMathInElement(document.body, {
    delimiters: [
      {left: "$$", right: "$$", display: true},
      {left: "\\[", right: "\\]", display: true},
      {left: "$", right: "$", display: false},
      {left: "\\(", right: "\\)", display: false}
    ],
    throwOnError: false
  });
}
</script>
</body>
</html>`, html.EscapeString(title), katexHead, html.EscapeString(title), time.Now().Format("2006-01-02"), bodyHTML)
}

func findHeadlessBrowser() string {
	candidates := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	for _, bin := range []string{"msedge", "chrome", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}

// HasHeadlessBrowser 探测本机是否存在可用于无头 PDF 排版的 Edge/Chrome/Chromium。
func HasHeadlessBrowser() bool {
	return findHeadlessBrowser() != ""
}

func renderHTMLToPDFBytes(docHTML string) ([]byte, error) {
	browser := findHeadlessBrowser()
	if browser == "" {
		return nil, fmt.Errorf("未检测到 Edge/Chrome/Chromium，无法无头渲染 PDF")
	}
	tmpDir, err := os.MkdirTemp("", "thesisloom-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	htmlPath := filepath.Join(tmpDir, "paper.html")
	pdfPath := filepath.Join(tmpDir, "paper.pdf")
	if err := os.WriteFile(htmlPath, []byte(docHTML), 0o644); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	fileURL := "file:///" + filepath.ToSlash(htmlPath)
	cmd := exec.CommandContext(ctx, browser,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--no-pdf-header-footer",
		"--virtual-time-budget=6000",
		"--print-to-pdf="+pdfPath,
		fileURL,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("PDF 渲染失败: %v (%s)", err, string(out))
	}
	return os.ReadFile(pdfPath)
}

var reImgSrcAttr = regexp.MustCompile(`src="(/api/v4/figures/file\?[^"]+)"`)

func prepareHTMLForHeadlessPrint(docHTML, workspaceRoot string) string {
	// 1) 把本地 API 图片链接内嵌为 data URI，防止 file:/// 打印丢图
	out := reImgSrcAttr.ReplaceAllStringFunc(docHTML, func(m string) string {
		sub := reImgSrcAttr.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		rawURL := html.UnescapeString(sub[1])
		if dataURI := figureDataURI(rawURL, workspaceRoot); dataURI != "" {
			return `src="` + dataURI + `"`
		}
		return m
	})
	// 2) 确定 KaTeX 资源基址（优先本地 node_modules，离线秒开；缺失则回退 CDN）
	katexBase := "https://cdn.jsdelivr.net/npm/katex@0.16.11/dist"
	katexDir := filepath.Join(workspaceRoot, "desktop_ui", "node_modules", "katex", "dist")
	if st, err := os.Stat(filepath.Join(katexDir, "katex.min.js")); err == nil && !st.IsDir() {
		katexBase = "file:///" + filepath.ToSlash(katexDir)
		out = strings.ReplaceAll(out, "https://cdn.jsdelivr.net/npm/katex@0.16.11/dist", katexBase)
	}
	// 3) 无论内置还是 AI 动态生成的模板，统一补全 KaTeX 样式/脚本与防双栏溢出 CSS
	printMathCSS := `<style>
.katex-display { max-width: 100% !important; overflow: hidden !important; margin: 5pt 0 !important; text-align: center; }
.katex-display > .katex { max-width: 100% !important; }
figure.paper-fig img, figure.ieee-figure img { max-width: 100% !important; height: auto !important; }
</style>`
	if !strings.Contains(out, "katex.min.css") {
		printMathCSS = fmt.Sprintf(`<link rel="stylesheet" href="%s/katex.min.css">`, katexBase) + "\n" + printMathCSS
	}
	if strings.Contains(out, "</head>") {
		out = strings.Replace(out, "</head>", printMathCSS+"\n</head>", 1)
	} else {
		out = printMathCSS + "\n" + out
	}
	var mathScripts strings.Builder
	if !strings.Contains(out, "katex.min.js") {
		fmt.Fprintf(&mathScripts, `<script src="%s/katex.min.js"></script>`+"\n", katexBase)
	}
	if !strings.Contains(out, "auto-render.min.js") {
		fmt.Fprintf(&mathScripts, `<script src="%s/contrib/auto-render.min.js"></script>`+"\n", katexBase)
	}
	// 4) 渲染全部公式并自动缩放超宽双栏公式，杜绝跨栏重叠
	mathScripts.WriteString(`<script>
(function(){
  function runMath(){
    if(typeof renderMathInElement==="function"){
      renderMathInElement(document.body,{
        delimiters:[
          {left:"$$",right:"$$",display:true},
          {left:"\\[",right:"\\]",display:true},
          {left:"$",right:"$",display:false},
          {left:"\\(",right:"\\)",display:false}
        ],
        throwOnError:false
      });
    }
    document.querySelectorAll(".katex-display").forEach(function(box){
      var inner = box.querySelector(".katex");
      if(!inner) return;
      var bw = box.clientWidth;
      var iw = inner.scrollWidth;
      if(bw > 40 && iw > bw){
        var ratio = Math.max(0.56, (bw / iw) * 0.94);
        inner.style.fontSize = ratio.toFixed(3) + "em";
      }
    });
  }
  if(document.readyState==="complete"){ runMath(); } else { window.addEventListener("load", runMath); }
})();
</script>`)
	if strings.Contains(out, "</body>") {
		out = strings.Replace(out, "</body>", mathScripts.String()+"\n</body>", 1)
	} else {
		out += "\n" + mathScripts.String()
	}
	return out
}

// ExportTemplatePDF 使用选定期刊模板 + 完整作者/机构/基金/声明元数据 + 本地 KaTeX 与内嵌图渲染真实 PDF。
func ExportTemplatePDF(tmpl VenueTemplate, title string, meta PaperMetadata, sections []ExportSection, cards []research.PaperCard, workspaceRoot string) ([]byte, error) {
	htmlDoc, _ := RenderWithVenueTemplate(tmpl, title, meta, sections, cards)
	htmlDoc = prepareHTMLForHeadlessPrint(htmlDoc, workspaceRoot)
	return renderHTMLToPDFBytes(htmlDoc)
}

// ExportIEEEPDF 通过本地无头 Edge/Chrome 将 IEEE 双栏 HTML + KaTeX 公式渲染为真实 PDF 字节流。
func ExportIEEEPDF(title string, sections []ExportSection, cards []research.PaperCard, workspaceRoot string) ([]byte, error) {
	docHTML := ExportIEEEHTML(title, sections, cards, workspaceRoot)
	return renderHTMLToPDFBytes(docHTML)
}
