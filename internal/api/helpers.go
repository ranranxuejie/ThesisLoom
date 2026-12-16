package api

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var asciiWordTokRe = regexp.MustCompile(`[A-Za-z0-9_]+`)

func countMixedWords(txt string) int {
	en := len(asciiWordTokRe.FindAllString(txt, -1))
	zh := 0
	for _, r := range txt {
		if unicode.Is(unicode.Han, r) {
			zh++
		}
	}
	return en + zh
}

func compareSubIDs(a, b string) int {
	pa := strings.Split(strings.TrimSpace(a), ".")
	pb := strings.Split(strings.TrimSpace(b), ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		na, erra := strconv.Atoi(pa[i])
		nb, errb := strconv.Atoi(pb[i])
		if erra == nil && errb == nil {
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			continue
		}
		if erra == nil && errb != nil {
			return -1
		}
		if erra != nil && errb == nil {
			return 1
		}
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	if len(pa) < len(pb) {
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	return 0
}

func buildPlannerOutputs(outline []map[string]any) []map[string]any {
	out := []map[string]any{}
	for _, major := range outline {
		mid := asStr(major["major_chapter_id"])
		mt := asStr(major["major_title"])
		for _, sub := range toMapList(major["sub_sections"]) {
			bp := toSlice(sub["paragraph_blueprints"])
			cr, _ := sub["context_routing"].(map[string]any)
			if cr == nil {
				cr = map[string]any{}
			}
			out = append(out, map[string]any{
				"major_chapter_id":           mid,
				"major_title":                mt,
				"sub_chapter_id":             asStr(sub["sub_chapter_id"]),
				"sub_title":                  asStr(sub["sub_title"]),
				"selected_guidance_key":      asStr(sub["selected_guidance_key"]),
				"guidance_reason":            asStr(sub["guidance_reason"]),
				"paragraph_blueprints_count": len(bp),
				"context_routing":            cr,
			})
		}
	}
	return out
}

func asStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func firstStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func toInt(v any) int {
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

func asFloat(v any, fb float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return fb
	}
}

func toSlice(v any) []any {
	switch xs := v.(type) {
	case []any:
		return xs
	case []string:
		out := make([]any, len(xs))
		for i, s := range xs {
			out[i] = s
		}
		return out
	case []map[string]any:
		out := make([]any, len(xs))
		for i, m := range xs {
			out[i] = m
		}
		return out
	default:
		return []any{}
	}
}

func toMapList(v any) []map[string]any {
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

func toStrList(v any) []string {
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
			if t := strings.TrimSpace(asStr(it)); t != "" && t != "<nil>" {
				out = append(out, t)
			}
		}
	}
	return out
}
