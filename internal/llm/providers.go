package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"thesisloom/internal/httpclient"
)

// defaultTemperature 由全局设置注入；<0 表示不向请求体写 temperature 字段。
var defaultTemperature = -1.0

// SetDefaultTemperature 设置所有 OpenAI 兼容请求的采样温度（-1 表示不发送）。
func SetDefaultTemperature(v float64) { defaultTemperature = v }

func callDoubao(
	ctx context.Context,
	cfg runtimeInputsConfig,
	model string,
	msgs []map[string]any,
	tools []map[string]any,
	toolChoice any,
	thinking bool,
	thinkingDepth string,
	maxTok int,
	timeout time.Duration,
) (*LLMResponse, error) {
	key := nonEmpty(cfg.ArkAPIKey, nonEmpty(cfg.ModelAPIKey, strings.TrimSpace(os.Getenv("ARK_API_KEY"))))
	if key == "" {
		return nil, errors.New("please set ark_api_key or ARK_API_KEY for doubao provider")
	}
	thinkMode := "disabled"
	if thinkingDepth != "" {
		if thinkingDepth != "off" {
			thinkMode = "enabled"
		}
	} else if thinking {
		thinkMode = "enabled"
	}
	payload := map[string]any{
		"model":                 model,
		"messages":              msgs,
		"max_completion_tokens": maxTok,
		"thinking":              map[string]any{"type": thinkMode},
	}
	if thinkMode == "enabled" && thinkingDepth != "" {
		eff := thinkingDepth
		if eff == "max" {
			eff = "high"
		}
		payload["reasoning_effort"] = eff
	}
	if len(tools) > 0 {
		payload["tools"] = tools
		if toolChoice != nil {
			payload["tool_choice"] = toolChoice
		}
	}
	urlStr := "https://ark.cn-beijing.volces.com/api/v3/chat/completions"
	return postOpenAISingleShot(ctx, urlStr, key, model, msgs, payload, timeout)
}

func callAnthropic(
	ctx context.Context,
	cfg runtimeInputsConfig,
	model string,
	msgs []map[string]any,
	tools []map[string]any,
	toolChoice any,
	thinkingDepth string,
	maxTok int,
	timeout time.Duration,
	onDelta func(string, string),
) (*LLMResponse, error) {
	base := nonEmpty(cfg.BaseURL, nonEmpty(strings.TrimSpace(os.Getenv("LOCAL_API_URL")), AnthropicDefaultBaseURL))
	token := nonEmpty(cfg.ModelAPIKey, nonEmpty(cfg.ArkAPIKey, nonEmpty(strings.TrimSpace(os.Getenv("LOCAL_API_TOKEN")), strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")))))
	if token == "" {
		return nil, errors.New("please set model_api_key (or ANTHROPIC_API_KEY) for Anthropic provider")
	}
	messagesURL := BuildAnthropicMessagesURL(base)
	if messagesURL == "" {
		return nil, errors.New("please set a valid base_url for Anthropic provider")
	}
	anthSys, anthMsgs, anthTools, anthChoice := ToAnthropicRequestParts(msgs, tools, toolChoice)
	payload := map[string]any{
		"model":      model,
		"max_tokens": maxInt(1, maxTok),
		"messages":   anthMsgs,
	}
	if budget := anthropicThinkingBudget(thinkingDepth, maxTok); budget > 0 {
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	}
	if anthSys != "" {
		payload["system"] = anthSys
	}
	if len(anthTools) > 0 {
		payload["tools"] = anthTools
	}
	if anthChoice != nil {
		payload["tool_choice"] = anthChoice
	}
	raw, _ := json.Marshal(payload)
	t0 := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, messagesURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", httpclient.StripBearerPrefix(token))
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := httpclient.NewClient(messagesURL, timeout).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("anthropic HTTP %d: %s", resp.StatusCode, string(bodyBytes))
	}
	ttftMS := math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0
	var obj map[string]any
	_ = json.Unmarshal(bodyBytes, &obj)
	content, calls, fr := ExtractAnthropicBlocks(obj)
	if content == "" && len(calls) == 0 && obj != nil {
		content = strings.TrimSpace(strings.Join(ExtractContentPartsFromChunk(obj), ""))
	}
	var inTok, outTok int
	if u, ok := obj["usage"].(map[string]any); ok {
		inTok, _ = asInt(u["input_tokens"])
		if inTok == 0 {
			inTok, _ = asInt(u["prompt_tokens"])
		}
		outTok, _ = asInt(u["output_tokens"])
		if outTok == 0 {
			outTok, _ = asInt(u["completion_tokens"])
		}
	}
	if inTok <= 0 {
		inTok = EstimateMessagesTokens(msgs)
	}
	if outTok <= 0 {
		b, _ := json.Marshal(calls)
		outTok = EstimateTokensLocally(content + string(b))
	}
	if onDelta != nil && strings.TrimSpace(content) != "" {
		onDelta(content, "")
	}
	return &LLMResponse{
		Content:      content,
		ToolCalls:    calls,
		Usage:        UsageInfo{InputTokens: inTok, OutputTokens: outTok, TotalTokens: inTok + outTok},
		FinishReason: fr,
		TTFTMS:       ttftMS,
	}, nil
}

func anthropicThinkingBudget(depth string, maxTok int) int {
	var budget int
	switch depth {
	case "low":
		budget = 2048
	case "medium":
		budget = 8192
	case "high":
		budget = 16384
	case "max":
		budget = 32768
	default:
		return 0
	}
	if maxTok > 2048 && budget >= maxTok {
		budget = maxTok - 1024
	}
	if budget < 1024 {
		return 0
	}
	return budget
}

func openAIReasoningCandidates(depth string) []string {
	switch depth {
	case "low":
		return []string{"low", ""}
	case "medium":
		return []string{"medium", ""}
	case "high":
		return []string{"high", ""}
	case "max":
		return []string{"xhigh", "high", ""}
	default:
		return []string{""}
	}
}

func isReasoningParamRejected(statusCode int, body string) bool {
	if statusCode != http.StatusBadRequest && statusCode != http.StatusUnprocessableEntity {
		return false
	}
	low := strings.ToLower(body)
	for _, kw := range []string{"reasoning", "effort", "thinking", "unknown", "unsupported", "invalid", "unrecognized", "extra_forbidden"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func callOpenAICompat(
	ctx context.Context,
	provider string,
	cfg runtimeInputsConfig,
	model string,
	msgs []map[string]any,
	tools []map[string]any,
	toolChoice any,
	thinkingDepth string,
	maxTok int,
	timeout time.Duration,
	onDelta func(string, string),
) (*LLMResponse, error) {
	var base, token string
	if provider == "openrouter" {
		base = nonEmpty(cfg.BaseURL, nonEmpty(strings.TrimSpace(os.Getenv("LOCAL_API_URL")), "https://openrouter.ai/api/v1"))
		token = nonEmpty(cfg.ModelAPIKey, strings.TrimSpace(os.Getenv("LOCAL_API_TOKEN")))
	} else {
		// 不再内置任何测试代理：base_url 必须由用户配置（DeepSeek 官方或 OpenAI 兼容端点）
		base = nonEmpty(cfg.BaseURL, strings.TrimSpace(os.Getenv("LOCAL_API_URL")))
		token = nonEmpty(cfg.ModelAPIKey, strings.TrimSpace(os.Getenv("LOCAL_API_TOKEN")))
	}
	if base == "" {
		return nil, errors.New("未配置 base_url：请在「模型」面板选择 DeepSeek 官方或 OpenAI 兼容端点并保存")
	}
	proxyURL := BuildChatCompletionsURL(base)
	basePayload := map[string]any{
		"model":          model,
		"messages":       msgs,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if defaultTemperature >= 0 {
		basePayload["temperature"] = defaultTemperature
	}
	if maxTok > 0 && maxTok <= 8192 {
		basePayload["max_tokens"] = maxInt(1, maxTok)
	}
	if len(tools) > 0 {
		basePayload["tools"] = tools
		if toolChoice != nil {
			basePayload["tool_choice"] = toolChoice
		}
	}
	client := httpclient.NewClient(proxyURL, timeout)
	effCandidates := openAIReasoningCandidates(thinkingDepth)
	for i, eff := range effCandidates {
		payload := make(map[string]any, len(basePayload)+1)
		for k, v := range basePayload {
			payload[k] = v
		}
		if eff != "" {
			payload["reasoning_effort"] = eff
		}
		raw, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, proxyURL, bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", nonEmpty(httpclient.AuthHeader(token), "Bearer ANY_TOKEN"))

		t0 := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if eff != "" && i+1 < len(effCandidates) && isReasoningParamRejected(resp.StatusCode, string(errBody)) {
				continue
			}
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(errBody))
		}
		out, readErr := readOpenAIStreamOrFallback(ctx, client, proxyURL, token, model, msgs, payload, resp.Body, t0, onDelta)
		resp.Body.Close()
		return out, readErr
	}
	return nil, errors.New("OpenAI 兼容端点调用失败")
}

func readOpenAIStreamOrFallback(
	ctx context.Context,
	client *http.Client,
	proxyURL, token, model string,
	msgs []map[string]any,
	payload map[string]any,
	body io.Reader,
	t0 time.Time,
	onDelta func(string, string),
) (*LLMResponse, error) {
	var contentParts, reasonParts, rawPayloads []string
	acc := NewOpenAIStreamToolCallAccumulator()
	finishReason := "stop"
	var inTok, outTok int
	var ttftMS float64
	ttftRecorded := false

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimLeft(scanner.Text(), "\ufeff \t"))
		if line == "" {
			continue
		}
		rawData := line
		if strings.HasPrefix(line, "data:") {
			rawData = strings.TrimSpace(line[5:])
			if strings.EqualFold(rawData, "[done]") {
				break
			}
		}
		if strings.HasPrefix(rawData, "event:") {
			continue
		}
		rawPayloads = append(rawPayloads, rawData)
		var obj map[string]any
		if err := json.Unmarshal([]byte(rawData), &obj); err != nil {
			low := strings.ToLower(rawData)
			if low != "[done]" && !strings.HasPrefix(low, "data:") && !strings.HasPrefix(low, "id:") && !strings.HasPrefix(low, "event:") && !strings.HasPrefix(low, ":") {
				contentParts = append(contentParts, rawData)
			}
			continue
		}
		fr, saw := acc.FeedChunk(obj)
		if fr != "" {
			finishReason = fr
		}
		pn := ExtractContentPartsFromChunk(obj)
		rn := ExtractReasoningPartsFromChunk(obj)
		if (len(pn) > 0 || saw) && !ttftRecorded {
			ttftMS = math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0
			ttftRecorded = true
		}
		contentParts = append(contentParts, pn...)
		reasonParts = append(reasonParts, rn...)
		if onDelta != nil && (len(pn) > 0 || len(rn) > 0) {
			onDelta(strings.Join(pn, ""), strings.Join(rn, ""))
		}
		if u, ok := obj["usage"].(map[string]any); ok {
			if pt, ok2 := asInt(u["prompt_tokens"]); ok2 && pt > 0 {
				inTok = pt
			}
			if ct, ok2 := asInt(u["completion_tokens"]); ok2 && ct > 0 {
				outTok = ct
			}
		}
	}
	return finalizeOpenAIResponse(ctx, client, proxyURL, token, model, msgs, payload, contentParts, reasonParts, rawPayloads, acc.Build(), finishReason, inTok, outTok, ttftMS)
}

func finalizeOpenAIResponse(
	ctx context.Context,
	client *http.Client,
	proxyURL, token, model string,
	msgs []map[string]any,
	payload map[string]any,
	contentParts, reasonParts, rawPayloads []string,
	calls []ToolCall,
	finishReason string,
	inTok, outTok int,
	ttftMS float64,
) (*LLMResponse, error) {
	fullContent := strings.TrimSpace(strings.Join(contentParts, ""))
	if fullContent == "" && len(calls) == 0 && len(rawPayloads) > 0 {
		joined := strings.TrimSpace(strings.Join(rawPayloads, "\n"))
		if strings.HasPrefix(joined, "{") || strings.HasPrefix(joined, "[") {
			var obj map[string]any
			if err := json.Unmarshal([]byte(joined), &obj); err == nil && obj != nil {
				fullContent = strings.TrimSpace(strings.Join(ExtractContentPartsFromChunk(obj), ""))
				var fr2 string
				calls, fr2 = ExtractOpenAIToolCalls(obj)
				if fr2 != "" {
					finishReason = fr2
				}
				if u, ok := obj["usage"].(map[string]any); ok {
					if pt, ok2 := asInt(u["prompt_tokens"]); ok2 && pt > 0 {
						inTok = pt
					}
					if ct, ok2 := asInt(u["completion_tokens"]); ok2 && ct > 0 {
						outTok = ct
					}
				}
			}
		}
	}
	if fullContent == "" && len(calls) == 0 && len(rawPayloads) == 0 {
		nsPayload := make(map[string]any, len(payload))
		for k, v := range payload {
			if k != "stream_options" {
				nsPayload[k] = v
			}
		}
		nsPayload["stream"] = false
		if res, err := postOpenAISingleShot(ctx, proxyURL, token, model, msgs, nsPayload, 0); err == nil {
			return res, nil
		}
	}
	if fullContent == "" && len(calls) == 0 && len(reasonParts) > 0 {
		fullContent = strings.TrimSpace(strings.Join(reasonParts, ""))
	}
	fullContent = SanitizeSSELeakage(fullContent)
	if inTok <= 0 {
		inTok = EstimateMessagesTokens(msgs)
	}
	if outTok <= 0 {
		b, _ := json.Marshal(calls)
		outTok = EstimateTokensLocally(fullContent + string(b))
	}
	if len(calls) > 0 {
		finishReason = "tool_calls"
	}
	_ = client
	return &LLMResponse{
		Content:      fullContent,
		ToolCalls:    calls,
		Usage:        UsageInfo{InputTokens: inTok, OutputTokens: outTok, TotalTokens: inTok + outTok},
		FinishReason: finishReason,
		TTFTMS:       ttftMS,
	}, nil
}

func postOpenAISingleShot(
	ctx context.Context,
	urlStr, token, model string,
	msgs []map[string]any,
	payload map[string]any,
	timeout time.Duration,
) (*LLMResponse, error) {
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", nonEmpty(httpclient.AuthHeader(token), "Bearer ANY_TOKEN"))
	t0 := time.Now()
	resp, err := httpclient.NewClient(urlStr, timeout).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	var obj map[string]any
	var content string
	var calls []ToolCall
	fr := "stop"
	var inTok, outTok int
	if err := json.Unmarshal(body, &obj); err == nil && obj != nil {
		content = strings.TrimSpace(strings.Join(ExtractContentPartsFromChunk(obj), ""))
		calls, fr = ExtractOpenAIToolCalls(obj)
		if content == "" && len(calls) == 0 {
			content = strings.TrimSpace(strings.Join(ExtractReasoningPartsFromChunk(obj), ""))
		}
		if u, ok := obj["usage"].(map[string]any); ok {
			inTok, _ = asInt(u["prompt_tokens"])
			outTok, _ = asInt(u["completion_tokens"])
		}
	} else {
		content = SanitizeSSELeakage(string(body))
	}
	if inTok <= 0 {
		inTok = EstimateMessagesTokens(msgs)
	}
	if outTok <= 0 {
		b, _ := json.Marshal(calls)
		outTok = EstimateTokensLocally(content + string(b))
	}
	_ = model
	return &LLMResponse{
		Content:      SanitizeSSELeakage(content),
		ToolCalls:    calls,
		Usage:        UsageInfo{InputTokens: inTok, OutputTokens: outTok, TotalTokens: inTok + outTok},
		FinishReason: fr,
		TTFTMS:       math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0,
	}, nil
}
