package tools

import (
	"fmt"
	"math"
	"reflect"
	"sort"
)

func ValidateJSONSchema(args any, schema map[string]any, path string) (bool, []string) {
	if path == "" {
		path = "$"
	}
	if len(schema) == 0 {
		return true, nil
	}
	if m, ok := args.(map[string]any); ok {
		if rawErr, has := m["_raw_parse_error"]; has {
			s := fmt.Sprintf("%v", rawErr)
			if len(s) > 200 {
				s = s[:200]
			}
			return false, []string{fmt.Sprintf("%s: arguments could not be parsed as valid JSON object; raw=%s", path, s)}
		}
	}
	var errs []string
	if expType, ok := schema["type"].(string); ok {
		if !checkJSONType(args, expType) {
			errs = append(errs, fmt.Sprintf("%s: expected type '%s', got '%T'", path, expType, args))
			return false, errs
		}
	}
	if enumList, ok := schema["enum"].([]any); ok {
		matched := false
		for _, item := range enumList {
			if reflect.DeepEqual(args, item) {
				matched = true
				break
			}
		}
		if !matched {
			errs = append(errs, fmt.Sprintf("%s: value %v not in allowed enum %v", path, args, enumList))
		}
	}
	if s, ok := args.(string); ok {
		if ml, ok := toNumber(schema["minLength"]); ok && len([]rune(s)) < int(ml) {
			errs = append(errs, fmt.Sprintf("%s: string length %d < minLength %d", path, len([]rune(s)), int(ml)))
		}
		if ml, ok := toNumber(schema["maxLength"]); ok && len([]rune(s)) > int(ml) {
			errs = append(errs, fmt.Sprintf("%s: string length %d > maxLength %d", path, len([]rune(s)), int(ml)))
		}
	}
	if num, ok := toNumber(args); ok {
		if minV, ok2 := toNumber(schema["minimum"]); ok2 && num < minV {
			errs = append(errs, fmt.Sprintf("%s: value %v < minimum %v", path, num, minV))
		}
		if maxV, ok2 := toNumber(schema["maximum"]); ok2 && num > maxV {
			errs = append(errs, fmt.Sprintf("%s: value %v > maximum %v", path, num, maxV))
		}
	}
	if arr, ok := toAnySlice(args); ok {
		if itemSchema, ok2 := schema["items"].(map[string]any); ok2 {
			for idx, it := range arr {
				_, subErrs := ValidateJSONSchema(it, itemSchema, fmt.Sprintf("%s[%d]", path, idx))
				errs = append(errs, subErrs...)
			}
		}
	}
	if obj, ok := args.(map[string]any); ok {
		if reqSlice, ok2 := toStringSliceAny(schema["required"]); ok2 {
			for _, rk := range reqSlice {
				if val, exists := obj[rk]; !exists || val == nil {
					errs = append(errs, fmt.Sprintf("%s.%s: missing required parameter '%s'", path, rk, rk))
				}
			}
		}
		if props, ok2 := schema["properties"].(map[string]any); ok2 {
			if addProps, hasAP := schema["additionalProperties"].(bool); hasAP && !addProps {
				var extra []string
				for k := range obj {
					if _, allowed := props[k]; !allowed {
						extra = append(extra, k)
					}
				}
				if len(extra) > 0 {
					sort.Strings(extra)
					errs = append(errs, fmt.Sprintf("%s: unexpected parameters %v", path, extra))
				}
			}
			for k, val := range obj {
				if subSchema, ok3 := props[k].(map[string]any); ok3 {
					_, subErrs := ValidateJSONSchema(val, subSchema, path+"."+k)
					errs = append(errs, subErrs...)
				}
			}
		}
	}
	return len(errs) == 0, errs
}

func BuildSchemaCorrectionHint(toolName string, errs []string, schema map[string]any) map[string]any {
	var allowed []string
	if props, ok := schema["properties"].(map[string]any); ok {
		for k := range props {
			allowed = append(allowed, k)
		}
		sort.Strings(allowed)
	}
	req, _ := toStringSliceAny(schema["required"])
	return map[string]any{
		"ok":         false,
		"error_type": "schema_validation_error",
		"tool":       toolName,
		"errors":     errs,
		"hint": fmt.Sprintf(
			"Tool '%s' arguments failed JSON Schema validation. Fix the listed fields and retry. Required fields: %v. Allowed fields: %v.",
			toolName, req, allowed,
		),
	}
}

func checkJSONType(v any, expected string) bool {
	switch expected {
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "integer":
		if _, ok := v.(bool); ok {
			return false
		}
		n, ok := toNumber(v)
		return ok && math.Trunc(n) == n
	case "number":
		if _, ok := v.(bool); ok {
			return false
		}
		_, ok := toNumber(v)
		return ok
	case "array":
		_, ok := toAnySlice(v)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "null":
		return v == nil
	default:
		return true
	}
}

func toNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case float32:
		return float64(x), true
	default:
		return 0, false
	}
}

func toAnySlice(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	if s, ok := v.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, true
	}
	return nil, false
}

func toStringSliceAny(v any) ([]string, bool) {
	switch xs := v.(type) {
	case []string:
		return xs, true
	case []any:
		out := make([]string, 0, len(xs))
		for _, it := range xs {
			out = append(out, fmt.Sprintf("%v", it))
		}
		return out, true
	default:
		return nil, false
	}
}
