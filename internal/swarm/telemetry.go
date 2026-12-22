package swarm

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"thesisloom/internal/events"
)

// telemetry.go —— 把「计划 / 子智能体 / 工具调用 / 上下文 / 护栏 / 情景记忆」
// 这些过程数据写进黑板并通过 SSE 推给前端。所有函数都自行加锁，禁止在
// WithBlackboard 回调内部调用，避免自锁。

func nowMillis() int64 { return time.Now().UnixMilli() }

func clipText(s string, maxRunes int) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	r := []rune(clean)
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}

func previewArgs(args map[string]any) string {
	if len(args) == 0 {
		return "{}"
	}
	b, err := json.Marshal(args)
	if err != nil {
		return clipText(fmt.Sprintf("%v", args), 120)
	}
	return clipText(string(b), 120)
}

func shortID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// ---------------------------------------------------------------- 计划

func (m *Manager) publishPlan(slug string, plan []PlanStep) {
	if plan == nil {
		plan = []PlanStep{}
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "plan_update", Agent: "LeadArchitect",
		Message: fmt.Sprintf("计划更新 %d 步", len(plan)),
		Data:    map[string]any{"plan": plan},
	})
}

// updatePlan 对计划做一次原子修改并持久化，返回修改后的快照。
func (m *Manager) updatePlan(slug string, fn func(plan []PlanStep) []PlanStep) []PlanStep {
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		next := fn(cur.Plan)
		if next == nil {
			next = []PlanStep{}
		}
		for i := range next {
			next[i].Index = i
			next[i].UpdatedAt = nowISO()
		}
		cur.Plan = next
		return nil
	})
	if err != nil || bb == nil {
		return nil
	}
	m.publishPlan(slug, bb.Plan)
	return bb.Plan
}

// startPlan 用一组步骤替换当前计划（新一轮任务开始时调用）。
func (m *Manager) startPlan(slug string, steps []PlanStep) []PlanStep {
	return m.updatePlan(slug, func(_ []PlanStep) []PlanStep {
		out := make([]PlanStep, 0, len(steps))
		for i, s := range steps {
			if s.ID == "" {
				s.ID = fmt.Sprintf("plan_%d_%d", time.Now().UnixNano(), i)
			}
			if s.Status == "" {
				s.Status = "pending"
			}
			out = append(out, s)
		}
		return out
	})
}

// addPlanStep 追加一个步骤（若同 ID 已存在则覆盖）。
func (m *Manager) addPlanStep(slug string, step PlanStep) []PlanStep {
	if step.Status == "" {
		step.Status = "pending"
	}
	return m.updatePlan(slug, func(plan []PlanStep) []PlanStep {
		for i := range plan {
			if plan[i].ID == step.ID && step.ID != "" {
				plan[i] = step
				return plan
			}
		}
		return append(plan, step)
	})
}

func (m *Manager) setPlanStatus(slug, stepID, status, detail string) []PlanStep {
	return m.updatePlan(slug, func(plan []PlanStep) []PlanStep {
		for i := range plan {
			if plan[i].ID != stepID {
				continue
			}
			plan[i].Status = status
			if detail != "" {
				plan[i].Detail = detail
			}
			return plan
		}
		return plan
	})
}

// finishOpenPlanSteps 在任务结束时收尾：running -> done/skipped，pending -> skipped。
func (m *Manager) finishOpenPlanSteps(slug, runningStatus string) []PlanStep {
	return m.updatePlan(slug, func(plan []PlanStep) []PlanStep {
		for i := range plan {
			switch plan[i].Status {
			case "running":
				plan[i].Status = runningStatus
			case "pending":
				plan[i].Status = "skipped"
			}
		}
		return plan
	})
}

// ---------------------------------------------------------------- 子智能体

func (m *Manager) upsertSubagent(slug string, sa SubagentState) SubagentState {
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Subagents {
			if cur.Subagents[i].ID == sa.ID {
				cur.Subagents[i] = sa
				return nil
			}
		}
		cur.Subagents = append(cur.Subagents, sa)
		if len(cur.Subagents) > 24 {
			cur.Subagents = cur.Subagents[len(cur.Subagents)-24:]
		}
		return nil
	})
	if err == nil && bb != nil {
		m.Events.Publish(events.Event{
			Project: slug, Type: "subagent_update", Agent: sa.Name,
			Message: fmt.Sprintf("%s %s", sa.Name, sa.Status),
			Data:    map[string]any{"subagent": sa},
		})
	}
	return sa
}

func (m *Manager) startSubagent(slug, id, name, role, summary string) SubagentState {
	return m.upsertSubagent(slug, SubagentState{
		ID: id, Name: name, Role: role, Status: "running",
		Summary: summary, StartedAt: nowISO(),
	})
}

func (m *Manager) touchSubagent(slug, id string, mutate func(sa *SubagentState)) {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return
	}
	for i := range bb.Subagents {
		if bb.Subagents[i].ID != id {
			continue
		}
		next := bb.Subagents[i]
		mutate(&next)
		m.upsertSubagent(slug, next)
		return
	}
}

func (m *Manager) finishSubagent(slug, id, status, summary string) {
	m.touchSubagent(slug, id, func(sa *SubagentState) {
		sa.Status = status
		if summary != "" {
			sa.Summary = summary
		}
		sa.EndedAt = nowISO()
		if sa.StartedAt != "" {
			if t, err := time.Parse(time.RFC3339, sa.StartedAt); err == nil {
				sa.DurationMS = time.Since(t).Milliseconds()
			}
		}
		sa.CurrentTool = ""
	})
}

const (
	maxSubagentTurns     = 12
	maxSubagentTurnRunes = 6000
)

// appendSubagentTurn 把一次任务发起或子智能体交付写入对话记录，供前端查看。
func (m *Manager) appendSubagentTurn(slug, id, role, content string) {
	content = strings.TrimSpace(content)
	if content == "" {
		return
	}
	runes := []rune(content)
	if len(runes) > maxSubagentTurnRunes {
		content = string(runes[:maxSubagentTurnRunes]) + "…（已截断）"
	}
	m.touchSubagent(slug, id, func(sa *SubagentState) {
		sa.Turns = append(sa.Turns, SubagentTurn{Role: role, Content: content, At: nowISO()})
		if len(sa.Turns) > maxSubagentTurns {
			sa.Turns = sa.Turns[len(sa.Turns)-maxSubagentTurns:]
		}
	})
}

// ---------------------------------------------------------------- 护栏与上下文

func (m *Manager) bumpHarness(slug string, fn func(h *HarnessStats)) HarnessStats {
	var out HarnessStats
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		fn(&cur.HarnessStats)
		out = cur.HarnessStats
		return nil
	})
	if err != nil && bb != nil {
		out = bb.HarnessStats
	}
	return out
}

// 模型角色：planner 负责规划，executor 负责按精准指令执行。
const (
	ModelRolePlanner  = "planner"
	ModelRoleExecutor = "executor"
)

// recordModelUsage 按「模型 + 角色」累加 LLM 用量到黑板账本。
// 注意：本函数自己走 WithBlackboard 加锁，禁止在其它 WithBlackboard 回调内部调用（会自锁）。
func (m *Manager) recordModelUsage(slug, model, role string, inTok, outTok int, cost float64) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "unknown"
	}
	role = strings.TrimSpace(role)
	if role == "" {
		role = ModelRoleExecutor
	}
	key := model + "|" + role
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		if bb.ModelUsage == nil {
			bb.ModelUsage = make(map[string]ModelUsage)
		}
		u := bb.ModelUsage[key]
		u.Model = model
		u.Role = role
		u.Calls++
		u.InputTokens += inTok
		u.OutputTokens += outTok
		u.CostUSD = math.Round((u.CostUSD+cost)*1e6) / 1e6
		bb.ModelUsage[key] = u
		return nil
	})
}

// publishContext 推送一次上下文 + 护栏指标快照。
func (m *Manager) publishContext(slug string) {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "context_update", Agent: "ContextEngine",
		Data: map[string]any{"context": bb.ContextState, "harness": bb.HarnessStats},
	})
}

// saveContextState 持久化上下文指标。
func (m *Manager) saveContextState(slug string, ctx ContextMetrics) {
	_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.ContextState = ctx
		return nil
	})
	m.publishContext(slug)
}

// notePromptTokens 用 LLM 返回的真实 prompt tokens 更新上下文占用，
// 比启发式估算更可信（状态栏/上下文面板显示的就是这个值）。
func (m *Manager) notePromptTokens(slug string, promptTokens int) {
	if promptTokens <= 0 {
		return
	}
	_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
		budget := cur.ContextState.BudgetTokens
		if budget <= 0 {
			budget = contextPolicyFor(cur.Mode, slug, cur.ContextState).threshold()
		}
		cur.ContextState.BudgetTokens = budget
		cur.ContextState.EstimatedTokens = promptTokens
		pct := float64(promptTokens) / float64(budget) * 100
		cur.ContextState.UtilizationPct = float64(int(pct*10+0.5)) / 10
		return nil
	})
}

// ---------------------------------------------------------------- 情景记忆

func (m *Manager) appendEpisodic(slug string, entry EpisodicEntry) {
	if strings.TrimSpace(entry.Summary) == "" {
		return
	}
	if entry.ID == "" {
		entry.ID = shortID("ep")
	}
	if entry.Timestamp == "" {
		entry.Timestamp = nowISO()
	}
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.EpisodicMemory = append([]EpisodicEntry{entry}, cur.EpisodicMemory...)
		if len(cur.EpisodicMemory) > 40 {
			cur.EpisodicMemory = cur.EpisodicMemory[:40]
		}
		return nil
	})
	if err == nil && bb != nil {
		// 里程碑与人工决策同步落到项目级记忆文件（人工可读、跨会话可见）
		switch entry.Kind {
		case "milestone", "patch_accepted", "patch_rejected", "review_round":
			m.appendProjectMemory(slug, entry.Kind+"："+entry.Summary)
		}
		m.Events.Publish(events.Event{
			Project: slug, Type: "memory_updated", Agent: "MemoryStore",
			Message: "情景记忆 +1: " + clipText(entry.Summary, 60),
			Data:    map[string]any{"episodic": bb.EpisodicMemory},
		})
	}
}
