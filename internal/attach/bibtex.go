package attach

import (
	"regexp"
	"strconv"
	"strings"
)

// BibEntry 表示从用户上传的 .bib 文件解析出的单条参考文献，严格保留原始 CiteKey。
type BibEntry struct {
	CiteKey  string
	Title    string
	Authors  string
	Year     int
	Venue    string
	URL      string
	DOI      string
	Abstract string
	RawBib   string
}

var (
	reBibHeader = regexp.MustCompile(`(?i)@([a-z]+)\s*\{\s*([^,\s]+)\s*,`)
	reBibField  = regexp.MustCompile(`(?is)\b([a-zA-Z_]+)\s*=\s*(?:\{((?:[^{}]|\{[^{}]*\})*)\}|"([^"]*)"|(\d{4}))`)
	reYear4     = regexp.MustCompile(`\b(19|20)\d{2}\b`)
)

// ParseBibTeX 解析 .bib 文本，返回保留原始 CiteKey 的条目列表。
func ParseBibTeX(bibText string) []BibEntry {
	src := strings.ReplaceAll(bibText, "\r\n", "\n")
	locs := reBibHeader.FindAllStringSubmatchIndex(src, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]BibEntry, 0, len(locs))
	seen := map[string]bool{}
	for i, loc := range locs {
		entryType := strings.ToLower(src[loc[2]:loc[3]])
		if entryType == "comment" || entryType == "preamble" || entryType == "string" {
			continue
		}
		citeKey := strings.TrimSpace(src[loc[4]:loc[5]])
		if citeKey == "" || seen[strings.ToLower(citeKey)] {
			continue
		}
		start := loc[0]
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		block := strings.TrimSpace(src[start:end])
		body := src[loc[1]:end]
		fields := map[string]string{}
		for _, m := range reBibField.FindAllStringSubmatch(body, -1) {
			k := strings.ToLower(strings.TrimSpace(m[1]))
			v := m[2]
			if v == "" {
				v = m[3]
			}
			if v == "" {
				v = m[4]
			}
			fields[k] = cleanBibValue(v)
		}
		title := fields["title"]
		if title == "" {
			continue
		}
		yr := 0
		if ym := reYear4.FindString(fields["year"]); ym != "" {
			yr, _ = strconv.Atoi(ym)
		}
		venue := fields["journal"]
		if venue == "" {
			venue = fields["booktitle"]
		}
		if venue == "" {
			venue = fields["publisher"]
		}
		urlStr := fields["url"]
		if urlStr == "" && fields["doi"] != "" {
			urlStr = "https://doi.org/" + fields["doi"]
		}
		seen[strings.ToLower(citeKey)] = true
		out = append(out, BibEntry{
			CiteKey:  citeKey,
			Title:    title,
			Authors:  fields["author"],
			Year:     yr,
			Venue:    venue,
			URL:      urlStr,
			DOI:      fields["doi"],
			Abstract: fields["abstract"],
			RawBib:   block,
		})
	}
	return out
}

func cleanBibValue(v string) string {
	v = strings.ReplaceAll(v, "\n", " ")
	v = strings.ReplaceAll(v, "{", "")
	v = strings.ReplaceAll(v, "}", "")
	return strings.TrimSpace(reSpaces.ReplaceAllString(v, " "))
}
