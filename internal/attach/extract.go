package attach

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	reHTMLScript = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reHTMLStyle  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reHTMLTag    = regexp.MustCompile(`(?s)<[^>]+>`)
	reSpaces     = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reBlankLines = regexp.MustCompile(`\n{3,}`)
	rePageCount  = regexp.MustCompile(`/Type\s*/Page[^s]`)
	reStream     = regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`)
)

// NormalizeExt 返回小写扩展名（含点），未知类型返回空串。
func NormalizeExt(name string) string {
	e := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch e {
	case ".pdf", ".docx", ".doc", ".pptx", ".ppt", ".xlsx", ".xls", ".md", ".markdown",
		".txt", ".csv", ".tsv", ".tex", ".json", ".bib", ".html", ".htm", ".xml", ".rtf",
		".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg", ".caj", ".zip":
		return e
	}
	return e
}

// KindOf 把扩展名映射成前端展示的类别。
func KindOf(ext string) string {
	switch ext {
	case ".pdf":
		return "pdf"
	case ".docx", ".doc":
		return "docx"
	case ".pptx", ".ppt":
		return "pptx"
	case ".xlsx", ".xls":
		return "xlsx"
	case ".md", ".markdown":
		return "md"
	case ".txt":
		return "txt"
	case ".csv", ".tsv":
		return "csv"
	case ".tex":
		return "tex"
	case ".json":
		return "json"
	case ".bib":
		return "bib"
	case ".html", ".htm", ".xml":
		return "html"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg":
		return "image"
	case ".py", ".ipynb", ".yaml", ".yml", ".toml", ".sh", ".bash", ".ps1",
		".go", ".ts", ".tsx", ".js", ".jsx", ".cpp", ".cc", ".c", ".h", ".hpp",
		".cu", ".r", ".m", ".java", ".rs", ".sql", ".ini", ".cfg", ".conf", ".log":
		return "code"
	}
	return "other"
}

// Extract 从原始字节中抽取纯文本。返回文本、页数与抽取质量（native/partial/none）。
func Extract(name string, data []byte) (text string, pages int, quality string, err error) {
	ext := NormalizeExt(name)
	switch ext {
	case ".md", ".markdown", ".txt", ".csv", ".tsv", ".tex", ".json", ".bib", ".xml",
		".py", ".ipynb", ".yaml", ".yml", ".toml", ".sh", ".bash", ".ps1",
		".go", ".ts", ".tsx", ".js", ".jsx", ".cpp", ".cc", ".c", ".h", ".hpp",
		".cu", ".r", ".m", ".java", ".rs", ".sql", ".ini", ".cfg", ".conf", ".log":
		return normalizeText(decodeText(data)), 0, "native", nil
	case ".html", ".htm":
		return normalizeText(stripHTML(decodeText(data))), 0, "native", nil
	case ".docx":
		t, e := extractDOCX(data)
		if e != nil {
			return "", 0, "none", e
		}
		return normalizeText(t), 0, "native", nil
	case ".pptx":
		t, e := extractPPTX(data)
		if e != nil {
			return "", 0, "none", e
		}
		return normalizeText(t), 0, "native", nil
	case ".xlsx":
		t, e := extractXLSX(data)
		if e != nil {
			return "", 0, "none", e
		}
		return normalizeText(t), 0, "native", nil
	case ".pdf":
		t, p := extractPDF(data)
		if strings.TrimSpace(t) == "" {
			return "", p, "none", fmt.Errorf("PDF 未抽取到可用文本（可能是扫描件或 CID 字体），请另存为 .docx/.md 后再上传")
		}
		q := "native"
		if garbledRatio(t) > 0.18 {
			q = "partial"
		}
		return normalizeText(t), p, q, nil
	case ".doc", ".ppt", ".xls":
		return "", 0, "none", fmt.Errorf("旧版 Office 二进制格式暂不支持，请另存为 .docx/.pptx/.xlsx")
	case ".caj":
		return "", 0, "none", fmt.Errorf("CAJ 格式暂不支持，请导出为 PDF 或 Word 后上传")
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg":
		// 图片作为一等插图资源入库（status=ready），便于在画布与正文直接嵌入引用，不再报错失败。
		kb := len(data) / 1024
		if kb < 1 {
			kb = 1
		}
		meta := fmt.Sprintf("[图片资源] %s（%d KB，已入库；可在正文中按文件名引用或搭配图注说明使用）",
			filepath.Base(name), kb)
		return meta, 0, "native", nil
	case ".zip":
		return "", 0, "none", fmt.Errorf("压缩包请解压后逐个上传，便于单独定位")
	}
	return "", 0, "none", fmt.Errorf("不支持的文件类型 %s", ext)
}

func decodeText(data []byte) string {
	b := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(b) {
		return string(b)
	}
	// 非 UTF-8：按 Latin-1 逐字节映射，保证不丢字节且不会产生乱码崩溃
	var sb strings.Builder
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reSpaces.ReplaceAllString(s, " ")
	s = reBlankLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func stripHTML(s string) string {
	s = reHTMLScript.ReplaceAllString(s, " ")
	s = reHTMLStyle.ReplaceAllString(s, " ")
	s = regexp.MustCompile(`(?i)</(p|div|br|li|h[1-6]|tr)>`).ReplaceAllString(s, "\n")
	s = reHTMLTag.ReplaceAllString(s, " ")
	return html.UnescapeString(s)
}

// ---------- docx / pptx / xlsx ----------

func readZipFile(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, name) {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 64*1024*1024))
		}
	}
	return nil, fmt.Errorf("%s not found", name)
}

func extractDOCX(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	raw, err := readZipFile(zr, "word/document.xml")
	if err != nil {
		return "", err
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var sb strings.Builder
	inText := false
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return sb.String(), nil
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				sb.WriteString("\t")
			case "br":
				sb.WriteString("\n")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				sb.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				sb.Write(t)
			}
		}
	}
	return sb.String(), nil
}

func extractPPTX(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "ppt/slides/slide") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, e := f.Open()
		if e != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(rc, 8*1024*1024))
		rc.Close()
		sb.WriteString("## " + filepath.Base(f.Name) + "\n")
		sb.WriteString(xmlText(raw) + "\n\n")
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("pptx 中没有可读文本")
	}
	return sb.String(), nil
}

func xmlText(raw []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var sb strings.Builder
	for {
		tok, e := dec.Token()
		if e != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			sb.Write(cd)
		}
	}
	return sb.String()
}

func extractXLSX(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	if raw, e := readZipFile(zr, "xl/sharedStrings.xml"); e == nil {
		dec := xml.NewDecoder(bytes.NewReader(raw))
		for {
			tok, e2 := dec.Token()
			if e2 != nil {
				break
			}
			if cd, ok := tok.(xml.CharData); ok {
				s := strings.TrimSpace(string(cd))
				if s != "" {
					sb.WriteString(s + "\t")
				}
			}
			if ee, ok := tok.(xml.EndElement); ok && ee.Name.Local == "si" {
				sb.WriteString("\n")
			}
		}
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("xlsx 中没有可读文本（可能只有数值单元格）")
	}
	return sb.String(), nil
}

// ---------- pdf ----------

func extractPDF(data []byte) (string, int) {
	pages := len(rePageCount.FindAll(data, -1))
	if pages == 0 {
		pages = bytes.Count(data, []byte("/Page"))
	}
	var parts []string
	for _, m := range reStream.FindAllSubmatch(data, -1) {
		chunk := m[1]
		var content []byte
		if zr, err := zlib.NewReader(bytes.NewReader(chunk)); err == nil {
			content, _ = io.ReadAll(io.LimitReader(zr, 16*1024*1024))
			zr.Close()
		} else {
			content = chunk
		}
		if t := pdfTextFromContent(content); strings.TrimSpace(t) != "" {
			parts = append(parts, t)
		}
	}
	// 未压缩的 PDF 正文直接搜 Tj/TJ
	if len(parts) == 0 {
		if t := pdfTextFromContent(data); strings.TrimSpace(t) != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n"), pages
}

// pdfTextFromContent 粗粒度解析 BT/ET 文本块：支持 (...) Tj、[(..)(..)] TJ 与 <hex>。
func pdfTextFromContent(content []byte) string {
	var sb strings.Builder
	i := 0
	n := len(content)
	lastWasText := false
	for i < n {
		c := content[i]
		switch c {
		case '(':
			s, next := readPDFString(content, i+1)
			i = next
			// 向后看 80 字节内是否出现 Tj/TJ/'/"，否则忽略（可能是普通字符串）
			look := content[i:minInt(n, i+80)]
			if bytes.Contains(look, []byte("Tj")) || bytes.Contains(look, []byte("TJ")) ||
				bytes.Contains(look, []byte("'")) || bytes.Contains(look, []byte("\"")) {
				if lastWasText {
					sb.WriteString(" ")
				}
				sb.WriteString(s)
				lastWasText = true
			}
		case '<':
			if i+1 < n && content[i+1] != '<' {
				end := bytes.IndexByte(content[i+1:], '>')
				if end > 0 && end < 4096 {
					hexStr := strings.Map(func(r rune) rune {
						if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
							return r
						}
						return -1
					}, string(content[i+1:i+1+end]))
					if len(hexStr)%2 == 0 {
						if b, err := hex.DecodeString(hexStr); err == nil {
							txt := decodePDFUTF16(b)
							if strings.TrimSpace(txt) != "" {
								if lastWasText {
									sb.WriteString(" ")
								}
								sb.WriteString(txt)
								lastWasText = true
							}
						}
					}
					i = i + 1 + end + 1
					continue
				}
			}
			i++
		case 'T':
			if i+1 < n && (content[i+1] == 'j' || content[i+1] == 'J') {
				lastWasText = true
				i += 2
				continue
			}
			i++
		case '\n', '\r':
			if lastWasText {
				sb.WriteString("\n")
				lastWasText = false
			}
			i++
		default:
			i++
		}
	}
	return sb.String()
}

func readPDFString(content []byte, i int) (string, int) {
	var sb strings.Builder
	depth := 1
	for i < len(content) {
		c := content[i]
		if c == '\\' {
			if i+1 < len(content) {
				switch content[i+1] {
				case 'n':
					sb.WriteString("\n")
				case 'r':
					sb.WriteString("\n")
				case 't':
					sb.WriteString("\t")
				case '(', ')', '\\':
					sb.WriteByte(content[i+1])
				default:
					// 八进制 \ddd
					if content[i+1] >= '0' && content[i+1] <= '7' && i+3 < len(content) {
						if v, err := strconv.ParseInt(string(content[i+1:i+4]), 8, 32); err == nil {
							sb.WriteRune(rune(v))
							i += 3
							break
						}
					}
					sb.WriteByte(content[i+1])
				}
				i += 2
				continue
			}
			i++
			continue
		}
		if c == '(' {
			depth++
			sb.WriteByte(c)
			i++
			continue
		}
		if c == ')' {
			depth--
			i++
			if depth == 0 {
				break
			}
			sb.WriteByte(c)
			continue
		}
		sb.WriteByte(c)
		i++
	}
	return sb.String(), i
}

func decodePDFUTF16(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		var sb strings.Builder
		for i := 2; i+1 < len(b); i += 2 {
			r := rune(b[i])<<8 | rune(b[i+1])
			if r == 0 {
				continue
			}
			sb.WriteRune(r)
		}
		return sb.String()
	}
	// 单字节：过滤控制字符
	var sb strings.Builder
	for _, c := range b {
		if c >= 0x20 && c != 0x7f {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

func garbledRatio(s string) float64 {
	r := []rune(s)
	if len(r) == 0 {
		return 1
	}
	bad := 0
	for _, c := range r {
		if c == '\ufffd' || (c < 0x20 && c != '\n' && c != '\t') || (c >= 0xE000 && c <= 0xF8FF) {
			bad++
		}
	}
	return float64(bad) / float64(len(r))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
