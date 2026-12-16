package llm

import (
	"fmt"
	"net/url"
	"strings"
)

// baseurl.go —— base_url 的准入校验。
//
// 只允许两类模型端点：
//   - deepseek：DeepSeek 官方 API（固定 https://api.deepseek.com）；
//   - openai_compat：用户自备的 OpenAI 兼容端点（典型 https://agi.tongji.edu.cn/v1）。
//
// 内置测试代理（acai / onrender）已彻底移除，命中即拒绝，绝不做静默兜底。

// DeepSeekBaseURL 是 DeepSeek 官方端点；provider=deepseek 时固定使用。
const DeepSeekBaseURL = "https://api.deepseek.com"

// DefaultOpenAICompatBaseURL 是 OpenAI 兼容端点的示例（同济大学大模型平台）。
const DefaultOpenAICompatBaseURL = "https://agi.tongji.edu.cn/v1"

// 模型提供方（provider）的两类取值。
const (
	ProviderDeepSeek     = "deepseek"
	ProviderOpenAICompat = "openai_compat"
)

// forbiddenBaseURLMarkers 命中即视为「已移除的内置测试代理」。
var forbiddenBaseURLMarkers = []string{"acai", "onrender"}

// IsForbiddenBaseURL 判断 base_url 是否命中 acai/onrender 等已移除的测试代理。
func IsForbiddenBaseURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return false
	}
	for _, marker := range forbiddenBaseURLMarkers {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

// CanonicalProvider 把 provider 别名归一化为两类：deepseek | openai_compat。
// 历史值 base_url / openai 都按 openai_compat 处理；其它值（含空）直接报错。
func CanonicalProvider(provider string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderDeepSeek:
		return ProviderDeepSeek, nil
	case ProviderOpenAICompat, "base_url", "openai", "custom", "compatible":
		return ProviderOpenAICompat, nil
	default:
		return "", fmt.Errorf("不支持的模型提供方 %q：仅支持 deepseek 或 openai_compat", strings.TrimSpace(provider))
	}
}

// NormalizeBaseURL 校验并规范化 base_url。
// provider: "deepseek" | "openai_compat"（也接受历史别名 base_url）。
func NormalizeBaseURL(provider, raw string) (string, error) {
	canon, err := CanonicalProvider(provider)
	if err != nil {
		return "", err
	}
	if canon == ProviderDeepSeek {
		// DeepSeek 官方端点固定，忽略调用方传入的 raw
		return DeepSeekBaseURL, nil
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("base_url 不能为空：请填写真实的 OpenAI 兼容端点（如 %s）", DefaultOpenAICompatBaseURL)
	}
	if IsForbiddenBaseURL(v) {
		return "", fmt.Errorf("已移除内置测试代理，请填写真实的 OpenAI 兼容端点（如 %s）", DefaultOpenAICompatBaseURL)
	}
	low := strings.ToLower(v)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return "", fmt.Errorf("base_url 必须以 http:// 或 https:// 开头：%s", v)
	}
	u, perr := url.Parse(v)
	if perr != nil || strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("base_url 不是合法的 URL：%s", v)
	}
	return strings.TrimRight(v, "/"), nil
}
