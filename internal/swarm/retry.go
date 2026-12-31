package swarm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/events"
)

// retry.go —— 重试策略。
// 原则：LLM 调用重试在 internal/llm 内完成（指数退避 + fallback），这里只负责
// 把重试过程上报；工具调用只对「只读 / 幂等」工具重试，写类工具绝不重试。

// maxToolRetries 读取全局设置里的工具重试次数（v3.3：设置页可调，0–5）。
func maxToolRetries() int {
	n := LoadSettings().MaxToolRetries
	if n < 0 {
		n = 0
	}
	if n > 5 {
		n = 5
	}
	return n
}

// withToolTimeout 给「一次工具执行」套上超时上下文（settings.tool_timeout_seconds）。
func withToolTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return withToolTimeoutFor(ctx, "")
}

// withToolTimeoutFor 对多步子代理编排工具（write_paper/draft_sections/run_peer_review/run_deep_research）
// 放宽超时窗口（至少 900s），避免写满 5–9 节论文中途被短单步超时 180s 静默截断。
func withToolTimeoutFor(ctx context.Context, toolName string) (context.Context, context.CancelFunc) {
	sec := LoadSettings().ToolTimeoutSeconds
	if sec <= 0 {
		return ctx, func() {}
	}
	switch toolName {
	case "write_paper", "draft_sections", "run_peer_review", "run_deep_research", "run_model_meeting":
		if sec*4 > sec {
			sec = sec * 4
		}
		if sec < 900 {
			sec = 900
		}
	}
	return context.WithTimeout(ctx, time.Duration(sec)*time.Second)
}

// 只读或幂等工具：失败可安全重试。
var retryableLeadTools = map[string]bool{
	"query_knowledge_base":    true,
	"read_draft_section":      true,
	"audit_consistency":       true,
	"update_outline":          true,
	"save_writing_preference": true,
}

type toolRunResult struct {
	Output  string
	Retries int
	OK      bool
	ErrMsg  string
}

func toolOutputFailed(out string) (bool, string) {
	low := strings.ToLower(out)
	if strings.Contains(low, `"ok":false`) || strings.Contains(low, `"ok": false`) {
		msg := clipText(out, 180)
		return true, msg
	}
	return false, ""
}

// execToolWithRetry 执行一次工具调用，必要时按指数退避重试，并上报 retry 事件。
func (m *Manager) execToolWithRetry(ctx context.Context, slug, tool string, run func() string) toolRunResult {
	res := toolRunResult{Output: run()}
	failed, msg := toolOutputFailed(res.Output)
	res.OK = !failed
	res.ErrMsg = msg
	if res.OK || !retryableLeadTools[tool] {
		return res
	}
	for attempt := 1; attempt <= maxToolRetries(); attempt++ {
		delay := time.Duration(400*(1<<(attempt-1))) * time.Millisecond
		select {
		case <-ctx.Done():
			res.ErrMsg = ctx.Err().Error()
			return res
		case <-time.After(delay):
		}
		m.bumpHarness(slug, func(h *HarnessStats) { h.TotalRetries++ })
		m.Events.Publish(events.Event{
			Project: slug, Type: "retry", Agent: "ToolExecutor",
			Message: fmt.Sprintf("重试 %s（第 %d 次）", tool, attempt),
			Data: map[string]any{
				"scope": "tool", "tool": tool, "attempt": attempt,
				"delay_ms": delay.Milliseconds(), "error": msg,
			},
		})
		res.Retries = attempt
		res.Output = run()
		failed, msg = toolOutputFailed(res.Output)
		res.OK = !failed
		res.ErrMsg = msg
		if res.OK {
			return res
		}
	}
	return res
}

// llmRetryHook 生成 llm.CallRequest.OnRetry 回调：上报重试事件并累加护栏计数。
func (m *Manager) llmRetryHook(slug string) func(attempt int, err error, delay time.Duration) {
	return func(attempt int, err error, delay time.Duration) {
		m.bumpHarness(slug, func(h *HarnessStats) { h.TotalRetries++ })
		msg := ""
		if err != nil {
			msg = clipText(err.Error(), 160)
		}
		m.Events.Publish(events.Event{
			Project: slug, Type: "retry", Agent: "LLM",
			Message: fmt.Sprintf("模型调用重试（第 %d 次，等待 %dms）", attempt, delay.Milliseconds()),
			Data: map[string]any{
				"scope": "llm", "attempt": attempt,
				"delay_ms": delay.Milliseconds(), "error": msg,
			},
		})
	}
}
