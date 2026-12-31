package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
)

const (
	AnthropicDefaultBaseURL = "https://api.anthropic.com"
)

var allowedModelsByProvider = map[string][]string{
	"base_url":   {"claude-sonnet-4-5-20250929-thinking", "gemini-3.1-pro"},
	"doubao":     {"DeepSeek-V4.1-Flash", "doubao-seed-2-0-mini-260215"},
	"openrouter": {"z-ai/glm-5.1", "x-ai/grok-4.20-multi-agent", "anthropic/claude-opus-4.6"},
	"anthropic":  {"claude-opus-4-6", "claude-opus-4-6-20260205"},
}

var defaultModelByProvider = map[string]string{
	"base_url":   "DeepSeek-V4.1-Flash",
	"doubao":     "DeepSeek-V4.1-Flash",
	"openrouter": "z-ai/glm-5.1",
	"anthropic":  "claude-opus-4-6",
}

type CallRequest struct {
	SystemInput         string
	UserInput           string
	Messages            []map[string]any
	Tools               []map[string]any
	ToolChoice          any
	Model               string
	Provider            string
	BaseURL             string
	APIKey              string
	Thinking            bool
	ThinkingDepth       string // "" | "off" | "low" | "medium" | "high" | "max"
	MaxCompletionTokens int
	Timeout             time.Duration
	Node                string
	OnDelta             func(contentDelta, reasoningDelta string)
	MaxRetries          int
	FallbackModel       string
	OnRetry             func(attempt int, err error, delay time.Duration)
}

// NormalizeThinkingDepth 将用户输入收敛为 off / low / medium / high / max（空串表示未指定）。
func NormalizeThinkingDepth(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled", "0":
		return "off"
	case "low", "minimal":
		return "low"
	case "medium", "med", "default", "normal":
		return "medium"
	case "high":
		return "high"
	case "max", "xhigh", "maximum", "ultra":
		return "max"
	default:
		return ""
	}
}

// NormalizeModelByProvider preserves custom model IDs for base_url/openrouter/anthropic.
func NormalizeModelByProvider(provider, requestedModel string) (string, bool) {
	pk := strings.ToLower(strings.TrimSpace(provider))
	if _, ok := allowedModelsByProvider[pk]; !ok {
		pk = "base_url"
	}
	req := strings.TrimSpace(requestedModel)
	for _, m := range allowedModelsByProvider[pk] {
		if req == m {
			return req, false
		}
	}
	if req != "" && (pk == "base_url" || pk == "openrouter" || pk == "anthropic") {
		return req, false
	}
	fb := defaultModelByProvider[pk]
	if fb == "" {
		fb = "DeepSeek-V4.1-Flash"
	}
	return fb, true
}

func BuildChatCompletionsURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return ""
	}
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(lower, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func BuildAnthropicMessagesURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return ""
	}
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, "/messages") {
		return base
	}
	if strings.HasSuffix(lower, "/v1") {
		return base + "/messages"
	}
	return base + "/v1/messages"
}

type runtimeInputsConfig struct {
	BaseURL       string
	ModelAPIKey   string
	ArkAPIKey     string
	ModelProvider string
}

func loadRuntimeConfigFromInputs() runtimeInputsConfig {
	cand := []string{
		paths.ProjectPath("inputs", "inputs.json"),
		paths.ProjectPath("inputs.json"),
	}
	for _, p := range cand {
		txt, err := paths.ReadFileText(p)
		if err != nil {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(txt), &data); err != nil || data == nil {
			continue
		}
		cfg := runtimeInputsConfig{
			BaseURL:       strings.TrimSpace(asString(data["base_url"], "")),
			ModelAPIKey:   strings.TrimSpace(asString(data["model_api_key"], "")),
			ArkAPIKey:     strings.TrimSpace(asString(data["ark_api_key"], "")),
			ModelProvider: strings.ToLower(strings.TrimSpace(asString(data["model_provider"], ""))),
		}
		// 已移除的内置测试代理（acai/onrender）绝不再使用：历史配置命中时按「未配置」处理，
		// 让调用方拿到「未配置 base_url」的明确报错，而不是去连一个已下线的代理。
		if IsForbiddenBaseURL(cfg.BaseURL) {
			cfg.BaseURL = ""
		}
		return cfg
	}
	return runtimeInputsConfig{}
}

func resolveProvider(explicitProvider, model string) string {
	pr := strings.ToLower(strings.TrimSpace(explicitProvider))
	if pr == "base_url" || pr == "doubao" || pr == "openrouter" || pr == "anthropic" {
		return pr
	}
	ml := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(ml, "doubao") {
		return "doubao"
	}
	for _, m := range allowedModelsByProvider["openrouter"] {
		if strings.EqualFold(ml, m) {
			return "openrouter"
		}
	}
	for _, m := range allowedModelsByProvider["anthropic"] {
		if strings.EqualFold(ml, m) {
			return "anthropic"
		}
	}
	return "base_url"
}

func dumpLLMDebug(event string, info map[string]any) {
	debugDir := paths.ProjectPath("completed_history", "llm_debug")
	_ = os.MkdirAll(debugDir, 0o755)
	now := time.Now()
	safeEv := nonFileSafeRe.ReplaceAllString(nonEmpty(event, "event"), "_")
	p := filepath.Join(debugDir, fmt.Sprintf("%s_%03d_%s.json", now.Format("20060102_150405"), now.Nanosecond()/1e6, safeEv))
	payload := map[string]any{
		"event":  event,
		"time":   now.Format("2006-01-02 15:04:05"),
		"detail": info,
	}
	if b, err := json.MarshalIndent(payload, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0o644)
		_ = os.WriteFile(filepath.Join(debugDir, "latest_debug_path.txt"), []byte(p), 0o644)
	}
}

func CallLLM(ctx context.Context, req CallRequest) (*LLMResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg := loadRuntimeConfigFromInputs()
	if strings.TrimSpace(req.BaseURL) != "" {
		cfg.BaseURL = strings.TrimSpace(req.BaseURL)
	}
	if strings.TrimSpace(req.APIKey) != "" {
		cfg.ModelAPIKey = strings.TrimSpace(req.APIKey)
	}
	if strings.TrimSpace(req.Provider) != "" {
		cfg.ModelProvider = strings.ToLower(strings.TrimSpace(req.Provider))
	}
	canonicalMsgs := NormalizeOpenAIMessages(req.SystemInput, req.UserInput, req.Messages)
	openaiTools := NormalizeOpenAITools(req.Tools)
	provider := resolveProvider(cfg.ModelProvider, req.Model)
	model, coerced := NormalizeModelByProvider(provider, req.Model)
	if coerced {
		dumpLLMDebug("model_normalized_by_provider", map[string]any{
			"provider": provider, "requested_model": req.Model, "normalized_model": model,
		})
	}
	maxTok := req.MaxCompletionTokens
	if maxTok <= 0 {
		maxTok = 32768
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 240 * time.Second
	}
	spanName := nonEmpty(req.Node, "llm:"+model)
	spanCtx, sp, endSpan := observability.StartSpan(ctx, spanName, "llm", map[string]any{
		"provider":  provider,
		"model":     model,
		"has_tools": len(openaiTools) > 0,
	})

	t0 := time.Now()
	maxRetries := req.MaxRetries
	if maxRetries == 0 {
		maxRetries = 2
	} else if maxRetries < 0 {
		maxRetries = 0
	}

	depth := NormalizeThinkingDepth(req.ThinkingDepth)
	dispatch := func(targetModel string) (*LLMResponse, error) {
		var r *LLMResponse
		var e error
		switch provider {
		case "doubao":
			r, e = callDoubao(spanCtx, cfg, targetModel, canonicalMsgs, openaiTools, req.ToolChoice, req.Thinking, depth, maxTok, timeout)
		case "anthropic":
			r, e = callAnthropic(spanCtx, cfg, targetModel, canonicalMsgs, openaiTools, req.ToolChoice, depth, maxTok, timeout, req.OnDelta)
		default:
			r, e = callOpenAICompat(spanCtx, provider, cfg, targetModel, canonicalMsgs, openaiTools, req.ToolChoice, depth, maxTok, timeout, req.OnDelta)
		}
		if e != nil {
			return nil, e
		}
		r.Content = SanitizeSSELeakage(r.Content)
		if strings.TrimSpace(r.Content) == "" && len(r.ToolCalls) == 0 {
			return nil, errors.New("LLM request returned empty response")
		}
		return r, nil
	}

	var resp *LLMResponse
	var err error
	usedModel := model
	for attempt := 0; attempt <= maxRetries; attempt++ {
		resp, err = dispatch(model)
		if err == nil {
			break
		}
		if attempt >= maxRetries || !isRetryableLLMError(err) || spanCtx.Err() != nil {
			break
		}
		delay := time.Duration(500*(1<<attempt)) * time.Millisecond
		if delay > 6*time.Second {
			delay = 6 * time.Second
		}
		if req.OnRetry != nil {
			req.OnRetry(attempt+1, err, delay)
		}
		select {
		case <-spanCtx.Done():
			err = spanCtx.Err()
		case <-time.After(delay):
		}
		if err == spanCtx.Err() {
			break
		}
	}
	if err != nil && strings.TrimSpace(req.FallbackModel) != "" && !strings.EqualFold(strings.TrimSpace(req.FallbackModel), model) && spanCtx.Err() == nil {
		fbModel, _ := NormalizeModelByProvider(provider, req.FallbackModel)
		if req.OnRetry != nil {
			req.OnRetry(maxRetries+1, err, 100*time.Millisecond)
		}
		if fbResp, fbErr := dispatch(fbModel); fbErr == nil {
			resp, err = fbResp, nil
			usedModel = fbModel
		}
	}
	if err != nil {
		dumpLLMDebug("call_llm_raised_error", map[string]any{"model": usedModel, "provider": provider, "error": err.Error()})
		endSpan(err)
		return nil, err
	}
	resp.Model = usedModel
	resp.Provider = provider
	resp.LatencyMS = math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0
	if provider == "openrouter" {
		pricing := CalculateOpenRouterCostUSD(model, resp.Usage.InputTokens, resp.Usage.OutputTokens)
		resp.CostUSD = round6(asFloat(pricing["total_cost_usd"]))
	}
	sp.InputTokens = resp.Usage.InputTokens
	sp.OutputTokens = resp.Usage.OutputTokens
	sp.CostUSD = resp.CostUSD
	sp.TTFTMS = resp.TTFTMS
	sp.Attributes["finish_reason"] = resp.FinishReason
	sp.Attributes["tool_call_count"] = len(resp.ToolCalls)
	endSpan(nil)
	if resp.Usage.InputTokens > 0 || resp.Usage.OutputTokens > 0 {
		RecordTokenUsage(resp.Usage.InputTokens, resp.Usage.OutputTokens, model, req.Node, provider)
	}
	return resp, nil
}

func isRetryableLLMError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, nonRetry := range []string{"http 400", "http 401", "http 403", "http 404", "please set"} {
		if strings.Contains(msg, nonRetry) {
			return false
		}
	}
	for _, retryMarker := range []string{
		"http 429", "http 500", "http 502", "http 503", "http 504",
		"timeout", "deadline exceeded", "eof", "connection reset",
		"broken pipe", "temporarily unavailable", "empty response",
	} {
		if strings.Contains(msg, retryMarker) {
			return true
		}
	}
	return false
}
