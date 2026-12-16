package state

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	jsonArrExtractRe = regexp.MustCompile(`(?s)\[.*\]`)
	jsonObjExtractRe = regexp.MustCompile(`(?s)\{.*\}`)
)

func TryParseJSONPayload(raw string) any {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil
	}
	cands := []string{
		cleaned,
		strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(cleaned, "```json"), "```"), "```")),
	}
	for _, c := range cands {
		if c == "" {
			continue
		}
		var v any
		if json.Unmarshal([]byte(c), &v) == nil {
			return v
		}
	}
	for _, re := range []*regexp.Regexp{jsonArrExtractRe, jsonObjExtractRe} {
		if m := re.FindString(cleaned); m != "" {
			var v any
			if json.Unmarshal([]byte(m), &v) == nil {
				return v
			}
		}
	}
	return nil
}

func CoerceOutlineList(raw any) []map[string]any {
	switch x := raw.(type) {
	case []map[string]any:
		return x
	case []any:
		return toMapSlice(x)
	case map[string]any:
		for _, k := range []string{"outline", "architect_outline", "architecture_outline", "paper_outline", "chapters", "data"} {
			if v, ok := x[k]; ok {
				if out := CoerceOutlineList(v); len(out) > 0 {
					return out
				}
			}
		}
	case string:
		if parsed := TryParseJSONPayload(x); parsed != nil {
			return CoerceOutlineList(parsed)
		}
	}
	return []map[string]any{}
}

func getFirst(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}

func getString(v any, fb string) string {
	if v == nil {
		return fb
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func getInt(v any, fb int) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		if iv, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return iv
		}
	}
	return fb
}

func getBool(v any, fb bool) bool {
	if v == nil {
		return fb
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return fb
}

func getOptBool(v any) *bool {
	if v == nil {
		return nil
	}
	if b, ok := v.(bool); ok {
		cp := b
		return &cp
	}
	return nil
}

func getAnyMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok && m != nil {
		cp := make(map[string]any, len(m))
		for k, val := range m {
			cp[k] = val
		}
		return cp
	}
	return make(map[string]any)
}

func getStringMap(v any) map[string]string {
	out := make(map[string]string)
	switch m := v.(type) {
	case map[string]string:
		for k, val := range m {
			out[k] = val
		}
	case map[string]any:
		for k, val := range m {
			out[k] = getString(val, "")
		}
	}
	return out
}

func toStrSlice(v any) []string {
	out := []string{}
	switch xs := v.(type) {
	case []string:
		for _, s := range xs {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
	case []any:
		for _, it := range xs {
			if t := strings.TrimSpace(getString(it, "")); t != "" && t != "<nil>" {
				out = append(out, t)
			}
		}
	}
	return out
}

func toMapSlice(v any) []map[string]any {
	out := []map[string]any{}
	switch xs := v.(type) {
	case []map[string]any:
		return xs
	case []any:
		for _, it := range xs {
			if m, ok := it.(map[string]any); ok && m != nil {
				out = append(out, m)
			}
		}
	case map[string]any:
		for _, it := range xs {
			if m, ok := it.(map[string]any); ok && m != nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func normalizeImageDescriptions(raw any) []map[string]string {
	items := toMapSlice(raw)
	result := make([]map[string]string, 0, len(items))
	for _, it := range items {
		detailed := strings.TrimSpace(getString(getFirst(it, "detailed_description", "description", "图片的超级详细的描述"), ""))
		title := strings.TrimSpace(getString(getFirst(it, "title", "图标题"), ""))
		if detailed == "" {
			continue
		}
		result = append(result, map[string]string{
			"detailed_description": detailed,
			"title":                title,
		})
	}
	return result
}
