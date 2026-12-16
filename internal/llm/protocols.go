package llm

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ToolCall struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Arguments    map[string]any `json:"arguments"`
	RawArguments string         `json:"raw_arguments"`
}

func (tc ToolCall) ToOpenAIDict() map[string]any {
	argsStr := tc.RawArguments
	if strings.TrimSpace(argsStr) == "" {
		b, _ := json.Marshal(tc.Arguments)
		argsStr = string(b)
	}
	return map[string]any{
		"id":   tc.ID,
		"type": "function",
		"function": map[string]any{
			"name":      tc.Name,
			"arguments": argsStr,
		},
	}
}

type UsageInfo struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type LLMResponse struct {
	Content      string     `json:"content"`
	ToolCalls    []ToolCall `json:"tool_calls"`
	Usage        UsageInfo  `json:"usage"`
	FinishReason string     `json:"finish_reason"`
	Model        string     `json:"model"`
	Provider     string     `json:"provider"`
	LatencyMS    float64    `json:"latency_ms"`
	TTFTMS       float64    `json:"ttft_ms"`
	CostUSD      float64    `json:"cost_usd"`
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func SafeParseToolArgs(raw any) (map[string]any, string) {
	if raw == nil {
		return map[string]any{}, "{}"
	}
	if m, ok := raw.(map[string]any); ok {
		b, _ := json.Marshal(m)
		return m, string(b)
	}
	text := strings.TrimSpace(fmt.Sprintf("%v", raw))
	if text == "" {
		return map[string]any{}, "{}"
	}
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err == nil {
		if m, ok := parsed.(map[string]any); ok {
			return m, text
		}
		return map[string]any{"_value": parsed}, text
	}
	return map[string]any{"_raw_parse_error": text}, text
}

func NormalizeOpenAIMessages(systemInput, userInput string, messages []map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(messages)+2)
	if len(messages) > 0 {
		hasSystem := false
		for _, m := range messages {
			if m == nil {
				continue
			}
			if role, _ := m["role"].(string); role == "system" {
				hasSystem = true
				break
			}
		}
		if systemInput != "" && !hasSystem {
			result = append(result, map[string]any{"role": "system", "content": systemInput})
		}
		for _, m := range messages {
			if m == nil {
				continue
			}
			cp := make(map[string]any, len(m))
			for k, v := range m {
				cp[k] = v
			}
			result = append(result, cp)
		}
		if userInput != "" {
			result = append(result, map[string]any{"role": "user", "content": userInput})
		}
		if len(result) == 0 {
			return []map[string]any{{"role": "user", "content": " "}}
		}
		return result
	}
	if systemInput != "" {
		result = append(result, map[string]any{"role": "system", "content": systemInput})
	}
	if userInput != "" {
		result = append(result, map[string]any{"role": "user", "content": userInput})
	} else if systemInput != "" {
		result = append(result, map[string]any{"role": "user", "content": " "})
	} else {
		result = append(result, map[string]any{"role": "user", "content": ""})
	}
	return result
}

func NormalizeOpenAITools(tools []map[string]any) []map[string]any {
	if len(tools) == 0 {
		return nil
	}
	normalized := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		if ttype, _ := t["type"].(string); ttype == "function" {
			if _, ok := t["function"].(map[string]any); ok {
				normalized = append(normalized, t)
				continue
			}
		}
		if name, ok := t["name"].(string); ok && name != "" {
			params := t["parameters"]
			if params == nil {
				params = t["input_schema"]
			}
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			desc, _ := t["description"].(string)
			normalized = append(normalized, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        name,
					"description": desc,
					"parameters":  params,
				},
			})
		}
	}
	return normalized
}

func ToAnthropicRequestParts(
	messages []map[string]any,
	tools []map[string]any,
	toolChoice any,
) (string, []map[string]any, []map[string]any, map[string]any) {
	var sysParts []string
	anthMsgs := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		role := strings.ToLower(strings.TrimSpace(asString(msg["role"], "user")))
		content := msg["content"]
		if role == "system" {
			if s := asString(content, ""); s != "" {
				sysParts = append(sysParts, s)
			}
			continue
		}
		if role == "assistant" {
			blocks := buildAnthropicAssistantBlocks(msg, content)
			anthMsgs = append(anthMsgs, map[string]any{"role": "assistant", "content": blocks})
			continue
		}
		if role == "tool" {
			tb := map[string]any{
				"type":        "tool_result",
				"tool_use_id": asString(msg["tool_call_id"], ""),
				"content":     asString(content, ""),
			}
			if n := len(anthMsgs); n > 0 && anthMsgs[n-1]["role"] == "user" {
				if prevBlocks, ok := anthMsgs[n-1]["content"].([]map[string]any); ok {
					anthMsgs[n-1]["content"] = append(prevBlocks, tb)
					continue
				}
			}
			anthMsgs = append(anthMsgs, map[string]any{"role": "user", "content": []map[string]any{tb}})
			continue
		}
		if lst, ok := content.([]any); ok {
			anthMsgs = append(anthMsgs, map[string]any{"role": "user", "content": lst})
		} else {
			tv := strings.TrimSpace(asString(content, ""))
			if tv == "" {
				tv = "Please follow system instructions."
			}
			anthMsgs = append(anthMsgs, map[string]any{"role": "user", "content": tv})
		}
	}
	if len(anthMsgs) == 0 {
		anthMsgs = append(anthMsgs, map[string]any{"role": "user", "content": "Please follow system instructions."})
	}
	anthTools := buildAnthropicTools(tools)
	anthChoice := buildAnthropicChoice(toolChoice)
	return strings.TrimSpace(strings.Join(sysParts, "\n\n")), anthMsgs, anthTools, anthChoice
}

func buildAnthropicAssistantBlocks(msg map[string]any, content any) []map[string]any {
	blocks := make([]map[string]any, 0)
	if s, ok := content.(string); ok && strings.TrimSpace(s) != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": s})
	} else if lst, ok := content.([]map[string]any); ok {
		blocks = append(blocks, lst...)
	}
	if rawTCs, ok := msg["tool_calls"].([]any); ok {
		for _, item := range rawTCs {
			tc, ok := item.(map[string]any)
			if !ok {
				continue
			}
			appendAssistantToolUse(&blocks, tc)
		}
	} else if rawTCs2, ok := msg["tool_calls"].([]map[string]any); ok {
		for _, tc := range rawTCs2 {
			appendAssistantToolUse(&blocks, tc)
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, map[string]any{"type": "text", "text": ""})
	}
	return blocks
}

func appendAssistantToolUse(blocks *[]map[string]any, tc map[string]any) {
	fn, _ := tc["function"].(map[string]any)
	name := strings.TrimSpace(asString(fn["name"], ""))
	if name == "" {
		name = strings.TrimSpace(asString(tc["name"], ""))
	}
	rawArgs := fn["arguments"]
	if rawArgs == nil {
		rawArgs = tc["arguments"]
	}
	argsDict, _ := SafeParseToolArgs(rawArgs)
	id := asString(tc["id"], "")
	if id == "" {
		id = newID("toolu_")
	}
	*blocks = append(*blocks, map[string]any{
		"type":  "tool_use",
		"id":    id,
		"name":  name,
		"input": argsDict,
	})
}

func buildAnthropicTools(tools []map[string]any) []map[string]any {
	norm := NormalizeOpenAITools(tools)
	if len(norm) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(norm))
	for _, t := range norm {
		fn, _ := t["function"].(map[string]any)
		out = append(out, map[string]any{
			"name":         fn["name"],
			"description":  asString(fn["description"], ""),
			"input_schema": fn["parameters"],
		})
	}
	return out
}

func buildAnthropicChoice(toolChoice any) map[string]any {
	if s, ok := toolChoice.(string); ok {
		if s == "auto" {
			return map[string]any{"type": "auto"}
		}
		if s == "required" {
			return map[string]any{"type": "any"}
		}
	}
	if m, ok := toolChoice.(map[string]any); ok {
		var fnName string
		if fn, ok2 := m["function"].(map[string]any); ok2 {
			fnName = asString(fn["name"], "")
		}
		if fnName == "" {
			fnName = asString(m["name"], "")
		}
		if fnName != "" {
			return map[string]any{"type": "tool", "name": fnName}
		}
	}
	return nil
}

type streamSlot struct {
	id        string
	name      string
	arguments strings.Builder
}

type OpenAIStreamToolCallAccumulator struct {
	slots map[int]*streamSlot
}

func NewOpenAIStreamToolCallAccumulator() *OpenAIStreamToolCallAccumulator {
	return &OpenAIStreamToolCallAccumulator{slots: make(map[int]*streamSlot)}
}

func (a *OpenAIStreamToolCallAccumulator) FeedChunk(obj map[string]any) (string, bool) {
	choices, ok := obj["choices"].([]any)
	if !ok {
		return "", false
	}
	finishReason := ""
	sawAny := false
	for _, item := range choices {
		ch, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if fr := asString(ch["finish_reason"], ""); fr != "" {
			finishReason = fr
		}
		delta, _ := ch["delta"].(map[string]any)
		if delta == nil {
			continue
		}
		if asString(delta["content"], "") != "" {
			sawAny = true
		}
		if tds, ok := delta["tool_calls"].([]any); ok && len(tds) > 0 {
			sawAny = true
			for pos, rawTD := range tds {
				td, ok := rawTD.(map[string]any)
				if !ok {
					continue
				}
				idx := pos
				if iv, ok := asInt(td["index"]); ok {
					idx = iv
				}
				slot := a.slots[idx]
				if slot == nil {
					slot = &streamSlot{}
					a.slots[idx] = slot
				}
				if id := asString(td["id"], ""); id != "" {
					slot.id = id
				}
				if fn, ok := td["function"].(map[string]any); ok {
					if nm := asString(fn["name"], ""); nm != "" {
						slot.name += nm
					}
					if ag := asString(fn["arguments"], ""); ag != "" {
						slot.arguments.WriteString(ag)
					}
				}
			}
		}
	}
	return finishReason, sawAny
}

func (a *OpenAIStreamToolCallAccumulator) Build() []ToolCall {
	keys := make([]int, 0, len(a.slots))
	for k := range a.slots {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	calls := make([]ToolCall, 0, len(keys))
	for _, k := range keys {
		slot := a.slots[k]
		name := strings.TrimSpace(slot.name)
		if name == "" {
			continue
		}
		argsMap, rawArgs := SafeParseToolArgs(slot.arguments.String())
		id := slot.id
		if id == "" {
			id = newID("call_")
		}
		calls = append(calls, ToolCall{
			ID:           id,
			Name:         name,
			Arguments:    argsMap,
			RawArguments: rawArgs,
		})
	}
	return calls
}

func ExtractOpenAIToolCalls(obj map[string]any) ([]ToolCall, string) {
	calls := make([]ToolCall, 0)
	finishReason := "stop"
	choices, ok := obj["choices"].([]any)
	if !ok || len(choices) == 0 {
		return calls, finishReason
	}
	ch, _ := choices[0].(map[string]any)
	if fr := asString(ch["finish_reason"], ""); fr != "" {
		finishReason = fr
	}
	msg, _ := ch["message"].(map[string]any)
	rawTCs, _ := msg["tool_calls"].([]any)
	for _, item := range rawTCs {
		tc, ok := item.(map[string]any)
		if !ok {
			continue
		}
		fn, _ := tc["function"].(map[string]any)
		name := strings.TrimSpace(asString(fn["name"], ""))
		if name == "" {
			name = strings.TrimSpace(asString(tc["name"], ""))
		}
		if name == "" {
			continue
		}
		rawArgs := fn["arguments"]
		if rawArgs == nil {
			rawArgs = tc["arguments"]
		}
		argsMap, rawStr := SafeParseToolArgs(rawArgs)
		id := asString(tc["id"], "")
		if id == "" {
			id = newID("call_")
		}
		calls = append(calls, ToolCall{ID: id, Name: name, Arguments: argsMap, RawArguments: rawStr})
	}
	return calls, finishReason
}

func ExtractAnthropicBlocks(obj map[string]any) (string, []ToolCall, string) {
	var textParts []string
	calls := make([]ToolCall, 0)
	stopReason := asString(obj["stop_reason"], "end_turn")
	if contentList, ok := obj["content"].([]any); ok {
		for _, item := range contentList {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch asString(m["type"], "") {
			case "text":
				textParts = append(textParts, asString(m["text"], ""))
			case "tool_use":
				name := strings.TrimSpace(asString(m["name"], ""))
				if name == "" {
					continue
				}
				argsMap, rawStr := SafeParseToolArgs(m["input"])
				id := asString(m["id"], "")
				if id == "" {
					id = newID("toolu_")
				}
				calls = append(calls, ToolCall{ID: id, Name: name, Arguments: argsMap, RawArguments: rawStr})
			}
		}
	}
	fr := "stop"
	if len(calls) > 0 || stopReason == "tool_use" {
		fr = "tool_calls"
	}
	return strings.TrimSpace(strings.Join(textParts, "")), calls, fr
}

func ExtractContentPartsFromChunk(obj map[string]any) []string {
	var parts []string
	var appendVal func(v any)
	appendVal = func(v any) {
		switch x := v.(type) {
		case string:
			parts = append(parts, x)
		case []any:
			for _, it := range x {
				appendVal(it)
			}
		case map[string]any:
			if t, ok := x["text"].(string); ok {
				parts = append(parts, t)
			} else if c, ok := x["content"].(string); ok {
				parts = append(parts, c)
			}
		}
	}
	if ot, ok := obj["type"].(string); ok {
		df := obj["data"]
		if ot == "string" {
			appendVal(df)
		} else if ot == "object" {
			if dm, ok := df.(map[string]any); ok {
				appendVal(dm["content"])
				appendVal(dm["text"])
				appendVal(dm["message"])
			} else {
				appendVal(df)
			}
		}
	}
	if choices, ok := obj["choices"].([]any); ok {
		for _, item := range choices {
			ch, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if msg, ok := ch["message"].(map[string]any); ok {
				appendVal(msg["content"])
			}
			appendVal(ch["text"])
			if delta, ok := ch["delta"].(map[string]any); ok {
				appendVal(delta["content"])
			}
		}
	}
	appendVal(obj["output_text"])
	appendVal(obj["content"])
	appendVal(obj["text"])
	if respObj, ok := obj["response"].(map[string]any); ok {
		appendVal(respObj["output_text"])
	}
	return parts
}

func ExtractReasoningPartsFromChunk(obj map[string]any) []string {
	var parts []string
	if choices, ok := obj["choices"].([]any); ok {
		for _, item := range choices {
			ch, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if msg, ok := ch["message"].(map[string]any); ok {
				if r, ok := msg["reasoning"].(string); ok && r != "" {
					parts = append(parts, r)
				}
				if r, ok := msg["reasoning_content"].(string); ok && r != "" {
					parts = append(parts, r)
				}
				if r, ok := msg["thinking"].(string); ok && r != "" {
					parts = append(parts, r)
				}
			}
			if delta, ok := ch["delta"].(map[string]any); ok {
				if r, ok := delta["reasoning"].(string); ok && r != "" {
					parts = append(parts, r)
				}
				if r, ok := delta["reasoning_content"].(string); ok && r != "" {
					parts = append(parts, r)
				}
				if r, ok := delta["thinking"].(string); ok && r != "" {
					parts = append(parts, r)
				}
			}
		}
	}
	return parts
}

var sseDoneLineRe = regexp.MustCompile(`(?im)^\s*data:\s*\[done\]\s*$`)

func SanitizeSSELeakage(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(raw), "data: [done]") {
		return ""
	}
	lines := strings.Split(raw, "\n")
	hasSSE := false
	for _, ln := range lines {
		norm := strings.TrimLeft(ln, "\ufeff \t")
		if strings.HasPrefix(norm, "data:") {
			hasSSE = true
			break
		}
	}
	if !hasSSE {
		return strings.TrimSpace(strings.ReplaceAll(raw, "data: [DONE]", ""))
	}
	var recovered []string
	for _, ln := range lines {
		norm := strings.TrimLeft(ln, "\ufeff \t")
		if !strings.HasPrefix(norm, "data:") {
			continue
		}
		payload := strings.TrimSpace(norm[5:])
		if strings.EqualFold(payload, "[done]") {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(payload), &obj); err == nil {
			recovered = append(recovered, ExtractContentPartsFromChunk(obj)...)
		}
	}
	if len(recovered) > 0 {
		return strings.TrimSpace(strings.Join(recovered, ""))
	}
	var cleaned []string
	for _, ln := range lines {
		norm := strings.TrimLeft(ln, "\ufeff \t")
		if strings.HasPrefix(strings.ToLower(norm), "data: [done]") || strings.HasPrefix(norm, "data: {") {
			continue
		}
		cleaned = append(cleaned, ln)
	}
	return strings.TrimSpace(sseDoneLineRe.ReplaceAllString(strings.Join(cleaned, "\n"), ""))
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

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case json.Number:
		iv, err := x.Int64()
		return int(iv), err == nil
	case string:
		iv, err := strconv.Atoi(strings.TrimSpace(x))
		return iv, err == nil
	default:
		return 0, false
	}
}
