package swarm

import (
	"fmt"

	"thesisloom/internal/appcfg"
)

// settings.go —— v3.3 的「全局超参数」视图。
//
// 唯一事实来源是 internal/appcfg（<workspace>/settings.json，0600 原子写），
// 这里不再另存一份文件，只把 appcfg 的字段映射成 v3.3 的语义命名，
// 让上下文策略 / 重试 / 超时 / 并发 / 预算这些生效点只依赖一个入口。
//
// 字段对照（v3.3 → appcfg）：
//
//	context_window           → ContextWindowTokens
//	max_output_tokens        → MaxOutputTokens
//	compaction_watermark     → CompactionRatio
//	retain_ratio             → RetainRatio
//	max_llm_retries          → MaxLLMRetries
//	max_tool_retries         → MaxToolRetries
//	max_agent_steps          → MaxAgentSteps
//	llm_timeout_seconds      → RequestTimeout
//	tool_timeout_seconds     → ToolTimeout
//	max_subagent_concurrency → Concurrency
//	max_tokens_per_turn      → MaxRunTokens
//	max_cost_usd             → MaxRunCostUSD
//	temperature              → Temperature

// Settings 是 v3.3 视角的全局超参数快照。
type Settings struct {
	ContextWindow          int     `json:"context_window"`           // 上下文窗口 tokens
	MaxOutputTokens        int     `json:"max_output_tokens"`        // 单次补全上限
	CompactionWatermark    float64 `json:"compaction_watermark"`     // 压缩触发水位
	RetainRatio            float64 `json:"retain_ratio"`             // 压缩后逐字保留比例
	MaxLLMRetries          int     `json:"max_llm_retries"`          // 模型调用重试
	MaxToolRetries         int     `json:"max_tool_retries"`         // 工具调用重试
	MaxAgentSteps          int     `json:"max_agent_steps"`          // 单轮工具循环步数
	LLMTimeoutSeconds      int     `json:"llm_timeout_seconds"`      // 单次模型调用超时
	ToolTimeoutSeconds     int     `json:"tool_timeout_seconds"`     // 单个工具执行超时
	MaxSubagentConcurrency int     `json:"max_subagent_concurrency"` // 并行子智能体并发度
	MaxTokensPerTurn       int     `json:"max_tokens_per_turn"`      // 单轮 token 预算
	MaxCostUSD             float64 `json:"max_cost_usd"`             // 单轮成本预算
	Temperature            float64 `json:"temperature"`              // 采样温度
}

// DefaultSettings 返回 appcfg 的默认值在 v3.3 视图下的映射。
func DefaultSettings() Settings {
	return settingsFromAppCfg(appcfg.Default())
}

// LoadSettings 读取当前生效的全局设置（唯一事实来源：internal/appcfg）。
func LoadSettings() Settings {
	return settingsFromAppCfg(appcfg.Load())
}

func settingsFromAppCfg(c appcfg.Settings) Settings {
	return Settings{
		ContextWindow:          c.ContextWindowTokens,
		MaxOutputTokens:        c.MaxOutputTokens,
		CompactionWatermark:    c.CompactionRatio,
		RetainRatio:            c.RetainRatio,
		MaxLLMRetries:          c.MaxLLMRetries,
		MaxToolRetries:         c.MaxToolRetries,
		MaxAgentSteps:          c.MaxAgentSteps,
		LLMTimeoutSeconds:      c.RequestTimeout,
		ToolTimeoutSeconds:     c.ToolTimeout,
		MaxSubagentConcurrency: c.Concurrency,
		MaxTokensPerTurn:       c.MaxRunTokens,
		MaxCostUSD:             c.MaxRunCostUSD,
		Temperature:            c.Temperature,
	}
}

// applyToAppCfg 把 v3.3 视图写回 appcfg（/api/v3/settings 的部分更新用）。
func (s Settings) applyToAppCfg(c appcfg.Settings) appcfg.Settings {
	if s.ContextWindow > 0 {
		c.ContextWindowTokens = s.ContextWindow
	}
	if s.MaxOutputTokens > 0 {
		c.MaxOutputTokens = s.MaxOutputTokens
	}
	if s.CompactionWatermark > 0 {
		c.CompactionRatio = s.CompactionWatermark
	}
	if s.RetainRatio > 0 {
		c.RetainRatio = s.RetainRatio
	}
	c.MaxLLMRetries = s.MaxLLMRetries
	c.MaxToolRetries = s.MaxToolRetries
	if s.MaxAgentSteps > 0 {
		c.MaxAgentSteps = s.MaxAgentSteps
	}
	if s.LLMTimeoutSeconds > 0 {
		c.RequestTimeout = s.LLMTimeoutSeconds
	}
	if s.ToolTimeoutSeconds > 0 {
		c.ToolTimeout = s.ToolTimeoutSeconds
	}
	if s.MaxSubagentConcurrency > 0 {
		c.Concurrency = s.MaxSubagentConcurrency
	}
	if s.MaxTokensPerTurn > 0 {
		c.MaxRunTokens = s.MaxTokensPerTurn
	}
	if s.MaxCostUSD > 0 {
		c.MaxRunCostUSD = s.MaxCostUSD
	}
	c.Temperature = s.Temperature
	return c
}

// SaveSettings 校验后把 v3.3 视图写回 appcfg（唯一事实来源仍是 settings.json）。
// 返回的错误是中文范围错误，API 层直接转 400。
func SaveSettings(s Settings) error {
	if err := ValidateSettings(s); err != nil {
		return err
	}
	return appcfg.Save(s.applyToAppCfg(appcfg.Load()))
}

// ValidateSettings 校验 v3.3 的范围（越界返回中文错误，API 层转 400）。
func ValidateSettings(s Settings) error {
	if s.ContextWindow < 8_000 || s.ContextWindow > 10_000_000 {
		return fmt.Errorf("上下文窗口需在 8000–10000000 tokens 之间（当前 %d）", s.ContextWindow)
	}
	if s.MaxOutputTokens < 256 || s.MaxOutputTokens > 1_000_000 {
		return fmt.Errorf("单次输出上限需在 256–1000000 tokens 之间（当前 %d）", s.MaxOutputTokens)
	}
	if s.CompactionWatermark < 0.5 || s.CompactionWatermark > 0.95 {
		return fmt.Errorf("压缩水位需在 0.5–0.95 之间（当前 %.2f）", s.CompactionWatermark)
	}
	if s.RetainRatio < 0.05 || s.RetainRatio > 0.6 {
		return fmt.Errorf("保留比例需在 0.05–0.6 之间（当前 %.2f）", s.RetainRatio)
	}
	if s.MaxLLMRetries < 0 || s.MaxLLMRetries > 5 {
		return fmt.Errorf("模型重试次数需在 0–5 之间（当前 %d）", s.MaxLLMRetries)
	}
	if s.MaxToolRetries < 0 || s.MaxToolRetries > 5 {
		return fmt.Errorf("工具重试次数需在 0–5 之间（当前 %d）", s.MaxToolRetries)
	}
	if s.MaxAgentSteps < 1 || s.MaxAgentSteps > 200 {
		return fmt.Errorf("最大步数需在 1–200 之间（当前 %d）", s.MaxAgentSteps)
	}
	if s.LLMTimeoutSeconds < 10 || s.LLMTimeoutSeconds > 1800 {
		return fmt.Errorf("模型超时需在 10–1800 秒之间（当前 %d）", s.LLMTimeoutSeconds)
	}
	if s.ToolTimeoutSeconds < 10 || s.ToolTimeoutSeconds > 1800 {
		return fmt.Errorf("工具超时需在 10–1800 秒之间（当前 %d）", s.ToolTimeoutSeconds)
	}
	if s.MaxSubagentConcurrency < 1 || s.MaxSubagentConcurrency > 16 {
		return fmt.Errorf("子智能体并发度需在 1–16 之间（当前 %d）", s.MaxSubagentConcurrency)
	}
	if s.MaxTokensPerTurn < 1_000 || s.MaxTokensPerTurn > 50_000_000 {
		return fmt.Errorf("单轮 token 上限需在 1000–50000000 之间（当前 %d）", s.MaxTokensPerTurn)
	}
	if s.MaxCostUSD < 0 || s.MaxCostUSD > 1000 {
		return fmt.Errorf("单轮成本上限需在 0–1000 美元之间（当前 %.2f）", s.MaxCostUSD)
	}
	if s.Temperature < -1 || s.Temperature > 2 {
		return fmt.Errorf("温度需在 -1–2 之间（当前 %.2f）", s.Temperature)
	}
	return nil
}
