// Package appcfg 保存全局应用设置（超参数 / 上下文预算 / 外观），
// 与「模型接入」分开：模型配置属于项目级 inputs.json 与 profile，
// 这里只放与具体模型无关、可被所有项目共享的运行参数。
package appcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/paths"
)

const settingsFileName = "settings.json"

// Settings 是全局运行参数。所有字段都有安全默认值，
// 读取时用「默认值 + 文件覆盖」的方式合并，因此旧文件缺字段不会出问题。
type Settings struct {
	// 上下文
	ContextWindowTokens int     `json:"context_window_tokens"` // 默认 1,000,000
	MaxOutputTokens     int     `json:"max_output_tokens"`     // 单次补全上限
	CompactionRatio     float64 `json:"compaction_ratio"`      // 触发压缩的水位
	RetainTurns         int     `json:"retain_turns"`          // 压缩后保留的最近消息数
	AttachmentTokens    int     `json:"attachment_tokens"`     // 单轮附件注入预算
	StandardsTokens     int     `json:"standards_tokens"`      // 写作规范注入预算

	// 运行与重试
	MaxAgentSteps  int     `json:"max_agent_steps"`      // 单轮工具循环步数上限
	MaxToolRetries int     `json:"max_tool_retries"`     // 单个工具最多重试次数
	MaxLLMRetries  int     `json:"max_llm_retries"`      // 模型调用最多重试次数
	MaxWallTimeSec float64 `json:"max_wall_time_sec"`    // 单轮墙钟上限
	MaxRunCostUSD  float64 `json:"max_run_cost_usd"`     // 单轮成本上限
	MaxRunTokens   int     `json:"max_run_tokens"`       // 单轮 token 上限
	Concurrency    int     `json:"concurrency"`          // 并行写作并发度
	Temperature    float64 `json:"temperature"`          // 采样温度，-1 表示不发送
	ThinkingDepth  string  `json:"thinking_depth"`       // 思考深度：off | low | medium | high | max
	RequestTimeout int     `json:"request_timeout"`      // 单次模型调用超时（秒）
	ToolTimeout    int     `json:"tool_timeout_seconds"` // 单个工具执行超时（秒）
	RetainRatio    float64 `json:"retain_ratio"`         // 压缩后逐字保留的比例
	// ConsistencyGuard enables the deterministic canonical-fact ledger,
	// post-draft numeric audit, and bounded repair pass. It is opt-in because
	// the repair pass may add model calls and wall-clock time.
	ConsistencyGuard bool `json:"consistency_guard"`

	// 外观
	FontScale float64 `json:"font_scale"` // 0.8 ~ 1.6，界面缩放
	Theme     string  `json:"theme"`      // mono-light | mono-dark

	// 记忆
	AutoRemember       bool `json:"auto_remember"`         // 用户说「记住」时自动写入
	MemoryInjectLimit  int  `json:"memory_inject_limit"`   // 单轮注入的记忆条数
	EpisodicInjectTopN int  `json:"episodic_inject_top_n"` // 单轮注入的情景记忆条数

	UpdatedAt string `json:"updated_at,omitempty"`
}

// Default 返回安全默认值。上下文窗口默认 1M，单次输出上限 64K，满足现代大模型长上下文与多轮深度规划需求。
func Default() Settings {
	return Settings{
		ContextWindowTokens: 1_000_000,
		MaxOutputTokens:     65_536,
		CompactionRatio:     0.78,
		RetainTurns:         12,
		AttachmentTokens:    120_000,
		StandardsTokens:     32_000,

		MaxAgentSteps:  64,
		MaxToolRetries: 3,
		MaxLLMRetries:  3,
		MaxWallTimeSec: 3600,
		MaxRunCostUSD:  50,
		MaxRunTokens:   4_000_000,
		Concurrency:    4,
		Temperature:    0.3,
		ThinkingDepth:  "medium",
		RequestTimeout: 300,
		ToolTimeout:    180,
		RetainRatio:    0.20,

		FontScale: 1.05,
		Theme:     "mono-dark",

		AutoRemember:       true,
		MemoryInjectLimit:  24,
		EpisodicInjectTopN: 6,
	}
}

// Normalize 把越界值收敛到可用范围，避免手改文件导致运行时异常。
func (s *Settings) Normalize() {
	d := Default()
	if s.ContextWindowTokens < 8000 {
		s.ContextWindowTokens = d.ContextWindowTokens
	}
	if s.MaxOutputTokens < 256 {
		s.MaxOutputTokens = d.MaxOutputTokens
	}
	if s.MaxOutputTokens > 1_000_000 {
		s.MaxOutputTokens = 1_000_000
	}
	if s.CompactionRatio <= 0.2 || s.CompactionRatio > 0.98 {
		s.CompactionRatio = d.CompactionRatio
	}
	if s.RetainTurns < 2 {
		s.RetainTurns = d.RetainTurns
	}
	if s.AttachmentTokens < 500 {
		s.AttachmentTokens = d.AttachmentTokens
	}
	if s.StandardsTokens < 500 {
		s.StandardsTokens = d.StandardsTokens
	}
	if s.MaxAgentSteps < 1 {
		s.MaxAgentSteps = d.MaxAgentSteps
	}
	if s.MaxAgentSteps > 200 {
		s.MaxAgentSteps = 200
	}
	if s.MaxToolRetries < 0 {
		s.MaxToolRetries = 0
	}
	if s.MaxToolRetries > 5 {
		s.MaxToolRetries = 5
	}
	if s.MaxLLMRetries < 0 {
		s.MaxLLMRetries = 0
	}
	if s.MaxLLMRetries > 5 {
		s.MaxLLMRetries = 5
	}
	if s.MaxWallTimeSec < 30 {
		s.MaxWallTimeSec = d.MaxWallTimeSec
	}
	if s.MaxRunCostUSD <= 0 {
		s.MaxRunCostUSD = d.MaxRunCostUSD
	}
	if s.MaxRunTokens < 1000 {
		s.MaxRunTokens = d.MaxRunTokens
	}
	if s.Concurrency < 1 {
		s.Concurrency = d.Concurrency
	}
	if s.Concurrency > 16 {
		s.Concurrency = 16
	}
	if s.Temperature < -1 {
		s.Temperature = d.Temperature
	}
	if s.Temperature > 2 {
		s.Temperature = 2
	}
	switch strings.ToLower(strings.TrimSpace(s.ThinkingDepth)) {
	case "off", "low", "medium", "high", "max":
		s.ThinkingDepth = strings.ToLower(strings.TrimSpace(s.ThinkingDepth))
	default:
		s.ThinkingDepth = d.ThinkingDepth
	}
	if s.RequestTimeout < 10 {
		s.RequestTimeout = d.RequestTimeout
	}
	if s.RequestTimeout > 1800 {
		s.RequestTimeout = 1800
	}
	if s.ToolTimeout < 10 {
		s.ToolTimeout = d.ToolTimeout
	}
	if s.ToolTimeout > 1800 {
		s.ToolTimeout = 1800
	}
	if s.RetainRatio <= 0.05 || s.RetainRatio > 0.6 {
		s.RetainRatio = d.RetainRatio
	}
	if s.FontScale < 0.8 {
		s.FontScale = 0.8
	}
	if s.FontScale > 1.8 {
		s.FontScale = 1.8
	}
	if s.Theme != "mono-dark" && s.Theme != "mono-light" {
		s.Theme = d.Theme
	}
	if s.MemoryInjectLimit < 1 {
		s.MemoryInjectLimit = d.MemoryInjectLimit
	}
	if s.EpisodicInjectTopN < 0 {
		s.EpisodicInjectTopN = d.EpisodicInjectTopN
	}
}

var (
	mu     sync.RWMutex
	cached *Settings
)

// Path 返回设置文件路径（工作区根目录）。
func Path() string {
	return filepath.Join(paths.WorkspaceRoot(), settingsFileName)
}

// Load 读取设置；文件不存在或损坏时返回默认值。
func Load() Settings {
	mu.RLock()
	if cached != nil {
		s := *cached
		mu.RUnlock()
		return s
	}
	mu.RUnlock()

	s := Default()
	if raw, err := os.ReadFile(Path()); err == nil {
		_ = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &s)
	}
	s.Normalize()
	mu.Lock()
	cached = &s
	mu.Unlock()
	return s
}

// Save 合并写入（只覆盖传入的非零字段由调用方保证）。
func Save(s Settings) error {
	s.Normalize()
	s.UpdatedAt = nowISO()
	// 保留文件里不属于本结构的键（其它模块/旧版本写入的外观、记忆等设置），
	// 避免一次保存把别人的配置抹掉。
	merged := map[string]any{}
	if raw, err := os.ReadFile(Path()); err == nil {
		_ = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &merged)
	}
	own, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var ownMap map[string]any
	if err := json.Unmarshal(own, &ownMap); err != nil {
		return err
	}
	for k, v := range ownMap {
		merged[k] = v
	}
	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(Path()), 0o755); err != nil {
		return err
	}
	// 设置文件含密钥相关运行参数，按 0600 原子写（tmp + rename）。
	tmp := Path() + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, Path()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	mu.Lock()
	cached = &s
	mu.Unlock()
	return nil
}

// Invalidate 清空缓存，供测试或外部改动后重读。
func Invalidate() {
	mu.Lock()
	cached = nil
	mu.Unlock()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}
