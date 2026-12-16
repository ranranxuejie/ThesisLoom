package rag

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type ChunkMetadata struct {
	DocID         string `json:"doc_id"`
	Title         string `json:"title"`
	SourceType    string `json:"source_type"`
	PageOrSection string `json:"page_or_section"`
	Year          *int   `json:"year"`
	URL           string `json:"url"`
	Authors       string `json:"authors"`
}

type ParentChunk struct {
	ParentID string        `json:"parent_id"`
	Text     string        `json:"text"`
	Metadata ChunkMetadata `json:"metadata"`
}

type ChildChunk struct {
	ChunkID  string        `json:"chunk_id"`
	ParentID string        `json:"parent_id"`
	Text     string        `json:"text"`
	Metadata ChunkMetadata `json:"metadata"`
}

var (
	headingLineRe    = regexp.MustCompile(`^(#{1,4})\s+(.+?)\s*$`)
	sentSplitRe      = regexp.MustCompile(`(?m)([^。！？.!?\n]+[。！？.!?\n]?)`)
	rwNumPrefixRe    = regexp.MustCompile(`^\d+\.\s*`)
	rwMetaLineRe     = regexp.MustCompile(`(?i)^-\s*(Authors|Year|Source|Venue|URL|Abstract|DocID)\s*:\s*(.*)$`)
	yearFourDigitsRe = regexp.MustCompile(`^\d{4}$`)
)

func splitByTokenBudget(text string, maxTokens, overlapTokens int) []string {
	cleaned := strings.TrimSpace(text)
	if cleaned == "" {
		return nil
	}
	if EstimateTokens(cleaned) <= maxTokens {
		return []string{cleaned}
	}
	rawSents := sentSplitRe.FindAllString(cleaned, -1)
	var sentences []string
	for _, s := range rawSents {
		if t := strings.TrimSpace(s); t != "" {
			sentences = append(sentences, t)
		}
	}
	if len(sentences) <= 1 {
		step := maxTokens * 3
		if step < 80 {
			step = 80
		}
		ov := overlapTokens * 3
		if ov < 20 {
			ov = 20
		}
		if ov > step/4 {
			ov = step / 4
		}
		runes := []rune(cleaned)
		var out []string
		for pos := 0; pos < len(runes); {
			end := pos + step
			if end > len(runes) {
				end = len(runes)
			}
			if seg := strings.TrimSpace(string(runes[pos:end])); seg != "" {
				out = append(out, seg)
			}
			if end >= len(runes) {
				break
			}
			adv := step - ov
			if adv < 1 {
				adv = 1
			}
			pos += adv
		}
		return out
	}
	var chunks, buf []string
	bufTokens := 0
	for _, sent := range sentences {
		st := EstimateTokens(sent)
		if len(buf) > 0 && bufTokens+st > maxTokens {
			chunks = append(chunks, strings.TrimSpace(strings.Join(buf, " ")))
			var kept []string
			keptTok := 0
			for i := len(buf) - 1; i >= 0; i-- {
				pt := EstimateTokens(buf[i])
				if keptTok+pt > overlapTokens && len(kept) > 0 {
					break
				}
				kept = append([]string{buf[i]}, kept...)
				keptTok += pt
			}
			buf = kept
			bufTokens = keptTok
		}
		buf = append(buf, sent)
		bufTokens += st
	}
	if len(buf) > 0 {
		chunks = append(chunks, strings.TrimSpace(strings.Join(buf, " ")))
	}
	return chunks
}

func ChunkDocumentParentChild(
	text, docID, title, sourceType string,
	year *int,
	url, authors string,
	parentMaxTokens, childMaxTokens, childOverlapTokens int,
) ([]ParentChunk, []ChildChunk) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return nil, nil
	}
	if parentMaxTokens <= 0 {
		parentMaxTokens = 1000
	}
	if childMaxTokens <= 0 {
		childMaxTokens = 250
	}
	if childOverlapTokens <= 0 {
		childOverlapTokens = 35
	}
	if sourceType == "" {
		sourceType = "note"
	}
	if title == "" {
		title = docID
	}
	type secBlock struct {
		heading string
		body    string
	}
	var sections []secBlock
	curHeading := "root"
	var bufLines []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if m := headingLineRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			if len(bufLines) > 0 {
				if body := strings.TrimSpace(strings.Join(bufLines, "\n")); body != "" {
					sections = append(sections, secBlock{curHeading, body})
				}
				bufLines = nil
			}
			h := strings.TrimSpace(m[2])
			if len(h) > 120 {
				h = h[:120]
			}
			curHeading = h
			bufLines = append(bufLines, line)
		} else {
			bufLines = append(bufLines, line)
		}
	}
	if len(bufLines) > 0 {
		if body := strings.TrimSpace(strings.Join(bufLines, "\n")); body != "" {
			sections = append(sections, secBlock{curHeading, body})
		}
	}
	var parents []ParentChunk
	var children []ChildChunk
	pSeq := 0
	for _, sec := range sections {
		for _, pText := range splitByTokenBudget(sec.body, parentMaxTokens, 60) {
			pSeq++
			pid := fmt.Sprintf("%s__p%d", docID, pSeq)
			meta := ChunkMetadata{
				DocID:         docID,
				Title:         title,
				SourceType:    sourceType,
				PageOrSection: sec.heading,
				Year:          year,
				URL:           url,
				Authors:       authors,
			}
			parents = append(parents, ParentChunk{ParentID: pid, Text: pText, Metadata: meta})
			for cIdx, cText := range splitByTokenBudget(pText, childMaxTokens, childOverlapTokens) {
				children = append(children, ChildChunk{
					ChunkID:  fmt.Sprintf("%s__c%d", pid, cIdx+1),
					ParentID: pid,
					Text:     cText,
					Metadata: meta,
				})
			}
		}
	}
	return parents, children
}

func ParseRelatedWorksMarkdown(mdText string) []map[string]any {
	var papers []map[string]any
	lines := strings.Split(strings.ReplaceAll(mdText, "\r\n", "\n"), "\n")
	var blocks [][]string
	var cur []string
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimLeft(ln, " "), "## ") {
			if cur != nil {
				blocks = append(blocks, cur)
			}
			cur = []string{strings.TrimSpace(strings.TrimPrefix(strings.TrimLeft(ln, " "), "## "))}
		} else if cur != nil {
			cur = append(cur, ln)
		}
	}
	if cur != nil {
		blocks = append(blocks, cur)
	}
	for idx, blk := range blocks {
		if len(blk) == 0 {
			continue
		}
		header := strings.TrimSpace(rwNumPrefixRe.ReplaceAllString(strings.TrimSpace(blk[0]), ""))
		meta := map[string]string{
			"title": header, "authors": "", "year": "", "source": "", "venue": "", "url": "", "abstract": "", "docid": "",
		}
		var extra []string
		for _, ln := range blk[1:] {
			trimmed := strings.TrimSpace(ln)
			if m := rwMetaLineRe.FindStringSubmatch(trimmed); m != nil {
				meta[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
			} else if trimmed != "" {
				extra = append(extra, trimmed)
			}
		}
		if meta["abstract"] == "" && len(extra) > 0 {
			meta["abstract"] = strings.Join(extra, " ")
		}
		var yearVal any = nil
		if yearFourDigitsRe.MatchString(meta["year"]) {
			if y, err := strconv.Atoi(meta["year"]); err == nil {
				yearVal = y
			}
		}
		rawID := meta["docid"]
		if rawID == "" {
			rawID = meta["url"]
		}
		if rawID == "" {
			rawID = meta["title"]
		}
		docID := meta["docid"]
		if docID == "" {
			docID = MakeDocID(fmt.Sprintf("paper%d", idx+1), rawID)
		}
		papers = append(papers, map[string]any{
			"title": meta["title"], "authors": meta["authors"], "year": yearVal,
			"source": meta["source"], "venue": meta["venue"], "url": meta["url"],
			"abstract": meta["abstract"], "doc_id": docID,
		})
	}
	return papers
}

var pdfParenTextRe = regexp.MustCompile(`\(([^()\\]{2,})\)`)

// ExtractPDFText performs pure-Go best-effort text extraction from uncompressed or FlateDecode PDF streams.
func ExtractPDFText(pdfPath string) string {
	raw, err := os.ReadFile(pdfPath)
	if err != nil {
		return ""
	}
	var chunks []string
	collectParens := func(b []byte) {
		for _, m := range pdfParenTextRe.FindAllSubmatch(b, -1) {
			txt := strings.TrimSpace(string(m[1]))
			if len(txt) >= 3 {
				chunks = append(chunks, txt)
			}
		}
	}
	pos := 0
	for {
		idx := bytes.Index(raw[pos:], []byte("stream"))
		if idx < 0 {
			break
		}
		sStart := pos + idx + len("stream")
		if sStart < len(raw) && raw[sStart] == '\r' {
			sStart++
		}
		if sStart < len(raw) && raw[sStart] == '\n' {
			sStart++
		}
		eIdx := bytes.Index(raw[sStart:], []byte("endstream"))
		if eIdx < 0 {
			break
		}
		streamBytes := raw[sStart : sStart+eIdx]
		if zr, err := zlib.NewReader(bytes.NewReader(bytes.TrimSpace(streamBytes))); err == nil {
			dec, _ := io.ReadAll(io.LimitReader(zr, 2*1024*1024))
			_ = zr.Close()
			collectParens(dec)
		} else {
			collectParens(streamBytes)
		}
		pos = sStart + eIdx + len("endstream")
	}
	return strings.TrimSpace(strings.Join(chunks, " "))
}
