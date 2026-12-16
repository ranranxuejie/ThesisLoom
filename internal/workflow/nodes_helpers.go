package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"thesisloom/internal/llm"
	"thesisloom/internal/state"
)

var (
	stripPrefixChapRe  = regexp.MustCompile(`(?i)^(chapter|section)\s*\d+(?:\.\d+)*\s*[:\.)\-、]\s*`)
	stripPrefixZHRe    = regexp.MustCompile(`^第\s*\d+(?:\.\d+)*\s*[章节篇部]\s*`)
	stripPrefixNumRe   = regexp.MustCompile(`^\d+(?:\.\d+)*\s*[:\.)\-、]\s*`)
	stripPrefixSpaceRe = regexp.MustCompile(`^\d+(?:\.\d+)*\s+`)
	bulletPrefixRe     = regexp.MustCompile(`^[-*\d\.\)\(\s]+`)
	titleTagPrefixRe   = regexp.MustCompile(`(?i)^(标题|题目|title)\s*[:：]\s*`)
	hashHeadingRe      = regexp.MustCompile(`^#{1,6}\s*`)
)

func CallLLMSafe(ctx context.Context, systemInput, model, node string, thinking bool) (string, error) {
	const retries = 3
	const delay = 2 * time.Second
	if node == "" {
		node = "llm_call"
	}
	var lastErr error
	for attempt := 1; attempt <= retries; attempt++ {
		AppendEvent("detail", fmt.Sprintf("LLM 等待中：第 %d/%d 次请求已发出，等待模型返回。", attempt, retries), map[string]any{
			"node": node, "model": model, "llm_attempt": attempt, "llm_max_retries": retries,
		})
		resp, err := llm.CallLLM(ctx, llm.CallRequest{
			SystemInput: systemInput, Model: model, Thinking: thinking, Node: node,
		})
		if err == nil && resp != nil && strings.TrimSpace(resp.Content) != "" {
			AppendEvent("detail", fmt.Sprintf("LLM 返回成功：第 %d/%d 次请求完成。", attempt, retries), map[string]any{
				"node": node, "model": model, "llm_attempt": attempt, "llm_max_retries": retries,
			})
			return resp.Content, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = errors.New("LLM returned empty string")
		}
		AppendEvent("detail", fmt.Sprintf("LLM 调用失败(第 %d/%d 次): %v", attempt, retries, lastErr), map[string]any{
			"node": node, "model": model, "llm_attempt": attempt, "llm_max_retries": retries,
		})
		if attempt >= retries {
			AppendEvent("key", "LLM 达到最大重试次数，流程将暂停等待继续重试。", map[string]any{
				"node": node, "model": model, "llm_attempt": attempt, "llm_max_retries": retries,
			})
			return "", fmt.Errorf("LLM_RETRY_EXHAUSTED: %w", lastErr)
		}
		time.Sleep(time.Duration(attempt) * delay)
	}
	return "", fmt.Errorf("LLM_RETRY_EXHAUSTED: %v", lastErr)
}

func saveLLMCallCheckpoint(st *state.PaperWriterState, nodeTag string) {
	ckptPath := strings.TrimSpace(st.RuntimeCheckpointPath)
	if ckptPath == "" {
		_, ckptPath = state.BuildOutputPaths(st.Model, st.Topic, st.GetPromptLanguage())
		st.RuntimeCheckpointPath = ckptPath
	}
	st.MarkProgress(nodeTag, "llm_call_ok:"+nodeTag, st.CurrentMajorChapterID, st.CurrentSubChapterID)
	_ = state.SaveStateCheckpoint(st, ckptPath)
}

func coerceDictOrNil(raw string) map[string]any {
	parsed := state.TryParseJSONPayload(raw)
	if m, ok := parsed.(map[string]any); ok {
		return m
	}
	return nil
}

func coerceListOrNil(raw string) []any {
	parsed := state.TryParseJSONPayload(raw)
	switch x := parsed.(type) {
	case []any:
		return x
	case map[string]any:
		for _, k := range []string{"queries", "query_list", "search_queries", "keywords", "items", "data"} {
			if lst, ok := x[k].([]any); ok {
				return lst
			}
			if s, ok := x[k].(string); ok {
				if p2, ok2 := state.TryParseJSONPayload(s).([]any); ok2 {
					return p2
				}
			}
		}
	}
	var cands []any
	for _, seg := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' || r == ';' }) {
		ln := strings.TrimSpace(bulletPrefixRe.ReplaceAllString(strings.TrimSpace(seg), ""))
		if ln == "" || strings.HasPrefix(strings.ToLower(ln), "data:") {
			continue
		}
		cands = append(cands, ln)
	}
	if len(cands) > 0 {
		return cands
	}
	return nil
}

func stripMarkdownFences(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```markdown")
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func stripHeadingNumberPrefix(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return ""
	}
	t = stripPrefixChapRe.ReplaceAllString(t, "")
	t = stripPrefixZHRe.ReplaceAllString(t, "")
	t = stripPrefixNumRe.ReplaceAllString(t, "")
	t = stripPrefixSpaceRe.ReplaceAllString(t, "")
	return strings.TrimSpace(t)
}

func sanitizeTitleWithID(title, chapterID string) string {
	cleaned := stripHeadingNumberPrefix(title)
	cid := strings.TrimSpace(chapterID)
	if cid != "" && cleaned != "" {
		esc := regexp.QuoteMeta(cid)
		re1 := regexp.MustCompile(`^` + esc + `\s*[:\.)\-、]\s*`)
		re2 := regexp.MustCompile(`^` + esc + `\s+`)
		cleaned = re1.ReplaceAllString(cleaned, "")
		cleaned = re2.ReplaceAllString(cleaned, "")
	}
	return strings.TrimSpace(cleaned)
}

func sanitizeOutlineTitles(outline []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(outline))
	for _, major := range outline {
		if major == nil {
			continue
		}
		mc := copyMap(major)
		mid := strings.TrimSpace(asString(mc["major_chapter_id"], ""))
		if ct := sanitizeTitleWithID(asString(mc["major_title"], ""), mid); ct != "" {
			mc["major_title"] = ct
		}
		if cht := sanitizeTitleWithID(asString(mc["chapter_header_title"], ""), mid); cht != "" {
			mc["chapter_header_title"] = cht
		}
		rawSubs, _ := mc["sub_sections"].([]any)
		subs := make([]any, 0, len(rawSubs))
		for _, rs := range rawSubs {
			if sm, ok := rs.(map[string]any); ok {
				sc := copyMap(sm)
				sid := strings.TrimSpace(asString(sc["sub_chapter_id"], ""))
				if st := sanitizeTitleWithID(asString(sc["sub_title"], ""), sid); st != "" {
					sc["sub_title"] = st
				}
				subs = append(subs, sc)
			}
		}
		mc["sub_sections"] = subs
		out = append(out, mc)
	}
	return out
}

func isGoodQuery(q string) bool {
	cleaned := strings.Join(strings.Fields(q), " ")
	if cleaned == "" {
		return false
	}
	cjk := 0
	for _, r := range cleaned {
		if unicode.Is(unicode.Han, r) {
			cjk++
		}
	}
	if cjk > 0 {
		if cjk < 4 {
			return false
		}
	} else if len([]rune(cleaned)) < 8 {
		return false
	}
	low := strings.ToLower(cleaned)
	if low == "data: [done]" || low == "[done]" || low == "done" || strings.HasPrefix(low, "data:") {
		return false
	}
	return low != "ai" && low != "artificial intelligence" && low != "machine learning" && low != "review"
}

func dedupeQueries(queries []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, q := range queries {
		c := strings.Trim(strings.Join(strings.Fields(strings.ReplaceAll(q, "\n", " ")), " "), " -;,.\"'")
		if c == "" {
			continue
		}
		k := strings.ToLower(c)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	return out
}

func persistTopicToInputsJSON(topic string) {
	ct := strings.TrimSpace(topic)
	if ct == "" {
		return
	}
	p := state.ResolveInputsPath()
	payload := map[string]any{}
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &payload)
	}
	payload["topic"] = ct
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if b, err := json.MarshalIndent(payload, "", "  "); err == nil {
		_ = os.WriteFile(p, append(b, '\n'), 0o644)
	}
}

func coerceBool(v any, def bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	if v == nil {
		return def
	}
	t := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", v)))
	if t == "true" || t == "1" || t == "yes" || t == "y" || t == "是" {
		return true
	}
	if t == "false" || t == "0" || t == "no" || t == "n" || t == "否" {
		return false
	}
	return def
}

func normalizeImageList(raw any) []map[string]string {
	var items []map[string]any
	switch x := raw.(type) {
	case []map[string]string:
		out := make([]map[string]string, 0, len(x))
		for _, m := range x {
			det := strings.TrimSpace(firstNonEmpty(m["detailed_description"], m["description"], m["图片的超级详细的描述"]))
			if det == "" {
				continue
			}
			out = append(out, map[string]string{
				"detailed_description": det,
				"title":                strings.TrimSpace(firstNonEmpty(m["title"], m["图标题"])),
				"image_id":             strings.TrimSpace(firstNonEmpty(m["image_id"], m["图片编号"])),
			})
		}
		return out
	case []any:
		for _, it := range x {
			if m, ok := it.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case []map[string]any:
		items = x
	}
	out := make([]map[string]string, 0, len(items))
	for _, it := range items {
		det := strings.TrimSpace(firstNonEmpty(asString(it["detailed_description"], ""), asString(it["description"], ""), asString(it["图片的超级详细的描述"], "")))
		if det == "" {
			continue
		}
		out = append(out, map[string]string{
			"detailed_description": det,
			"title":                strings.TrimSpace(firstNonEmpty(asString(it["title"], ""), asString(it["图标题"], ""))),
			"image_id":             strings.TrimSpace(firstNonEmpty(asString(it["image_id"], ""), asString(it["图片编号"], ""))),
		})
	}
	return out
}

func mergeImagePools(userImgs, plannedImgs []map[string]string) []map[string]string {
	var merged []map[string]string
	seen := make(map[string]bool)
	for _, src := range [][]map[string]string{userImgs, plannedImgs} {
		for _, it := range src {
			det := strings.Join(strings.Fields(strings.ToLower(it["detailed_description"])), " ")
			ttl := strings.Join(strings.Fields(strings.ToLower(it["title"])), " ")
			key := det + "||" + ttl
			if key == "||" || seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, map[string]string{
				"detailed_description": strings.TrimSpace(it["detailed_description"]),
				"title":                strings.TrimSpace(it["title"]),
			})
		}
	}
	return merged
}

func withMajorImageIDs(imgs []map[string]string, majorID string, startIdx int) ([]map[string]string, int) {
	mid := strings.TrimSpace(majorID)
	if mid == "" {
		mid = "0"
	}
	if startIdx < 1 {
		startIdx = 1
	}
	next := startIdx
	out := make([]map[string]string, 0, len(imgs))
	for _, it := range imgs {
		cp := map[string]string{"detailed_description": it["detailed_description"], "title": it["title"], "image_id": strings.TrimSpace(it["image_id"])}
		if cp["image_id"] == "" {
			cp["image_id"] = fmt.Sprintf("%s.%d", mid, next)
		}
		out = append(out, cp)
		next++
	}
	return out, next
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func copyMap(m map[string]any) map[string]any {
	cp := make(map[string]any, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

func asString(v any, fb string) string {
	if v == nil {
		return fb
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		iv, _ := strconv.Atoi(strings.TrimSpace(x))
		return iv
	default:
		return 0
	}
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return 0
	}
}

func round4(v float64) float64 { return float64(int(v*10000+0.5)) / 10000 }
func maxInt(a, b int) int      { if a > b { return a }; return b }
