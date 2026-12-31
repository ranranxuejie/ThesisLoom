package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/attach"
	"thesisloom/internal/ctxeng"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
	"thesisloom/internal/rag"
	"thesisloom/internal/standards"
)

// context.go —— 压力式上下文工程（对齐 DSH 的 dsh-compaction-basic 语义）。
//
//	threshold = floor(min(W×ratio, W − O − B))
//	retain    = floor((W − O) × retainRatio)
//
// 顺序与 DSH 一致：压力超阈值 → 先做零成本裁剪（长工具结果 head/tail 截断）→ 重估
// → 仍超才调 LLM 摘要（重试 1 次，失败回退确定性摘要，绝不阻塞本轮）。

const (
	defaultWindowTokens  = 1000000
	defaultOutputReserve = 8192
	headroomCap          = 65536
	pruneThresholdChars  = 8192
	pruneHeadChars       = 4096
	pruneTailChars       = 1024
	maxPromptLogMessages = 8
)

// ContextPolicy 是单个模式下的上下文压力策略。
type ContextPolicy struct {
	WindowTokens      int
	OutputReserve     int
	HeadroomTokens    int
	ThresholdRatio    float64
	RetainRatio       float64
	CompactionRetries int
}

func (p ContextPolicy) threshold() int {
	byRatio := int(float64(p.WindowTokens) * p.ThresholdRatio)
	byRoom := p.WindowTokens - p.OutputReserve - p.HeadroomTokens
	t := byRatio
	if byRoom < t {
		t = byRoom
	}
	if t < 2048 {
		t = 2048
	}
	return t
}

func (p ContextPolicy) retain() int {
	r := int(float64(p.WindowTokens-p.OutputReserve) * p.RetainRatio)
	if r < 512 {
		r = 512
	}
	return r
}

// contextPolicyFor 按全局设置给出策略；项目 inputs.json 里显式写的窗口仍可覆盖。
// 默认窗口 1,000,000 tokens（长文写作的真实需求），可在设置页手动调整。
func contextPolicyFor(mode PaperMode, slug string, state ContextMetrics) ContextPolicy {
	settings := appcfg.Load()
	w := settings.ContextWindowTokens
	o := settings.MaxOutputTokens
	if w <= 0 {
		w = defaultWindowTokens
	}
	if o <= 0 {
		o = defaultOutputReserve
	}
	// 设置页是唯一权威：ContextState 里的历史窗口值只是上一次计算的快照，
	// 若用它反向覆盖设置，用户改过的 1M 预算永远不会生效（sticky 状态问题）。
	if raw, err := paths.ReadFileText(filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), "inputs", "inputs.json")); err == nil {
		var m map[string]any
		if json.Unmarshal([]byte(raw), &m) == nil {
			// 项目 inputs.json 里显式写的窗口仍优先（兼容旧项目与单项目特调）
			if v := toIntAny(m["context_window"]); v >= 8192 {
				w = v
			}
			if v := toIntAny(m["max_output_tokens"]); v >= 1024 {
				o = v
			}
		}
	}
	b := w * 7 / 100
	if b > headroomCap {
		b = headroomCap
	}
	ratio := settings.CompactionRatio
	if ratio <= 0.2 || ratio > 0.98 {
		ratio = 0.80
	}
	switch mode {
	case ModeDrafting:
		if ratio > 0.75 {
			ratio = 0.75
		}
	case ModeRevision:
		if ratio > 0.70 {
			ratio = 0.70
		}
	case ModePolish:
		if ratio > 0.72 {
			ratio = 0.72
		}
	}
	retain := settings.RetainRatio
	if retain <= 0.05 || retain > 0.6 {
		retain = 0.16
	}
	return ContextPolicy{
		WindowTokens: w, OutputReserve: o, HeadroomTokens: b,
		ThresholdRatio: ratio, RetainRatio: retain, CompactionRetries: 1,
	}
}

func toIntAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		var out int
		_, _ = fmt.Sscanf(strings.TrimSpace(n), "%d", &out)
		return out
	}
	return 0
}

// RefreshContextDisplay 用当前全局设置重算展示用的上下文预算，
// 让设置页改完窗口后状态栏/面板立刻反映，而不是等下一轮。
func RefreshContextDisplay(bb *Blackboard, slug string) {
	if bb == nil {
		return
	}
	p := contextPolicyFor(bb.Mode, slug, ContextMetrics{})
	th := p.threshold()
	bb.ContextState.WindowTokens = p.WindowTokens
	bb.ContextState.OutputReserve = p.OutputReserve
	bb.ContextState.HeadroomTokens = p.HeadroomTokens
	bb.ContextState.BudgetTokens = th
	bb.ContextState.ThresholdTokens = th
	bb.ContextState.RetainTokens = p.retain()
	bb.ContextState.UtilizationPct = roundPct(bb.ContextState.EstimatedTokens, th)
	bb.ContextState.PressurePct = roundPct(bb.ContextState.EstimatedTokens, th)
}

// pruneToolResults 零成本裁剪：把较早的超长工具结果换成 head+tail 预览。
func pruneToolResults(msgs []map[string]any, keepRecent int) (int, []map[string]any) {
	toolIdx := make([]int, 0, 8)
	for i, m := range msgs {
		if asStrLocal(m["role"]) == "tool" {
			toolIdx = append(toolIdx, i)
		}
	}
	if len(toolIdx) <= keepRecent {
		return 0, msgs
	}
	pruned := 0
	for _, idx := range toolIdx[:len(toolIdx)-keepRecent] {
		content := asStrLocal(msgs[idx]["content"])
		if len([]rune(content)) <= pruneThresholdChars {
			continue
		}
		r := []rune(content)
		head := string(r[:pruneHeadChars])
		tail := string(r[len(r)-pruneTailChars:])
		msgs[idx] = map[string]any{
			"role": "tool", "tool_call_id": msgs[idx]["tool_call_id"], "name": msgs[idx]["name"],
			"content": fmt.Sprintf("%s\n\n[... tool result middle pruned (%d chars total) ...]\n\n%s", head, len(r), tail),
		}
		pruned++
	}
	return pruned, msgs
}

func asStrLocal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// estimateMessages 用 CJK 感知的估算器（优于 DSH 的 4 字符/token）。
func estimateMessages(msgs []map[string]any) int {
	total := 0
	for _, m := range msgs {
		total += rag.EstimateTokens(asStrLocal(m["content"])) + 4
		if tc, ok := m["tool_calls"]; ok && tc != nil {
			if b, err := json.Marshal(tc); err == nil {
				total += rag.EstimateTokens(string(b))
			}
		}
	}
	return total
}

// applyContextPressure 在每次模型调用前运行：裁剪 → 重估 → 必要时压缩。
func (m *Manager) applyContextPressure(
	ctx context.Context,
	slug string,
	msgs []map[string]any,
	ledger *ctxeng.ConstraintLedger,
	policy ContextPolicy,
	baseReq llm.CallRequest,
	workerModel string,
	metrics *ContextMetrics,
) []map[string]any {
	threshold := policy.threshold()
	estimated := estimateMessages(msgs)
	if estimated < threshold {
		metrics.EstimatedTokens = estimated
		metrics.ThresholdTokens = threshold
		metrics.PressurePct = roundPct(estimated, threshold)
		return msgs
	}

	// 1) 零成本裁剪
	keepRecentTools := 2
	if pruned, next := pruneToolResults(msgs, keepRecentTools); pruned > 0 {
		msgs = next
		metrics.PrunedToolResults += pruned
		estimated = estimateMessages(msgs)
		m.Events.Publish(events.Event{
			Project: slug, Type: "compaction", Agent: "ContextPruner",
			Message: fmt.Sprintf("零成本裁剪 %d 条工具结果：%d → %d tokens", pruned, threshold, estimated),
			Data: map[string]any{
				"stage": "prune", "pruned": pruned,
				"before_tokens": estimated + pruned*pruneThresholdChars/2, "after_tokens": estimated,
			},
		})
		if estimated < threshold {
			metrics.EstimatedTokens = estimated
			metrics.ThresholdTokens = threshold
			metrics.PressurePct = roundPct(estimated, threshold)
			return msgs
		}
	}

	// 2) 仍超阈值 → 摘要压缩（保留尾部逐字）
	keepRecent := 6
	compactor := ctxeng.NewContextCompactor(threshold, 0.99, keepRecent, m.llmSummarizer(ctx, slug, baseReq, workerModel))
	compacted, report := compactor.Compact(msgs, ledger, true)
	if ok, _ := report["compacted"].(bool); ok {
		msgs = compacted
		metrics.CompactionCount++
		metrics.LastCompactedAt = nowISO()
		if saved, ok := report["saved_tokens"].(int); ok {
			metrics.SavedTokens += saved
		}
		if s, ok := report["summary"].(string); ok && strings.TrimSpace(s) != "" {
			metrics.CompactedSummary = s
		}
		backfilled, _ := report["backfilled"].([]string)
		m.Events.Publish(events.Event{
			Project: slug, Type: "compaction", Agent: "ContextCompactor",
			Message: fmt.Sprintf("上下文压缩：%v → %v tokens（回填 %d 个实体）",
				report["before_tokens"], report["after_tokens"], len(backfilled)),
			Data: map[string]any{
				"stage":         "compact",
				"before_tokens": report["before_tokens"], "after_tokens": report["after_tokens"],
				"saved_tokens": report["saved_tokens"], "backfilled": backfilled,
				"summary": metrics.CompactedSummary,
			},
		})
		// 压缩后下一轮必须重建系统头（等价 DSH 的 head 重建）
		m.bumpPromptEpoch(slug)
		metrics.PromptRebuilds++
	}
	estimated = estimateMessages(msgs)
	metrics.EstimatedTokens = estimated
	metrics.ThresholdTokens = threshold
	metrics.RetainTokens = policy.retain()
	metrics.PressurePct = roundPct(estimated, threshold)
	return msgs
}

func roundPct(v, total int) float64 {
	if total <= 0 {
		return 0
	}
	p := float64(v) / float64(total) * 100
	return float64(int(p*10+0.5)) / 10
}

type assembledContext struct {
	Messages []map[string]any
	Metrics  ContextMetrics
	Ledger   *ctxeng.ConstraintLedger
	Evidence []rag.RetrievalHit
	TraceID  string
	Policy   ContextPolicy
	Assembly promptAssembly
}

func firstRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}

// prepareLedger 增量摄取约束并持久化，返回最新的约束台账。
func (m *Manager) prepareLedger(slug string, bb *Blackboard, eff profile.WritingProfile, userText string) *ctxeng.ConstraintLedger {
	ledger := bb.ConstraintLedger
	if ledger == nil {
		ledger = ctxeng.NewConstraintLedger()
	}
	ledger.IngestTextConstraints(CombinedGroundTruthMaterials(slug, bb, 120000))
	for _, rule := range eff.CustomRules {
		ledger.AddNegativeConstraint(rule)
	}
	ledger.IngestTextConstraints(userText)
	if strings.TrimSpace(bb.Title) != "" {
		ledger.CoreThesis = strings.TrimSpace(bb.Title)
	}
	anchors := make([]string, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		anchors = append(anchors, s.ID+": "+s.Title)
	}
	ledger.OutlineAnchors = anchors
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		if s.Status == "drafted" || s.Status == "revised" {
			ledger.UpdateSectionSummary(s.ID, firstRunes(s.Content, 220))
		}
	}
	_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.ConstraintLedger = ledger
		return nil
	})
	return ledger
}

// llmSummarizer 用 executor（worker）模型做轨迹压缩；失败时压缩器自动回退到确定性摘要。
func (m *Manager) llmSummarizer(ctx context.Context, slug string, baseReq llm.CallRequest, workerModel string) func(string) (string, error) {
	model := strings.TrimSpace(workerModel)
	if model == "" {
		model = baseReq.Model
	}
	return func(middleText string) (string, error) {
		req := baseReq
		req.Model = model
		req.SystemInput = "You are performing a CONTEXT CHECKPOINT COMPACTION for an academic-writing agent. Preserve: progress, decisions, user constraints, terminology, citation ids, open TODOs and unresolved questions. Output a compact bullet list (<=200 words), no preamble, no tool calls."
		req.UserInput = firstRunes(middleText, 12000)
		req.MaxCompletionTokens = 600
		// 压缩摘要是「本轮不阻塞」的辅助调用：超时与重试跟随全局设置，但各自有上限，
		// 避免把用户的一轮对话拖死在摘要上。
		s := LoadSettings()
		req.Timeout = time.Duration(s.LLMTimeoutSeconds) * time.Second
		if req.Timeout <= 0 || req.Timeout > 120*time.Second {
			req.Timeout = 60 * time.Second
		}
		req.MaxRetries = s.MaxLLMRetries
		if req.MaxRetries > 1 {
			req.MaxRetries = 1
		}
		req.Node = "context_compactor"
		resp, err := llm.CallLLM(ctx, req)
		if err != nil {
			return "", err
		}
		m.recordModelUsage(slug, resp.Model, ModelRoleExecutor, resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
		return strings.TrimSpace(resp.Content), nil
	}
}

// buildLeadContext 组装本轮上下文：分节提示（增量）+ 历史 + 压力策略。
func (m *Manager) buildLeadContext(
	ctx context.Context,
	slug string,
	bb *Blackboard,
	eff profile.WritingProfile,
	userText, modeGuide, workerModel string,
	baseReq llm.CallRequest,
) assembledContext {
	policy := contextPolicyFor(bb.Mode, slug, bb.ContextState)
	ledger := m.prepareLedger(slug, bb, eff, userText)

	settings := appcfg.Load()
	evidence := m.retrieveEvidence(slug, bb, userText, 5)
	memoryBlock := renderLongTermMemory()
	projectMemory := m.renderProjectMemory(slug)
	episodicBlock := renderEpisodicBlock(bb, userText, settings.EpisodicInjectTopN)
	attStore := attach.NewStore(slug)
	activeAttIDs := bb.ActiveAttachments
	if len(activeAttIDs) == 0 && len(bb.MutedAttachments) == 0 {
		for _, a := range attStore.List() {
			if a.Status == "ready" || a.Status == "partial" || a.HasText() {
				activeAttIDs = append(activeAttIDs, a.ID)
			}
		}
	}
	attBudget := settings.AttachmentTokens
	if attBudget < 32000 {
		attBudget = 32000
	}
	attBlock, _ := attStore.ContextBlock(activeAttIDs, userText, attBudget)
	standardCategories := standardCategoriesForText(bb.Mode, userText)
	standardsBlock, _ := standards.NewStore().RenderPromptBlockForCategories(settings.StandardsTokens, standardCategories...)

	secs := m.buildPromptSections(bb, eff, bb.Mode, ledger, memoryBlock, projectMemory, episodicBlock, attBlock, standardsBlock, evidence, leadToolNames())
	rebuild := bb.PromptCommit == nil || len(bb.PromptCommit.Sections) == 0 || len(bb.PromptLog) > maxPromptLogMessages
	assembly := m.assemblePrompt(slug, bb, secs, rebuild)

	// 系统消息：重建则替换为单条全量，否则只追加变化段（DSH 增量语义）
	promptLog := bb.PromptLog
	if assembly.Rebuilt {
		promptLog = []ChatMessage{{
			ID: shortID("sys"), Role: "system", Content: assembly.Full, Timestamp: nowISO(),
		}}
	} else if strings.TrimSpace(assembly.Delta) != "" {
		promptLog = append(promptLog, ChatMessage{
			ID: shortID("sys"), Role: "system", Content: assembly.Delta, Timestamp: nowISO(),
		})
	}

	msgs := make([]map[string]any, 0, len(promptLog)+len(bb.ChatHistory)+2)
	for _, sm := range promptLog {
		msgs = append(msgs, map[string]any{"role": "system", "content": sm.Content})
	}
	hist := bb.ChatHistory
	if len(hist) > 80 {
		hist = hist[len(hist)-80:]
	}
	for _, h := range hist {
		role := h.Role
		if role != "user" && role != "assistant" {
			continue
		}
		msgs = append(msgs, map[string]any{"role": role, "content": h.Content})
	}

	metrics := bb.ContextState
	metrics.BudgetTokens = policy.threshold()
	metrics.WindowTokens = policy.WindowTokens
	metrics.OutputReserve = policy.OutputReserve
	metrics.HeadroomTokens = policy.HeadroomTokens
	metrics.ThresholdTokens = policy.threshold()
	metrics.RetainTokens = policy.retain()
	metrics.PinnedTokens = rag.EstimateTokens(ledger.RenderPinnedBlock())
	metrics.IndexedChunks = m.indexedChunkCount(slug, bb)
	metrics.OffloadedArtifacts = len(bb.SectionHandles)
	metrics.MemoryRules = len(longTermStore().ListRules(""))
	metrics.RetrievedChunks = len(evidence)
	metrics.HandoffCount = len(bb.Handoffs)
	metrics.PromptDeltaSections = len(assembly.Changed)
	if assembly.Rebuilt {
		metrics.PromptRebuilds++
	}

	// 首次压力检查（此后每步都会再检查）
	msgs = m.applyContextPressure(ctx, slug, msgs, ledger, policy, baseReq, workerModel, &metrics)
	metrics.EstimatedTokens = estimateMessages(msgs)
	metrics.UtilizationPct = roundPct(metrics.EstimatedTokens, metrics.BudgetTokens)
	m.saveContextState(slug, metrics)

	// 持久化系统消息日志，供下一轮增量
	_, _ = m.WithBlackboard(slug, func(cb *Blackboard) error {
		cb.PromptLog = promptLog
		return nil
	})

	return assembledContext{
		Messages: msgs, Metrics: metrics, Ledger: ledger,
		Evidence: evidence, Policy: policy, Assembly: assembly,
	}
}

// offloadCompletedSections 把已定稿且较长的章节外置为 artifact 句柄。
func (m *Manager) offloadCompletedSections(slug string, bb *Blackboard) []map[string]any {
	if bb == nil {
		return nil
	}
	root := m.projectRoot(slug)
	off := ctxeng.NewArtifactOffloader(root)
	off.LoadHandles(bb.SectionHandles)
	handles := make([]map[string]any, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		content := strings.TrimSpace(s.Content)
		if content == "" {
			continue
		}
		if s.Status != "drafted" && s.Status != "revised" {
			continue
		}
		if len([]rune(content)) < 1200 {
			// 若章节被删改缩短至 <1200 字，覆盖写入最新文本而不是保留过期旧盘缓存
			if _, ok := off.GetHandle(s.ID); ok {
				h := off.OffloadSection(s.ID, s.Title, content)
				handles = append(handles, handleToMap(h))
			}
			continue
		}
		h := off.OffloadSection(s.ID, s.Title, content)
		handles = append(handles, handleToMap(h))
	}
	_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.SectionHandles = handles
		return nil
	})
	return handles
}

func handleToMap(h ctxeng.SectionHandle) map[string]any {
	return map[string]any{
		"section_id":    h.SectionID,
		"title":         h.Title,
		"summary_200":   h.Summary200,
		"key_symbols":   h.KeySymbols,
		"line_count":    h.LineCount,
		"char_count":    h.CharCount,
		"artifact_path": h.ArtifactPath,
	}
}

// readOffloadedSection 读取章节正文（以最新 Blackboard 为唯一事实来源，杜绝读到过期磁盘缓存）。
func (m *Manager) readOffloadedSection(slug, sectionID string, lineStart, lineEnd int) (string, bool) {
	var txt string
	var ok bool
	if bb, err := LoadBlackboard(slug); err == nil && bb != nil {
		for _, s := range bb.Sections {
			if s.ID == sectionID && strings.TrimSpace(s.Content) != "" {
				txt, ok = s.Content, true
				break
			}
		}
	}
	if !ok {
		root := m.projectRoot(slug)
		off := ctxeng.NewArtifactOffloader(root)
		txt, ok = off.ReadSection(sectionID)
		if !ok {
			return "", false
		}
	}
	if lineStart <= 0 && lineEnd <= 0 {
		return txt, true
	}
	lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")
	start := lineStart - 1
	if start < 0 {
		start = 0
	}
	end := lineEnd
	if end <= 0 || end > len(lines) {
		end = len(lines)
	}
	if start >= len(lines) {
		return "", false
	}
	return strings.Join(lines[start:end], "\n"), true
}

// renderHandlesBlock 把句柄渲染成提示词片段。
func renderHandlesBlock(handles []map[string]any) string {
	if len(handles) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Offloaded_Section_Handles>\n")
	for _, h := range handles {
		sb.WriteString(fmt.Sprintf("- section_id=%v | %v | %v 字\n  summary: %v\n  key_symbols: %v\n  read_hint: call read_draft_section(section_id=%q)\n",
			h["section_id"], h["title"], h["char_count"], h["summary_200"], h["key_symbols"], h["section_id"]))
	}
	sb.WriteString("</Offloaded_Section_Handles>")
	return sb.String()
}
