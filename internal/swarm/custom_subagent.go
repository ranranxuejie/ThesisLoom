package swarm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/llm"
)

// RunCustomSubagent 允许 LeadArchitect 按任务需要动态规划并派发任意特定角色的子智能体，
// 而不受固定预设角色限制（例如：公式推导核验员、代码-数学对齐专家、跨文献对比分析师、学术文体润色师等）。
func (m *Manager) RunCustomSubagent(
	ctx context.Context,
	slug, role, systemPrompt, task string,
	attIDs []string,
	maxOutTokens int,
	baseReq llm.CallRequest,
	workerModel string,
) (string, error) {
	role = strings.TrimSpace(role)
	if role == "" {
		role = "SpecialistAgent"
	}
	saID := "sa_custom_" + shortID("ag")
	m.startSubagent(slug, saID, role, "CustomSpecialist", clipText(task, 90))
	m.appendSubagentTurn(slug, saID, "architect", "请以「"+role+"」身份完成以下任务：\n\n"+task)
	m.Events.Publish(events.Event{
		Project: slug, Type: "subagent_started", Agent: role,
		Message: fmt.Sprintf("动态派发子智能体 [%s]：%s", role, clipText(task, 80)),
		Data:    map[string]any{"subagent_id": saID, "role": role},
	})

	settings := LoadSettings()
	if maxOutTokens <= 0 {
		maxOutTokens = settings.MaxOutputTokens
	}
	if maxOutTokens > settings.MaxOutputTokens {
		maxOutTokens = settings.MaxOutputTokens
	}

	// 大胆利用上下文窗口，自动带入相关附件（未显式指定时默认带全部可用附件）
	attCtx := m.renderAttachmentContext(slug, attIDs, 48000)
	var userMsg strings.Builder
	userMsg.WriteString(task)
	if attCtx != "" {
		userMsg.WriteString("\n\n---\n## 项目参考附件与源码/实验材料\n")
		userMsg.WriteString(attCtx)
	}

	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = fmt.Sprintf("你是被动态派发的科研专家子智能体「%s」。请严格基于提供的源码、实验数据与文献，交付结构化、高密度、可直接落盘的专业分析或稿件。", role)
	}

	req := baseReq
	req.Model = firstNonEmptyStr(workerModel, baseReq.Model)
	req.Messages = []map[string]any{
		{"role": "system", "content": systemPrompt},
		{"role": "user", "content": userMsg.String()},
	}
	req.MaxCompletionTokens = maxOutTokens
	req.Timeout = time.Duration(settings.LLMTimeoutSeconds) * time.Second
	req.MaxRetries = settings.MaxLLMRetries
	req.Node = "custom_subagent_" + role

	llmStart := time.Now()
	resp, err := llm.CallLLM(ctx, req)
	llmElapsed := time.Since(llmStart).Seconds()
	if err != nil {
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+err.Error())
		m.finishSubagent(slug, saID, "failed", clipText(err.Error(), 90))
		return "", err
	}

	m.recordModelUsage(slug, resp.Model, ModelRoleExecutor, resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
	if resp.Usage.OutputTokens > 0 && llmElapsed > 0.05 {
		tps := float64(resp.Usage.OutputTokens) / llmElapsed
		m.bumpHarness(slug, func(h *HarnessStats) {
			h.LastLLMThroughput = float64(int(tps*10+0.5)) / 10.0
			h.LastLLMOutputToks = resp.Usage.OutputTokens
		})
	}
	answer := strings.TrimSpace(resp.Content)
	m.appendSubagentTurn(slug, saID, "subagent", answer)
	m.finishSubagent(slug, saID, "done", fmt.Sprintf("完成（输出 %d tok）", resp.Usage.OutputTokens))
	m.Events.Publish(events.Event{
		Project: slug, Type: "subagent_done", Agent: role,
		Message: fmt.Sprintf("子智能体 [%s] 完成交付（%d tokens）", role, resp.Usage.OutputTokens),
		Data:    map[string]any{"subagent_id": saID, "role": role, "tokens": resp.Usage.OutputTokens},
	})
	return strings.TrimSpace(resp.Content), nil
}
