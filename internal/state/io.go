package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"thesisloom/internal/paths"
)

func ResolveInputsPath() string {
	for _, p := range []string{paths.ProjectPath("inputs", "inputs.json"), paths.ProjectPath("inputs.json")} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return paths.ProjectPath("inputs", "inputs.json")
}

func ReadTextIfExists(p string) string {
	txt, err := paths.ReadFileText(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(txt)
}

func SafeToken(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch r {
		case '\\', '/', '*', '?', ':', '"', '<', '>', '|':
		case ' ':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func BuildOutputPaths(model, topic, promptLang string) (string, string) {
	_, _ = model, topic
	_ = promptLang
	safeProj := SafeToken(paths.GetActiveProjectName())
	out := paths.ProjectPath("completed_history", safeProj+"_paper.md")
	ckpt := paths.ProjectPath("completed_history", safeProj+"_checkpoint.json")
	return out, ckpt
}

func LoadTopicFromInputsJSON() string {
	raw, err := paths.ReadFileText(ResolveInputsPath())
	if err != nil {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(getString(payload["topic"], ""))
}

func FindLatestCheckpointForResume(model, promptLang string) string {
	_, _ = model, promptLang
	safeProj := SafeToken(paths.GetActiveProjectName())
	matches, _ := filepath.Glob(paths.ProjectPath("completed_history", safeProj+"_checkpoint.json"))
	if len(matches) == 0 {
		matches, _ = filepath.Glob(paths.ProjectPath("completed_history", "*_checkpoint.json"))
	}
	if len(matches) == 0 {
		return ""
	}
	sort.Slice(matches, func(i, j int) bool {
		si, _ := os.Stat(matches[i])
		sj, _ := os.Stat(matches[j])
		if si == nil || sj == nil {
			return matches[i] > matches[j]
		}
		return si.ModTime().After(sj.ModTime())
	})
	return matches[0]
}

func OutputPathFromCheckpoint(ckptPath string) string {
	const suffix = "_checkpoint.json"
	if strings.HasSuffix(ckptPath, suffix) {
		return ckptPath[:len(ckptPath)-len(suffix)] + ".md"
	}
	return ""
}

func MigratePathsAfterTopicUpdate(model, topic, promptLang, outputPath, ckptPath string) (string, string) {
	newOut, newCkpt := BuildOutputPaths(model, topic, promptLang)
	if filepath.Clean(newCkpt) == filepath.Clean(ckptPath) {
		return outputPath, ckptPath
	}
	_ = os.MkdirAll(filepath.Dir(newCkpt), 0o755)
	if _, err := os.Stat(ckptPath); err == nil {
		_ = os.Rename(ckptPath, newCkpt)
	}
	if outputPath != "" && filepath.Clean(outputPath) != filepath.Clean(newOut) {
		if _, err := os.Stat(outputPath); err == nil {
			_ = os.Rename(outputPath, newOut)
		}
	}
	return newOut, newCkpt
}

var (
	sseDoneRe       = regexp.MustCompile(`(?im)^\s*data:\s*\[done\]\s*$`)
	sseChunkLineRe  = regexp.MustCompile(`(?im)^\s*data:\s*\{.*"object"\s*:\s*"chat\.completion\.chunk".*\}\s*$`)
	multiNewlineRe  = regexp.MustCompile(`\n{3,}`)
	subIDPairRe     = regexp.MustCompile(`^(\d+)\.(\d+)$`)
	subIDSingleRe   = regexp.MustCompile(`^(\d+)$`)
	safeSnapTagRe   = regexp.MustCompile(`[^A-Za-z0-9_\-]+`)
)

func buildLayoutRankMap(s *PaperWriterState) map[string]int {
	rankMap := make(map[string]int)
	if len(s.Outline) == 0 {
		return rankMap
	}
	type indexedMajor struct {
		key int
		idx int
		m   map[string]any
	}
	majors := make([]indexedMajor, 0, len(s.Outline))
	for i, m := range s.Outline {
		mid := strings.TrimSpace(getString(m["major_chapter_id"], ""))
		mk := 1_000_000_000
		if n, err := strconv.Atoi(mid); err == nil {
			mk = n
		}
		majors = append(majors, indexedMajor{mk, i, m})
	}
	sort.Slice(majors, func(i, j int) bool {
		if majors[i].key != majors[j].key {
			return majors[i].key < majors[j].key
		}
		return majors[i].idx < majors[j].idx
	})
	cursor := 0
	for _, im := range majors {
		for _, sub := range toMapSlice(im.m["sub_sections"]) {
			sid := strings.TrimSpace(getString(sub["sub_chapter_id"], ""))
			if sid != "" {
				if _, exists := rankMap[sid]; !exists {
					rankMap[sid] = cursor
					cursor++
				}
			}
		}
	}
	return rankMap
}

func parseSubIDTuple(sid string) (int, int) {
	t := strings.TrimSpace(sid)
	if m := subIDPairRe.FindStringSubmatch(t); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		return a, b
	}
	if m := subIDSingleRe.FindStringSubmatch(t); m != nil {
		a, _ := strconv.Atoi(m[1])
		return a, 0
	}
	return 1_000_000_000, 1_000_000_000
}

func SaveMarkdownSnapshot(s *PaperWriterState, outputPath string) error {
	rankMap := buildLayoutRankMap(s)
	secs := append([]map[string]any(nil), s.CompletedSections...)
	sort.SliceStable(secs, func(i, j int) bool {
		si := strings.TrimSpace(getString(secs[i]["sub_chapter_id"], ""))
		sj := strings.TrimSpace(getString(secs[j]["sub_chapter_id"], ""))
		ri, ok1 := rankMap[si]
		if !ok1 {
			ri = 1_000_000_000
		}
		rj, ok2 := rankMap[sj]
		if !ok2 {
			rj = 1_000_000_000
		}
		if ri != rj {
			return ri < rj
		}
		mi1, si1 := parseSubIDTuple(si)
		mi2, si2 := parseSubIDTuple(sj)
		if mi1 != mi2 {
			return mi1 < mi2
		}
		if si1 != si2 {
			return si1 < si2
		}
		oi := getInt(secs[i]["actual_order_index"], 1_000_000_000)
		oj := getInt(secs[j]["actual_order_index"], 1_000_000_000)
		return oi < oj
	})
	var parts []string
	for _, sec := range secs {
		parts = append(parts, getString(sec["content"], ""))
	}
	joined := strings.Join(parts, "\n\n")
	joined = sseDoneRe.ReplaceAllString(joined, "")
	joined = sseChunkLineRe.ReplaceAllString(joined, "")
	joined = multiNewlineRe.ReplaceAllString(joined, "\n\n")
	_ = os.MkdirAll(filepath.Dir(outputPath), 0o755)
	return os.WriteFile(outputPath, []byte(strings.TrimSpace(joined)), 0o644)
}

func SaveVersionedSnapshot(s *PaperWriterState, outputPath, tag string) (string, error) {
	if err := SaveMarkdownSnapshot(s, outputPath); err != nil {
		return "", err
	}
	snapDir := paths.ProjectPath("completed_history", "snapshots")
	_ = os.MkdirAll(snapDir, 0o755)
	base := filepath.Base(outputPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	safeTag := strings.Trim(safeSnapTagRe.ReplaceAllString(tag, "_"), "_")
	if safeTag == "" {
		safeTag = "snapshot"
	}
	snapPath := filepath.Join(snapDir, fmt.Sprintf("%s__%s%s", stem, safeTag, ext))
	if mdBytes, err := os.ReadFile(outputPath); err == nil {
		_ = os.WriteFile(snapPath, mdBytes, 0o644)
	}
	statePath := filepath.Join(snapDir, fmt.Sprintf("%s__%s__state.json", stem, safeTag))
	if b, err := json.MarshalIndent(s.ExportCheckpoint(), "", "  "); err == nil {
		_ = os.WriteFile(statePath, b, 0o644)
	}
	return snapPath, nil
}

func SaveStateCheckpoint(s *PaperWriterState, ckptPath string) error {
	_ = os.MkdirAll(filepath.Dir(ckptPath), 0o755)
	if raw, err := paths.ReadFileText(ResolveInputsPath()); err == nil {
		var latest map[string]any
		if json.Unmarshal([]byte(raw), &latest) == nil && latest != nil {
			if v, ok := latest["model"]; ok {
				s.Model = strings.TrimSpace(getString(v, s.Model))
			}
			if v, ok := latest["language"]; ok {
				s.Language = strings.TrimSpace(getString(v, s.Language))
			}
			if v, ok := latest["base_url"]; ok {
				s.BaseURL = strings.TrimSpace(getString(v, s.BaseURL))
			}
			if v, ok := latest["model_api_key"]; ok {
				s.ModelAPIKey = strings.TrimSpace(getString(v, s.ModelAPIKey))
			}
			if v, ok := latest["ark_api_key"]; ok {
				s.ArkAPIKey = strings.TrimSpace(getString(v, s.ArkAPIKey))
			}
			if v, ok := latest["openalex_api_key"]; ok {
				s.OpenAlexAPIKey = strings.TrimSpace(getString(v, s.OpenAlexAPIKey))
			}
			if v, ok := latest["paper_search_limit"]; ok {
				if lim := getInt(v, 0); lim > 0 {
					s.PaperSearchLimit = lim
				}
			}
		}
	}
	snap := s.ExportCheckpoint()
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(ckptPath, b, 0o644); err != nil {
		return err
	}
	entry := map[string]any{
		"saved_at":        time.Now().Format("2006-01-02 15:04:05"),
		"checkpoint_path": ckptPath,
		"phase":           getString(snap["workflow_phase"], ""),
		"node":            getString(snap["current_node"], ""),
		"reason":          getString(snap["last_checkpoint_reason"], ""),
	}
	appendHistoryJSON(checkpointHistoryPath(ckptPath), entry)
	appendHistoryJSON(paths.ProjectPath("completed_history", "workflow_state_history.json"), entry)
	return nil
}

func checkpointHistoryPath(ckptPath string) string {
	if strings.HasSuffix(ckptPath, "_checkpoint.json") {
		return ckptPath[:len(ckptPath)-len("_checkpoint.json")] + "_checkpoint_history.json"
	}
	if strings.HasSuffix(ckptPath, ".json") {
		return ckptPath[:len(ckptPath)-5] + "_history.json"
	}
	return ckptPath + "_history.json"
}

func appendHistoryJSON(filePath string, entry map[string]any) {
	var items []any
	if raw, err := paths.ReadFileText(filePath); err == nil {
		_ = json.Unmarshal([]byte(raw), &items)
	}
	items = append(items, entry)
	if b, err := json.MarshalIndent(items, "", "  "); err == nil {
		_ = os.WriteFile(filePath, b, 0o644)
	}
}

func LoadStateCheckpoint(ckptPath string) (map[string]any, error) {
	raw, err := paths.ReadFileText(ckptPath)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, err
	}
	return data, nil
}

func CatInputFromMD(inputs map[string]any, folderPath string) {
	if folderPath == "" {
		folderPath = paths.ProjectPath("inputs")
	}
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.EqualFold(e.Name(), "research_gaps.md") {
			continue
		}
		if txt, err2 := paths.ReadFileText(filepath.Join(folderPath, e.Name())); err2 == nil {
			prop := strings.TrimSuffix(e.Name(), ".md")
			inputs[prop] = txt
		}
	}
}

func SerializeGuidanceCatalog(m map[string]string) string {
	if len(m) == 0 {
		return "[]"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cat := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		cat = append(cat, map[string]string{"guidance_key": k, "source_file": k + ".md"})
	}
	b, _ := json.MarshalIndent(cat, "", "  ")
	return string(b)
}

func SerializeReviewCatalog(m map[string]string) string {
	if len(m) == 0 {
		return "[]"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cat := make([]map[string]string, 0, len(keys))
	for _, k := range keys {
		cat = append(cat, map[string]string{"review_key": k, "source_file": k + ".md"})
	}
	b, _ := json.MarshalIndent(cat, "", "  ")
	return string(b)
}
