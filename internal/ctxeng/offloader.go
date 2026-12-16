package ctxeng

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"thesisloom/internal/paths"
)

var (
	symTokenRe   = regexp.MustCompile(`\b[A-Z][A-Za-z0-9\-]{2,15}\b`)
	safeFileRe   = regexp.MustCompile(`[^A-Za-z0-9_\-]`)
	stopSymbols  = map[string]bool{"The": true, "This": true, "That": true, "With": true, "From": true, "Into": true, "Also": true, "Table": true, "Figure": true, "Section": true}
)

type SectionHandle struct {
	SectionID    string   `json:"section_id"`
	Title        string   `json:"title"`
	Summary200   string   `json:"summary_200"`
	KeySymbols   []string `json:"key_symbols"`
	LineCount    int      `json:"line_count"`
	CharCount    int      `json:"char_count"`
	ArtifactPath string   `json:"artifact_path"`
}

func extractKeySymbols(text string, limit int) []string {
	symbols := []string{}
	seen := map[string]bool{}
	for _, tok := range symTokenRe.FindAllString(text, -1) {
		if stopSymbols[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		symbols = append(symbols, tok)
		if len(symbols) >= limit {
			break
		}
	}
	return symbols
}

func summarize200(text string) string {
	var cleaned []string
	for _, ln := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if t != "" && !strings.HasPrefix(t, "#") {
			cleaned = append(cleaned, t)
		}
	}
	joined := strings.Join(strings.Fields(strings.Join(cleaned, " ")), " ")
	runes := []rune(joined)
	if len(runes) <= 200 {
		return joined
	}
	return strings.TrimRight(string(runes[:197]), " ") + "..."
}

type ArtifactOffloader struct {
	ProjectRoot string
	handles     map[string]SectionHandle
}

func NewArtifactOffloader(projectRoot string) *ArtifactOffloader {
	return &ArtifactOffloader{
		ProjectRoot: strings.TrimSpace(projectRoot),
		handles:     make(map[string]SectionHandle),
	}
}

func (o *ArtifactOffloader) artifactsDir() string {
	root := o.ProjectRoot
	if root == "" {
		root = paths.GetActiveProjectRoot()
	}
	d := filepath.Join(root, "completed_history", "artifacts")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func (o *ArtifactOffloader) OffloadSection(sectionID, title, content string) SectionHandle {
	sid := strings.TrimSpace(sectionID)
	safeSID := safeFileRe.ReplaceAllString(sid, "_")
	if safeSID == "" {
		safeSID = "unknown"
	}
	artFile := filepath.Join(o.artifactsDir(), fmt.Sprintf("section_%s.md", safeSID))
	_ = os.WriteFile(artFile, []byte(content), 0o644)
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if content == "" {
		lines = nil
	}
	h := SectionHandle{
		SectionID:    sid,
		Title:        strings.TrimSpace(title),
		Summary200:   summarize200(content),
		KeySymbols:   extractKeySymbols(content, 10),
		LineCount:    len(lines),
		CharCount:    len([]rune(content)),
		ArtifactPath: fmt.Sprintf("completed_history/artifacts/section_%s.md", safeSID),
	}
	o.handles[sid] = h
	return h
}

func (o *ArtifactOffloader) ReadSection(sectionID string) (string, bool) {
	sid := strings.TrimSpace(sectionID)
	safeSID := safeFileRe.ReplaceAllString(sid, "_")
	if safeSID == "" {
		safeSID = "unknown"
	}
	txt, err := paths.ReadFileText(filepath.Join(o.artifactsDir(), fmt.Sprintf("section_%s.md", safeSID)))
	if err != nil {
		return "", false
	}
	return txt, true
}

func (o *ArtifactOffloader) GetHandle(sectionID string) (SectionHandle, bool) {
	h, ok := o.handles[strings.TrimSpace(sectionID)]
	return h, ok
}

func (o *ArtifactOffloader) ExportHandles() []map[string]any {
	keys := make([]string, 0, len(o.handles))
	for k := range o.handles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		b, _ := json.Marshal(o.handles[k])
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		out = append(out, m)
	}
	return out
}

func (o *ArtifactOffloader) LoadHandles(rows []map[string]any) {
	for _, row := range rows {
		if row == nil {
			continue
		}
		sid := strings.TrimSpace(asString(row["section_id"], ""))
		if sid == "" {
			continue
		}
		b, err := json.Marshal(row)
		if err != nil {
			continue
		}
		var h SectionHandle
		if err := json.Unmarshal(b, &h); err == nil {
			if h.KeySymbols == nil {
				h.KeySymbols = []string{}
			}
			o.handles[sid] = h
		}
	}
}

func (o *ArtifactOffloader) RenderHandlesContext(sectionIDs []string) string {
	var selected []SectionHandle
	if sectionIDs != nil {
		for _, sid := range sectionIDs {
			if h, ok := o.handles[sid]; ok {
				selected = append(selected, h)
			}
		}
	} else {
		keys := make([]string, 0, len(o.handles))
		for k := range o.handles {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			selected = append(selected, o.handles[k])
		}
	}
	if len(selected) == 0 {
		return "No offloaded prior section handles."
	}
	payload := make([]map[string]any, 0, len(selected))
	for _, h := range selected {
		endLine := h.LineCount
		if endLine < 1 {
			endLine = 1
		}
		if endLine > 60 {
			endLine = 60
		}
		payload = append(payload, map[string]any{
			"section_id":  h.SectionID,
			"title":       h.Title,
			"summary_200": h.Summary200,
			"key_symbols": h.KeySymbols,
			"line_count":  h.LineCount,
			"read_hint":   fmt.Sprintf("Call read_draft_section(section_id='%s', line_range=[1, %d]) if exact details needed.", h.SectionID, endLine),
		})
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b)
}
