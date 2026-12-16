package swarm

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/events"
	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
)

// memory.go —— 记忆体系。
//   短期：chat_history 窗口 + 65% 水位压缩（见 context.go）
//   工作：Blackboard 黑板本身
//   长期：用户确认过的偏好 / 避坑规则（跨项目，带冲突消解）
//   情景：过去决策 + 反馈（补丁采纳/拒绝、审稿轮次、里程碑）

const memoryInjectLimit = 12

const (
	projectMemoryRelPath       = "memory/project.md"
	projectMemoryMaxRunes      = 4000
	memoryConsolidateThreshold = 40
	memoryMaxRules             = 80
)

func longTermStore() *ctxeng.LongTermMemoryStore {
	return ctxeng.NewLongTermMemoryStore("", 0.55)
}

// renderLongTermMemory 生成注入提示词的长期记忆块。
func renderLongTermMemory() string {
	return longTermStore().RenderPromptBlock(memoryInjectLimit)
}

func (m *Manager) listMemoryRules() []map[string]any {
	rules := longTermStore().ListRules("")
	if rules == nil {
		rules = []map[string]any{}
	}
	return rules
}

// ListMemoryRules 供 API 层读取长期记忆。
func (m *Manager) ListMemoryRules() []map[string]any { return m.listMemoryRules() }

// SaveMemoryRule 供 API 层写入经确认的长期记忆。
func (m *Manager) SaveMemoryRule(ruleText, category, topicKey, sourceProject string, confirmed bool) map[string]any {
	return m.saveConfirmedRule(ruleText, category, topicKey, sourceProject, confirmed)
}

// DeleteMemoryRule 供 API 层删除长期记忆。
func (m *Manager) DeleteMemoryRule(ruleID string) bool { return m.deleteRule(ruleID) }

// saveConfirmedRule 写入一条经确认的长期记忆；未确认/含猜测词的规则会被拒绝。
func (m *Manager) saveConfirmedRule(ruleText, category, topicKey, sourceProject string, confirmed bool) map[string]any {
	res := longTermStore().UpsertConfirmedRule(ruleText, category, topicKey, confirmed, "user", sourceProject)
	if ok, _ := res["ok"].(bool); ok {
		m.Events.Publish(events.Event{
			Project: sourceProject, Type: "memory_updated", Agent: "MemoryStore",
			Message: "长期记忆 +1: " + clipText(ruleText, 60),
			Data:    map[string]any{"rules": m.listMemoryRules()},
		})
	}
	return res
}

func (m *Manager) deleteRule(ruleID string) bool {
	return longTermStore().DeleteRule(ruleID)
}

// jaccardSimilarity 用于情景记忆按任务相似度召回。
func jaccardSimilarity(a, b string) float64 {
	ta := make(map[string]bool)
	for _, t := range rag.TokenizeMixed(a) {
		ta[t] = true
	}
	tb := make(map[string]bool)
	for _, t := range rag.TokenizeMixed(b) {
		tb[t] = true
	}
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for k := range ta {
		if tb[k] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// renderEpisodicBlock 选出与当前任务最相关的 topN 条情景记忆并渲染。
func renderEpisodicBlock(bb *Blackboard, query string, topN int) string {
	if bb == nil || len(bb.EpisodicMemory) == 0 || topN <= 0 {
		return ""
	}
	type scored struct {
		e EpisodicEntry
		s float64
	}
	rows := make([]scored, 0, len(bb.EpisodicMemory))
	for _, e := range bb.EpisodicMemory {
		score := jaccardSimilarity(query, e.Summary+" "+e.Feedback)
		if score == 0 {
			// 里程碑与审稿轮次即使不相似也值得保留一条
			if e.Kind == "milestone" || e.Kind == "review_round" {
				score = 0.05
			}
		}
		rows = append(rows, scored{e: e, s: score})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].s > rows[j].s })
	if len(rows) > topN {
		rows = rows[:topN]
	}
	var sb strings.Builder
	sb.WriteString("<Episodic_Memory_Relevant>\n")
	wrote := 0
	for _, r := range rows {
		if r.s <= 0 {
			continue
		}
		line := fmt.Sprintf("- [%s] %s", r.e.Kind, clipText(r.e.Summary, 120))
		if strings.TrimSpace(r.e.Feedback) != "" {
			line += "（用户反馈：" + clipText(r.e.Feedback, 100) + "）"
		}
		sb.WriteString(line + "\n")
		wrote++
	}
	sb.WriteString("</Episodic_Memory_Relevant>")
	if wrote == 0 {
		return ""
	}
	return sb.String()
}

// ---------------- 项目级记忆文件（人工可读） ----------------

func (m *Manager) projectMemoryPath(slug string) string {
	return filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), filepath.FromSlash(projectMemoryRelPath))
}

// appendProjectMemory 追加一条项目级记忆（按行去重，超长时保留最近内容）。
func (m *Manager) appendProjectMemory(slug, line string) {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(line)), " ")
	if len([]rune(cleaned)) < 4 {
		return
	}
	p := m.projectMemoryPath(slug)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	existing, _ := paths.ReadFileText(p)
	if strings.Contains(existing, cleaned) {
		return
	}
	var sb strings.Builder
	if strings.TrimSpace(existing) == "" {
		sb.WriteString("# Project Memory（项目级记忆：架构决策 / 里程碑 / 已确认术语）\n\n")
	} else {
		sb.WriteString(strings.TrimRight(existing, "\n") + "\n")
	}
	sb.WriteString(fmt.Sprintf("- %s（%s）\n", cleaned, time.Now().Format("2006-01-02")))
	content := sb.String()
	if r := []rune(content); len(r) > projectMemoryMaxRunes*2 {
		content = string(r[len(r)-projectMemoryMaxRunes*2:])
	}
	_ = os.WriteFile(p, []byte(content), 0o644)
}

// renderProjectMemory 读取项目级记忆并渲染成提示块（只取最近部分）。
func (m *Manager) renderProjectMemory(slug string) string {
	txt, err := paths.ReadFileText(m.projectMemoryPath(slug))
	if err != nil || strings.TrimSpace(txt) == "" {
		return ""
	}
	r := []rune(strings.TrimSpace(txt))
	if len(r) > projectMemoryMaxRunes {
		r = r[len(r)-projectMemoryMaxRunes:]
	}
	return "<Project_Memory>\n" + string(r) + "\n</Project_Memory>"
}

// consolidateMemory 合并长期记忆：相似规则去重（保留最新）、总量封顶。
func (m *Manager) consolidateMemory() map[string]any {
	rules := longTermStore().ListRules("")
	before := len(rules)
	if before == 0 {
		return map[string]any{"before": 0, "after": 0, "merged": 0, "removed": 0}
	}
	type row struct{ id, text, updated string }
	rows := make([]row, 0, len(rules))
	for _, r := range rules {
		rows = append(rows, row{
			id:      asStrLocal(r["rule_id"]),
			text:    asStrLocal(r["rule_text"]),
			updated: asStrLocal(r["updated_at"]),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].updated > rows[j].updated })
	kept := make([]row, 0, len(rows))
	merged := 0
	for _, r := range rows {
		dup := false
		for _, k := range kept {
			if jaccardSimilarity(k.text, r.text) >= 0.8 {
				dup = true
				break
			}
		}
		if dup {
			merged++
			continue
		}
		kept = append(kept, r)
	}
	removed := 0
	if len(kept) > memoryMaxRules {
		removed = len(kept) - memoryMaxRules
		kept = kept[:memoryMaxRules]
	}
	keepSet := make(map[string]bool, len(kept))
	for _, k := range kept {
		keepSet[k.id] = true
	}
	for _, r := range rows {
		if !keepSet[r.id] {
			longTermStore().DeleteRule(r.id)
		}
	}
	return map[string]any{"before": before, "after": len(kept), "merged": merged, "removed": removed}
}
