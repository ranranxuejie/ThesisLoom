package llm

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"thesisloom/internal/paths"
)

const openRouterPricingSource = "openrouter_model_page"
const openRouterGrokThreshold = 200000

type modelPrice struct {
	input          float64
	output         float64
	inputHighTier  float64
	outputHighTier float64
}

var openRouterPrices = map[string]modelPrice{
	"z-ai/glm-5.1":                {input: 0.95, output: 3.15},
	"x-ai/grok-4.20-multi-agent":  {input: 2.0, output: 6.0, inputHighTier: 4.0, outputHighTier: 12.0},
	"anthropic/claude-opus-4.6":   {input: 5.0, output: 25.0},
}

var tokenUsageMu sync.Mutex

func CalculateOpenRouterCostUSD(model string, inputTokens, outputTokens int) map[string]any {
	cfg, ok := openRouterPrices[strings.TrimSpace(model)]
	if !ok {
		return map[string]any{
			"input_cost_usd":              0.0,
			"output_cost_usd":             0.0,
			"total_cost_usd":              0.0,
			"input_price_per_million_usd": 0.0,
			"output_price_per_million_usd": 0.0,
			"pricing_note":                "",
		}
	}
	inP, outP := cfg.input, cfg.output
	note := "standard"
	if strings.TrimSpace(model) == "x-ai/grok-4.20-multi-agent" {
		if maxInt(0, inputTokens)+maxInt(0, outputTokens) > openRouterGrokThreshold {
			inP, outP = cfg.inputHighTier, cfg.outputHighTier
			note = ">200K tier"
		} else {
			note = "<=200K tier"
		}
	}
	inCost := (float64(maxInt(0, inputTokens)) / 1_000_000.0) * inP
	outCost := (float64(maxInt(0, outputTokens)) / 1_000_000.0) * outP
	return map[string]any{
		"input_cost_usd":               inCost,
		"output_cost_usd":              outCost,
		"total_cost_usd":               inCost + outCost,
		"input_price_per_million_usd":  inP,
		"output_price_per_million_usd": outP,
		"pricing_note":                 note,
	}
}

func EstimateTokensLocally(text string) int {
	if text == "" {
		return 0
	}
	nonASCII := 0
	var asciiBuf strings.Builder
	for _, r := range text {
		if r > unicode.MaxASCII {
			nonASCII++
			asciiBuf.WriteByte(' ')
		} else {
			asciiBuf.WriteRune(r)
		}
	}
	words := len(strings.Fields(asciiBuf.String()))
	return int(float64(nonASCII)*1.5+float64(words)*1.3) + 1
}

func EstimateMessagesTokens(messages []map[string]any) int {
	total := 2
	for _, m := range messages {
		if m != nil {
			total += EstimateTokensLocally(asString(m["content"], "")) + 4
		}
	}
	return total
}

func TokenUsageFile() string {
	return paths.ProjectPath("completed_history", "token_usage.json")
}

func defaultTokenUsage() map[string]any {
	return map[string]any{
		"total_input_tokens":     0,
		"total_output_tokens":    0,
		"total_input_cost_usd":   0.0,
		"total_output_cost_usd":  0.0,
		"total_cost_usd":         0.0,
		"call_count":             0,
		"history":                []any{},
		"pricing_source":         openRouterPricingSource,
		"pricing_currency":       "USD",
	}
}

func ReadTokenUsage() map[string]any {
	tokenUsageMu.Lock()
	defer tokenUsageMu.Unlock()
	return readTokenUsageUnlocked()
}

func readTokenUsageUnlocked() map[string]any {
	raw, err := paths.ReadFileText(TokenUsageFile())
	if err != nil {
		return defaultTokenUsage()
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil || data == nil {
		return defaultTokenUsage()
	}
	for k, v := range defaultTokenUsage() {
		if _, ok := data[k]; !ok {
			data[k] = v
		}
	}
	return data
}

func RecordTokenUsage(inputTokens, outputTokens int, model, node, provider string) {
	if inputTokens <= 0 && outputTokens <= 0 {
		return
	}
	provKey := strings.ToLower(strings.TrimSpace(provider))
	pricing := CalculateOpenRouterCostUSD("", 0, 0)
	if provKey == "openrouter" {
		pricing = CalculateOpenRouterCostUSD(model, inputTokens, outputTokens)
	}
	tokenUsageMu.Lock()
	defer tokenUsageMu.Unlock()
	data := readTokenUsageUnlocked()
	prevIn, _ := asInt(data["total_input_tokens"])
	prevOut, _ := asInt(data["total_output_tokens"])
	prevCalls, _ := asInt(data["call_count"])
	inCost, _ := pricing["input_cost_usd"].(float64)
	outCost, _ := pricing["output_cost_usd"].(float64)
	totCost, _ := pricing["total_cost_usd"].(float64)
	data["total_input_tokens"] = prevIn + inputTokens
	data["total_output_tokens"] = prevOut + outputTokens
	data["total_input_cost_usd"] = round6(asFloat(data["total_input_cost_usd"]) + inCost)
	data["total_output_cost_usd"] = round6(asFloat(data["total_output_cost_usd"]) + outCost)
	data["total_cost_usd"] = round6(asFloat(data["total_cost_usd"]) + totCost)
	data["call_count"] = prevCalls + 1
	data["updated_at"] = time.Now().Format("2006-01-02 15:04:05")
	data["pricing_source"] = openRouterPricingSource
	data["pricing_currency"] = "USD"
	hist, _ := data["history"].([]any)
	row := map[string]any{
		"time":                        time.Now().Format("2006-01-02 15:04:05"),
		"provider":                    nonEmpty(provKey, "unknown"),
		"model":                       model,
		"input_tokens":                inputTokens,
		"output_tokens":               outputTokens,
		"input_cost_usd":              round6(inCost),
		"output_cost_usd":             round6(outCost),
		"total_cost_usd":              round6(totCost),
		"input_price_per_million_usd": pricing["input_price_per_million_usd"],
		"output_price_per_million_usd": pricing["output_price_per_million_usd"],
	}
	if note, _ := pricing["pricing_note"].(string); note != "" {
		row["pricing_note"] = note
	}
	if node != "" {
		row["node"] = node
	}
	hist = append(hist, row)
	if len(hist) > 500 {
		hist = hist[len(hist)-500:]
	}
	data["history"] = hist
	p := TokenUsageFile()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if b, err := json.MarshalIndent(data, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0o644)
	}
}

var nonFileSafeRe = regexp.MustCompile(`[^A-Za-z0-9_\-]`)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func round6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func nonEmpty(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}
