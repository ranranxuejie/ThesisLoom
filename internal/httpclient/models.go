package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type cachedModelEntry struct {
	Models    []string `json:"models"`
	UpdatedAt string   `json:"updated_at"`
}

var (
	modelsCacheMu   sync.Mutex
	modelsCacheFile = "models_cache.json"
)

func loadModelsCache() map[string]cachedModelEntry {
	data, err := os.ReadFile(modelsCacheFile)
	if err != nil {
		return map[string]cachedModelEntry{}
	}
	var out map[string]cachedModelEntry
	if err := json.Unmarshal(data, &out); err != nil || out == nil {
		return map[string]cachedModelEntry{}
	}
	return out
}

func saveModelsCache(baseURL string, models []string) {
	if baseURL == "" || len(models) == 0 {
		return
	}
	modelsCacheMu.Lock()
	defer modelsCacheMu.Unlock()
	cache := loadModelsCache()
	cache[baseURL] = cachedModelEntry{
		Models:    models,
		UpdatedAt: time.Now().Format(time.RFC3339),
	}
	if dir := filepath.Dir(modelsCacheFile); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if data, err := json.MarshalIndent(cache, "", "  "); err == nil {
		_ = os.WriteFile(modelsCacheFile, data, 0o644)
	}
}

func getCachedModels(baseURL string) ([]string, bool) {
	if baseURL == "" {
		return nil, false
	}
	modelsCacheMu.Lock()
	defer modelsCacheMu.Unlock()
	cache := loadModelsCache()
	entry, ok := cache[baseURL]
	if !ok || len(entry.Models) == 0 {
		return nil, false
	}
	return entry.Models, true
}

func FetchOpenAIModels(ctx context.Context, baseURL, apiKey string) map[string]any {
	return FetchOpenAIModelsWithCache(ctx, baseURL, apiKey, false)
}

func FetchOpenAIModelsWithCache(ctx context.Context, baseURL, apiKey string, forceRefresh bool) map[string]any {
	v1Base := NormalizeV1BaseURL(baseURL)
	if v1Base == "" {
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": "base_url 不能为空"}
	}
	if !forceRefresh {
		if cached, ok := getCachedModels(v1Base); ok {
			return map[string]any{"ok": true, "models": cached, "count": len(cached), "cached": true, "url": v1Base + "/models"}
		}
	}
	modelsURL := v1Base + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		if cached, ok := getCachedModels(v1Base); ok {
			return map[string]any{"ok": true, "models": cached, "count": len(cached), "cached": true, "message": "远程拉取失败，已加载本地缓存模型列表"}
		}
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	if auth := AuthHeader(apiKey); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := NewClient(modelsURL, 20*time.Second).Do(req)
	if err != nil {
		if cached, ok := getCachedModels(v1Base); ok {
			return map[string]any{"ok": true, "models": cached, "count": len(cached), "cached": true, "message": "远程拉取失败，已加载本地缓存模型列表"}
		}
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": fmt.Sprintf("拉取模型列表失败: %v", err)}
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		if cached, ok := getCachedModels(v1Base); ok {
			return map[string]any{"ok": true, "models": cached, "count": len(cached), "cached": true, "message": "远程鉴权受限，已加载本地缓存模型列表"}
		}
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": fmt.Sprintf("鉴权或网络受限 (HTTP %d): %s", resp.StatusCode, truncStr(string(bodyBytes), 240))}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if cached, ok := getCachedModels(v1Base); ok {
			return map[string]any{"ok": true, "models": cached, "count": len(cached), "cached": true, "message": "远程拉取失败，已加载本地缓存模型列表"}
		}
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": fmt.Sprintf("拉取模型列表失败: HTTP %d %s", resp.StatusCode, truncStr(string(bodyBytes), 240))}
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
		return map[string]any{"ok": false, "models": []string{}, "count": 0, "message": fmt.Sprintf("解析模型响应失败: %v", err)}
	}
	models := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		if id := strings.TrimSpace(item.ID); id != "" {
			models = append(models, id)
		}
	}
	saveModelsCache(v1Base, models)
	return map[string]any{"ok": true, "models": models, "count": len(models), "cached": false, "url": modelsURL}
}

func truncStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func StripBearerPrefix(token string) string {
	t := strings.TrimSpace(token)
	if len(t) >= 7 && strings.EqualFold(t[:7], "bearer ") {
		return strings.TrimSpace(t[7:])
	}
	return t
}

func TestLLMConnection(ctx context.Context, baseURL, apiKey, model, provider string) map[string]any {
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		prov = "base_url"
	}
	modelName := strings.TrimSpace(model)
	if modelName == "" {
		return map[string]any{"ok": false, "message": "model 不能为空"}
	}
	t0 := time.Now()
	if prov == "anthropic" {
		return testAnthropicConnection(ctx, baseURL, apiKey, modelName, prov, t0)
	}
	return testOpenAIConnection(ctx, baseURL, apiKey, modelName, prov, t0)
}

func testAnthropicConnection(ctx context.Context, baseURL, apiKey, modelName, prov string, t0 time.Time) map[string]any {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	lower := strings.ToLower(base)
	urlStr := base + "/v1/messages"
	if strings.HasSuffix(lower, "/messages") {
		urlStr = base
	} else if strings.HasSuffix(lower, "/v1") {
		urlStr = base + "/messages"
	}
	payload := map[string]any{
		"model":      modelName,
		"max_tokens": 256,
		"messages":   []map[string]any{{"role": "user", "content": "Reply with OK and your model name in one short sentence."}},
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, bytes.NewReader(raw))
	if err != nil {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", StripBearerPrefix(apiKey))
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := NewClient(urlStr, 30*time.Second).Do(req)
	if err != nil {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": fmt.Sprintf("Anthropic 测试调用失败: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": fmt.Sprintf("Anthropic 测试调用失败 (HTTP %d): %s", resp.StatusCode, truncStr(string(body), 240))}
	}
	var obj map[string]any
	_ = json.Unmarshal(body, &obj)
	var parts []string
	if blocks, ok := obj["content"].([]any); ok {
		for _, b := range blocks {
			if m, ok := b.(map[string]any); ok && m["type"] == "text" {
				if txt, ok := m["text"].(string); ok {
					parts = append(parts, txt)
				}
			}
		}
	}
	return map[string]any{
		"ok":         true,
		"model":      modelName,
		"provider":   prov,
		"latency_ms": math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0,
		"reply":      truncStr(strings.TrimSpace(strings.Join(parts, "")), 300),
		"usage":      obj["usage"],
	}
}

func testOpenAIConnection(ctx context.Context, baseURL, apiKey, modelName, prov string, t0 time.Time) map[string]any {
	v1Base := NormalizeV1BaseURL(baseURL)
	if v1Base == "" {
		return map[string]any{"ok": false, "message": "base_url 不能为空"}
	}
	chatURL := v1Base + "/chat/completions"
	payload := map[string]any{
		"model": modelName,
		"messages": []map[string]any{
			{"role": "system", "content": "You are a concise assistant."},
			{"role": "user", "content": "Reply with OK and your model name in one short sentence."},
		},
		"max_tokens":  512,
		"temperature": 0.2,
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatURL, bytes.NewReader(raw))
	if err != nil {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	if auth := AuthHeader(apiKey); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := NewClient(chatURL, 30*time.Second).Do(req)
	if err != nil {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": fmt.Sprintf("模型连通性测试失败: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return map[string]any{"ok": false, "model": modelName, "message": fmt.Sprintf("鉴权或网络受限 (HTTP %d): %s", resp.StatusCode, truncStr(string(body), 240))}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return map[string]any{"ok": false, "model": modelName, "provider": prov, "message": fmt.Sprintf("模型连通性测试失败 (HTTP %d): %s", resp.StatusCode, truncStr(string(body), 240))}
	}
	var obj map[string]any
	_ = json.Unmarshal(body, &obj)
	reply := ""
	reasoning := ""
	if choices, ok := obj["choices"].([]any); ok && len(choices) > 0 {
		if ch, ok := choices[0].(map[string]any); ok {
			if msg, ok := ch["message"].(map[string]any); ok {
				if c, ok := msg["content"].(string); ok {
					reply = strings.TrimSpace(c)
				}
				if r, ok := msg["reasoning"].(string); ok {
					reasoning = strings.TrimSpace(r)
				}
			}
		}
	}
	if reply == "" {
		reply = reasoning
	}
	return map[string]any{
		"ok":         true,
		"model":      modelName,
		"provider":   prov,
		"latency_ms": math.Round(float64(time.Since(t0).Microseconds())/10.0) / 100.0,
		"reply":      truncStr(reply, 300),
		"usage":      obj["usage"],
	}
}
