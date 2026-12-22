package swarm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/graph"
	"thesisloom/internal/llm"
	"thesisloom/internal/research"
)

// llmRequestStub 指向一个必然拒连的本地端口，让压缩器快速回退到确定性摘要。
func llmRequestStub() llm.CallRequest {
	return llm.CallRequest{
		Provider: "base_url", BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "stub",
	}
}

// newTestManager 在隔离的临时工作区里构造 Manager。
func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	mgr := NewManager()
	slug := "v31_demo"
	if err := os.MkdirAll(filepath.Join(os.Getenv("THESISLOOM_WORKSPACE_ROOT"), "projects", slug, "inputs"), 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	return mgr, slug
}

func TestPlanTelemetryLifecycle(t *testing.T) {
	mgr, slug := newTestManager(t)
	ch, _, cancel := mgr.Events.Subscribe(slug)
	defer cancel()

	plan := mgr.startPlan(slug, []PlanStep{
		{ID: "p1", Title: "理解需求", Status: "running"},
		{ID: "p2", Title: "撰写章节", Status: "pending"},
	})
	if len(plan) != 2 || plan[0].Index != 0 || plan[1].Index != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	mgr.addPlanStep(slug, PlanStep{ID: "p3", Title: "汇总", Status: "pending"})
	mgr.setPlanStatus(slug, "p1", "done", "ok")
	mgr.setPlanStatus(slug, "p2", "done", "")
	plan = mgr.finishOpenPlanSteps(slug, "done")

	if len(plan) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(plan))
	}
	if plan[0].Status != "done" || plan[2].Status != "skipped" {
		t.Fatalf("unexpected statuses: %+v", plan)
	}

	// 事件流里应当出现 plan_update
	sawPlanEvent := false
	for {
		select {
		case ev := <-ch:
			if ev.Type == "plan_update" {
				sawPlanEvent = true
			}
			continue
		default:
		}
		break
	}
	if !sawPlanEvent {
		t.Fatalf("expected plan_update event")
	}
}

func TestSubagentLifecycle(t *testing.T) {
	mgr, slug := newTestManager(t)
	sa := mgr.startSubagent(slug, "sa_1", "Writer:method", "SectionWriter", "撰写方法")
	if sa.Status != "running" || sa.StartedAt == "" {
		t.Fatalf("unexpected subagent: %+v", sa)
	}
	mgr.touchSubagent(slug, "sa_1", func(s *SubagentState) {
		s.CurrentTool = "llm_write"
		s.StepCount = 2
	})
	mgr.finishSubagent(slug, "sa_1", "done", "完成 1200 字")

	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	if len(bb.Subagents) != 1 {
		t.Fatalf("expected 1 subagent, got %d", len(bb.Subagents))
	}
	got := bb.Subagents[0]
	if got.Status != "done" || got.CurrentTool != "" || got.Summary != "完成 1200 字" {
		t.Fatalf("unexpected finished subagent: %+v", got)
	}
}

func TestToolRetryOnlyForIdempotentTools(t *testing.T) {
	mgr, slug := newTestManager(t)
	ctx := context.Background()

	attempts := 0
	res := mgr.execToolWithRetry(ctx, slug, "query_knowledge_base", func() string {
		attempts++
		if attempts < 3 {
			return `{"ok":false,"error":"transient"}`
		}
		return `{"ok":true,"count":2}`
	})
	if !res.OK || res.Retries != 2 || attempts != 3 {
		t.Fatalf("expected success after 2 retries, got ok=%v retries=%d attempts=%d", res.OK, res.Retries, attempts)
	}

	writeAttempts := 0
	res2 := mgr.execToolWithRetry(ctx, slug, "draft_sections", func() string {
		writeAttempts++
		return `{"ok":false,"error":"boom"}`
	})
	if res2.OK || writeAttempts != 1 {
		t.Fatalf("write tool must not retry: ok=%v attempts=%d", res2.OK, writeAttempts)
	}
	if res2.ErrMsg == "" {
		t.Fatalf("expected error message")
	}

	bb, _ := LoadBlackboard(slug)
	if bb == nil || bb.HarnessStats.TotalRetries != 2 {
		t.Fatalf("expected 2 recorded retries, got %+v", bb.HarnessStats)
	}
}

func TestContextCompactionAndMetrics(t *testing.T) {
	mgr, slug := newTestManager(t)
	// 上下文窗口现在由全局设置决定（设置页权威），测试里临时把窗口调小
	prevSettings := appcfg.Load()
	small := prevSettings
	small.ContextWindowTokens = 16384
	small.MaxOutputTokens = 512
	small.CompactionRatio = 0.75
	if err := appcfg.Save(small); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	t.Cleanup(func() { _ = appcfg.Save(prevSettings) })
	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Title = "Compaction Test Paper"
		bb.RawMaterials = "准确率 91.4%。不要编造未提供的实验设置。"
		for i := 0; i < 12; i++ {
			bb.ChatHistory = append(bb.ChatHistory, ChatMessage{
				ID:      "m" + string(rune('a'+i)),
				Role:    map[bool]string{true: "user", false: "assistant"}[i%2 == 0],
				Content: strings.Repeat("这是一段用于触发压缩的长对话内容，需要保留约束与决策。", 24),
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	bb, _ := LoadBlackboard(slug)
	asm := mgr.buildLeadContext(context.Background(), slug, bb, bb.ProfileOverride,
		"继续写方法章节", "Mode: drafting", "fast-model", llmRequestStub())

	if asm.Metrics.CompactionCount < 1 {
		t.Fatalf("expected compaction to trigger, metrics=%+v", asm.Metrics)
	}
	if asm.Metrics.SavedTokens <= 0 {
		t.Fatalf("expected saved tokens > 0, got %+v", asm.Metrics)
	}
	if asm.Metrics.ThresholdTokens <= 0 || asm.Metrics.BudgetTokens != asm.Metrics.ThresholdTokens {
		t.Fatalf("unexpected token metrics: %+v", asm.Metrics)
	}
	if asm.Metrics.PressurePct <= 0 {
		t.Fatalf("expected pressure pct > 0, got %+v", asm.Metrics)
	}
	if asm.Metrics.PinnedTokens <= 0 {
		t.Fatalf("expected pinned ledger tokens > 0")
	}
	// 系统提示必须带钉住的约束台账
	if len(asm.Messages) == 0 {
		t.Fatalf("empty messages")
	}
	sys, _ := asm.Messages[0]["content"].(string)
	if !strings.Contains(sys, "<Constraint_Ledger_Pinned>") {
		t.Fatalf("system prompt missing pinned ledger")
	}
	if !strings.Contains(sys, "不要编造未提供的实验设置") {
		t.Fatalf("system prompt missing negative constraint: %s", clipText(sys, 400))
	}

	fresh, _ := LoadBlackboard(slug)
	if fresh.ContextState.CompactionCount < 1 {
		t.Fatalf("compaction metrics not persisted")
	}
}

func TestLongTermMemoryConflictAndRejection(t *testing.T) {
	mgr, slug := newTestManager(t)

	bad := mgr.SaveMemoryRule("以后可能用中文写", "semantic_preference", "language", slug, true)
	if ok, _ := bad["ok"].(bool); ok {
		t.Fatalf("speculative rule must be rejected: %+v", bad)
	}
	unconfirmed := mgr.SaveMemoryRule("以后都用中文写作", "semantic_preference", "language", slug, false)
	if ok, _ := unconfirmed["ok"].(bool); ok {
		t.Fatalf("unconfirmed rule must be rejected")
	}

	first := mgr.SaveMemoryRule("以后都用中文写作", "semantic_preference", "language", slug, true)
	if ok, _ := first["ok"].(bool); !ok {
		t.Fatalf("first rule should be accepted: %+v", first)
	}
	// 相似规则应冲突覆盖，而不是叠加
	second := mgr.SaveMemoryRule("以后都用中文写作", "semantic_preference", "language", slug, true)
	if ok, _ := second["ok"].(bool); !ok {
		t.Fatalf("second rule should be accepted: %+v", second)
	}
	rules := mgr.ListMemoryRules()
	if len(rules) != 1 {
		t.Fatalf("expected conflict resolution to keep 1 rule, got %d", len(rules))
	}
	ruleID, _ := rules[0]["rule_id"].(string)
	if !mgr.DeleteMemoryRule(ruleID) {
		t.Fatalf("delete rule failed")
	}
	if len(mgr.ListMemoryRules()) != 0 {
		t.Fatalf("expected empty memory after delete")
	}
}

func TestRetrievalAndCitationVerification(t *testing.T) {
	mgr, slug := newTestManager(t)
	root := mgr.projectRoot(slug)
	if err := os.MkdirAll(filepath.Join(root, "inputs"), 0o755); err != nil {
		t.Fatalf("mkdir inputs: %v", err)
	}
	note := "# 实验笔记\nST-GAT 使用时空图注意力建模跨设备故障传播，在三个数据集上 F1 提升 2.1 到 4.3 个点。"
	if err := os.WriteFile(filepath.Join(root, "inputs", "notes.md"), []byte(note), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}

	card := research.PaperCard{
		CiteKey: "zhang2024stgat", Title: "Spatio-Temporal Graph Attention for IIoT",
		Authors: "Zhang et al.", Year: 2024, Venue: "IEEE TII",
		Abstract:    "We propose ST-GAT for cross-device fault propagation modeling.",
		KeyFindings: "F1 improves 2.1-4.3 points on three datasets.",
	}
	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.PaperCards = append(bb.PaperCards, card)
		return nil
	})
	if err != nil {
		t.Fatalf("seed paper card: %v", err)
	}

	bb, _ := LoadBlackboard(slug)
	hits := mgr.retrieveEvidence(slug, bb, "ST-GAT 时空图注意力 故障传播", 5)
	if len(hits) == 0 {
		t.Fatalf("expected retrieval hits")
	}
	if mgr.indexedChunkCount(slug, bb) == 0 {
		t.Fatalf("expected indexed chunks > 0")
	}

	content := "ST-GAT 在三个数据集上提升 F1 [cite:zhang2024stgat]，另有工作提出相反结论 [cite:ghost2020]。"
	rep := mgr.verifySectionCitations(slug, bb, "related", content)
	if rep == nil {
		t.Fatalf("expected citation report")
	}
	if rep.TotalCitations < 2 {
		t.Fatalf("expected >= 2 citations, got %+v", rep)
	}
	if len(rep.GhostCitations) == 0 || rep.GhostCitations[0] != "ghost2020" {
		t.Fatalf("expected ghost citation detection, got %+v", rep.GhostCitations)
	}
	if rep.Passed {
		t.Fatalf("report with ghost citations must not pass")
	}

	fresh, _ := LoadBlackboard(slug)
	if len(fresh.CitationReports) != 1 || fresh.CitationReports[0].SectionID != "related" {
		t.Fatalf("citation report not persisted: %+v", fresh.CitationReports)
	}
}

func TestEpisodicMemoryRecall(t *testing.T) {
	mgr, slug := newTestManager(t)
	mgr.appendEpisodic(slug, EpisodicEntry{Kind: "patch_rejected", Summary: "拒绝补丁：实验章节自动补全实验设置", Feedback: "不得编造未提供的实验配置"})
	mgr.appendEpisodic(slug, EpisodicEntry{Kind: "milestone", Summary: "架构锁定：IMRaD 七章结构"})

	bb, _ := LoadBlackboard(slug)
	if len(bb.EpisodicMemory) != 2 {
		t.Fatalf("expected 2 episodic entries, got %d", len(bb.EpisodicMemory))
	}
	// 最新一条在最前
	if !strings.Contains(bb.EpisodicMemory[0].Summary, "架构锁定") {
		t.Fatalf("expected newest entry first: %+v", bb.EpisodicMemory[0])
	}

	block := renderEpisodicBlock(bb, "实验章节 实验设置 编造", 3)
	if !strings.Contains(block, "拒绝补丁") {
		t.Fatalf("expected relevant episodic entry recalled, got %q", block)
	}
}

func TestRetryLastTurnWithoutHistory(t *testing.T) {
	mgr, slug := newTestManager(t)
	retried, err := mgr.RetryLastTurn(context.Background(), slug, RuntimeOverrides{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if retried {
		t.Fatalf("should not retry without user message")
	}
}

func TestDecidePatchIsIdempotent(t *testing.T) {
	mgr, slug := newTestManager(t)
	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Sections = []SectionDoc{{ID: "experiments", Title: "4. Experiments", Content: "F1 = 0.931"}}
		bb.Patches = []SectionPatch{{
			ID: "patch_x", SectionID: "experiments", SectionTitle: "4. Experiments",
			Before: "F1 = 0.931", After: "结论先行：F1 = 0.931", Status: "pending",
		}}
		return nil
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	bb, err := mgr.DecidePatch(slug, "patch_x", "accept")
	if err != nil {
		t.Fatalf("first accept failed: %v", err)
	}
	if bb.Patches[0].Status != "accepted" {
		t.Fatalf("patch not accepted: %+v", bb.Patches[0])
	}
	if !strings.Contains(bb.Sections[0].Content, "结论先行") {
		t.Fatalf("section content not updated: %q", bb.Sections[0].Content)
	}

	// 重复点击（前端重试/双击）不应报错，也不应重复写情景记忆
	bb2, err2 := mgr.DecidePatch(slug, "patch_x", "accept")
	if err2 != nil {
		t.Fatalf("second accept should be idempotent, got %v", err2)
	}
	if bb2.Patches[0].Status != "accepted" {
		t.Fatalf("patch status changed on second call: %+v", bb2.Patches[0])
	}
	accepted := 0
	for _, e := range bb2.EpisodicMemory {
		if e.Kind == "patch_accepted" {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("expected exactly 1 patch_accepted episode, got %d", accepted)
	}
}

func TestMemoryTriggerPattern(t *testing.T) {
	yes := []string{
		"请记住：以后每个章节开头都先给结论",
		"以后都用中文写作",
		"从现在起不要用颠覆性这个词",
		"remember to always cite doc ids",
	}
	no := []string{
		"帮我把第 2 节精简 20%",
		"这一段的语气再克制一点",
	}
	for _, s := range yes {
		if !memoryTriggerRe.MatchString(s) {
			t.Fatalf("should match memory trigger: %q", s)
		}
	}
	for _, s := range no {
		if memoryTriggerRe.MatchString(s) {
			t.Fatalf("should NOT match memory trigger: %q", s)
		}
	}
}

func TestEventsIncludeV31Types(t *testing.T) {
	required := []string{"turn_started", "turn_done", "plan_update", "subagent_update", "tool_call_started", "tool_call_finished", "retry", "compaction", "retrieval", "context_update"}
	// 事件名在 publish 侧使用字符串常量；这里做一个防回归的最小校验。
	seen := map[string]bool{}
	mgr, slug := newTestManager(t)
	ch, _, cancel := mgr.Events.Subscribe(slug)
	defer cancel()
	mgr.updatePlan(slug, func(p []PlanStep) []PlanStep { return p })
	mgr.startSubagent(slug, "sa_x", "X", "Worker", "")
	mgr.publishContext(slug)
	for {
		select {
		case ev := <-ch:
			seen[ev.Type] = true
			continue
		default:
		}
		break
	}
	for _, name := range []string{"plan_update", "subagent_update", "context_update"} {
		if !seen[name] {
			t.Fatalf("missing event %q in %v", name, required)
		}
	}
}

// ================= v3.2 PaperHarness =================

func TestPromptIncrementalAndRebuild(t *testing.T) {
	mgr, slug := newTestManager(t)
	if _, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Title = "Incremental Prompt Paper"
		bb.RawMaterials = "准确率 91.4%。"
		bb.Sections = []SectionDoc{{ID: "intro", Title: "1. Introduction", Order: 1, Status: "empty"}}
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	bb, _ := LoadBlackboard(slug)
	asm1 := mgr.buildLeadContext(context.Background(), slug, bb, bb.ProfileOverride, "开始写引言", "Mode: drafting", "fast", llmRequestStub())
	if !asm1.Assembly.Rebuilt {
		t.Fatalf("first assembly must rebuild")
	}
	if len(asm1.Messages) == 0 || asm1.Messages[0]["role"] != "system" {
		t.Fatalf("expected leading system message")
	}
	if !strings.Contains(asm1.Messages[0]["content"].(string), "<Constraint_Ledger_Pinned>") {
		t.Fatalf("rebuilt prompt missing pinned ledger")
	}

	// 第二轮：内容未变 → 只发增量（不重建）
	bb2, _ := LoadBlackboard(slug)
	asm2 := mgr.buildLeadContext(context.Background(), slug, bb2, bb2.ProfileOverride, "开始写引言", "Mode: drafting", "fast", llmRequestStub())
	if asm2.Assembly.Rebuilt {
		t.Fatalf("second assembly should be incremental, changed=%v", asm2.Assembly.Changed)
	}
	bb3, _ := LoadBlackboard(slug)
	if len(bb3.PromptLog) < 1 {
		t.Fatalf("prompt log not persisted")
	}

	// 模拟压缩后 epoch 失效 → 强制重建
	mgr.bumpPromptEpoch(slug)
	bb4, _ := LoadBlackboard(slug)
	asm4 := mgr.buildLeadContext(context.Background(), slug, bb4, bb4.ProfileOverride, "继续", "Mode: drafting", "fast", llmRequestStub())
	if !asm4.Assembly.Rebuilt {
		t.Fatalf("after compaction epoch bump the prompt must rebuild")
	}
}

func TestContextPrunerAvoidsSummary(t *testing.T) {
	mgr, slug := newTestManager(t)
	policy := ContextPolicy{
		WindowTokens: 12000, OutputReserve: 512, HeadroomTokens: 840,
		ThresholdRatio: 0.75, RetainRatio: 0.16,
	}
	big := strings.Repeat("x", 30000)
	msgs := []map[string]any{
		{"role": "system", "content": "sys"},
		{"role": "tool", "tool_call_id": "c1", "name": "a", "content": big},
		{"role": "tool", "tool_call_id": "c2", "name": "b", "content": big},
		{"role": "tool", "tool_call_id": "c3", "name": "c", "content": "small"},
		{"role": "tool", "tool_call_id": "c4", "name": "d", "content": "small"},
	}
	metrics := ContextMetrics{}
	out := mgr.applyContextPressure(context.Background(), slug, msgs, nil, policy, llmRequestStub(), "fast", &metrics)
	if metrics.PrunedToolResults != 2 {
		t.Fatalf("expected 2 pruned tool results, got %d", metrics.PrunedToolResults)
	}
	if metrics.CompactionCount != 0 {
		t.Fatalf("zero-cost pruning should avoid LLM summarization, compaction=%d", metrics.CompactionCount)
	}
	content, _ := out[1]["content"].(string)
	if !strings.Contains(content, "tool result middle pruned") {
		t.Fatalf("pruned marker missing: %s", clipText(content, 80))
	}
	if len([]rune(content)) >= len([]rune(big)) {
		t.Fatalf("pruned content not shorter")
	}
}

func TestInboxThreeModes(t *testing.T) {
	mgr, slug := newTestManager(t)
	steerMsg, err := mgr.EnqueueMessage(slug, "顺便把方法章节的符号表补上", "steer")
	if err != nil {
		t.Fatalf("enqueue steer: %v", err)
	}
	queueMsg, _ := mgr.EnqueueMessage(slug, "然后跑一次审稿", "queue")
	if steerMsg.Mode != InboxSteer || queueMsg.Mode != InboxQueue {
		t.Fatalf("unexpected modes: %s / %s", steerMsg.Mode, queueMsg.Mode)
	}

	claimedSteer := mgr.claimInbox(slug, InboxSteer, 3)
	if len(claimedSteer) != 1 || claimedSteer[0].ID != steerMsg.ID {
		t.Fatalf("steer claim failed: %+v", claimedSteer)
	}
	// 同一批不会被重复领取
	if again := mgr.claimInbox(slug, InboxSteer, 3); len(again) != 0 {
		t.Fatalf("claimed message must not be claimable twice: %+v", again)
	}
	claimedQueue := mgr.claimInbox(slug, InboxQueue, 3)
	if len(claimedQueue) != 1 || claimedQueue[0].ID != queueMsg.ID {
		t.Fatalf("queue claim failed: %+v", claimedQueue)
	}

	mgr.finishInbox(slug, []string{steerMsg.ID, queueMsg.ID}, inboxDone)
	for _, m := range mgr.ListInbox(slug) {
		if m.Status != inboxDone {
			t.Fatalf("expected done status, got %+v", m)
		}
	}
}

func TestBoardCASDependenciesAndRetry(t *testing.T) {
	mgr, slug := newTestManager(t)
	mgr.CreateBoardTasks(slug, []BoardTask{
		{ID: "t1", Subject: "写综述", Kind: "draft", Status: "pending", WriteScope: []string{"section:related"}},
		{ID: "t2", Subject: "写方法", Kind: "draft", Status: "pending", BlockedBy: []string{"t1"}},
	})

	ready := mgr.ReadyBoardTasks(slug)
	if len(ready) != 1 || ready[0].ID != "t1" {
		t.Fatalf("only t1 should be ready: %+v", ready)
	}
	if _, err := mgr.ClaimBoardTask(slug, "t2", 0, "w"); !errors.Is(err, ErrBoardBlocked) {
		t.Fatalf("blocked task must not be claimable, got %v", err)
	}
	if _, err := mgr.ClaimBoardTask(slug, "t1", 99, "w"); !errors.Is(err, ErrBoardStaleRevision) {
		t.Fatalf("stale revision must be rejected, got %v", err)
	}
	claimed, err := mgr.ClaimBoardTask(slug, "t1", 0, "Writer:related")
	if err != nil || claimed.Status != "running" || claimed.Revision != 1 {
		t.Fatalf("claim failed: %+v %v", claimed, err)
	}
	if _, err := mgr.CompleteBoardTask(slug, "t1", claimed.Revision, "1200 字"); err != nil {
		t.Fatalf("complete failed: %v", err)
	}
	ready2 := mgr.ReadyBoardTasks(slug)
	if len(ready2) != 1 || ready2[0].ID != "t2" {
		t.Fatalf("t2 should become ready after t1 done: %+v", ready2)
	}

	// 失败重试：第一次回到 pending，第二次置 failed
	c2, _ := mgr.ClaimBoardTask(slug, "t2", ready2[0].Revision, "Writer:method")
	f1, _ := mgr.FailBoardTask(slug, "t2", c2.Revision, "llm timeout")
	if f1.Status != "pending" || f1.Attempts != 1 {
		t.Fatalf("first failure should retry: %+v", f1)
	}
	c3, _ := mgr.ClaimBoardTask(slug, "t2", f1.Revision, "Writer:method")
	f2, _ := mgr.FailBoardTask(slug, "t2", c3.Revision, "llm timeout again")
	if f2.Status != "failed" || f2.Attempts != 2 {
		t.Fatalf("second failure should fail: %+v", f2)
	}
}

func TestHandoffStructuredFields(t *testing.T) {
	mgr, slug := newTestManager(t)
	content := "本方法在数据集 A 上取得准确率 94.7% [cite:zhang2024stgat]。" +
		strings.Repeat("这段用于把摘要推过截断阈值的填充文字，保持论证连贯并交代实验环境。", 8) +
		"缺少对比基线【待补充】。UNIQUE_TAIL_MARKER"
	sec := SectionDoc{ID: "experiments", Title: "4. Experiments", Content: content}
	h := BuildHandoff(sec, content)
	if h.CharCount == 0 || h.Summary200 == "" {
		t.Fatalf("handoff summary missing: %+v", h)
	}
	if len(h.Citations) != 1 || h.Citations[0] != "zhang2024stgat" {
		t.Fatalf("citation extraction failed: %+v", h.Citations)
	}
	if len(h.Claims) == 0 {
		t.Fatalf("expected claim extraction, got %+v", h.Claims)
	}
	if len(h.OpenQuestions) == 0 {
		t.Fatalf("expected open question detection, got %+v", h.OpenQuestions)
	}

	mgr.SaveHandoff(slug, h)
	fresh, _ := LoadBlackboard(slug)
	if _, ok := fresh.Handoffs["experiments"]; !ok {
		t.Fatalf("handoff not persisted")
	}
	// 章节状态渲染只给摘要，不给全文
	state := renderManuscriptState(fresh)
	var expLine string
	for _, ln := range strings.Split(state, "\n") {
		if strings.HasPrefix(ln, "- [experiments]") {
			expLine = ln
			break
		}
	}
	if expLine == "" {
		t.Fatalf("manuscript state missing experiments line: %s", clipText(state, 200))
	}
	if !strings.Contains(expLine, "摘要:") {
		t.Fatalf("manuscript state missing handoff summary: %s", expLine)
	}
	// 单行必须是紧凑摘要（标题+状态+摘要+待办），而不是正文全文
	if len([]rune(expLine)) > 420 {
		t.Fatalf("section line should be a compact summary, got %d runes", len([]rune(expLine)))
	}
}

func TestProjectMemoryAndConsolidation(t *testing.T) {
	mgr, slug := newTestManager(t)
	mgr.appendProjectMemory(slug, "架构决策：采用 IMRaD 七章结构")
	mgr.appendProjectMemory(slug, "架构决策：采用 IMRaD 七章结构")
	mgr.appendProjectMemory(slug, "术语：ST-GAT 指时空图注意力网络")
	txt := mgr.renderProjectMemory(slug)
	if strings.Count(txt, "IMRaD") != 1 {
		t.Fatalf("project memory should dedupe identical lines: %s", txt)
	}
	if !strings.Contains(txt, "ST-GAT") {
		t.Fatalf("project memory missing second entry")
	}

	// 长期记忆合并：互不相似的规则不应被误删
	for _, rule := range []string{"以后都用中文写作", "引用格式固定 IEEE", "实验章节先给总览表"} {
		mgr.SaveMemoryRule(rule, "semantic_preference", "general", slug, true)
	}
	before := len(mgr.ListMemoryRules())
	report := mgr.consolidateMemory()
	if after := len(mgr.ListMemoryRules()); after > before {
		t.Fatalf("consolidation must not grow rules: %v -> %v", before, after)
	}
	if report["before"].(int) != before {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestSearchUnits(t *testing.T) {
	mgr, slug := newTestManager(t)
	if _, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.ClaimGraph.Claims = []graph.ClaimNode{{
			ID: "c1", SectionID: "experiments", Statement: "ST-GAT 在数据集 A 上准确率 94.7%",
			ClaimType: "experimental", Status: "verified", Citations: []string{"zhang2024stgat"},
		}}
		bb.EpisodicMemory = []EpisodicEntry{{ID: "e1", Kind: "patch_rejected", Summary: "拒绝补丁：实验章节自动补全实验设置", Feedback: "不得编造未提供的实验配置", Timestamp: nowISO()}}
		bb.Board = []BoardTask{{ID: "t1", Subject: "写实验", Status: "done", Result: "完成实验章节，准确率 94.7%"}}
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	bb, _ := LoadBlackboard(slug)

	claims := mgr.searchClaims(bb, "ST-GAT 数据集 A 准确率", 5)
	if len(claims) == 0 {
		t.Fatalf("expected claim hits")
	}
	decisions := mgr.searchPastDecisions(slug, bb, "实验设置 编造", 5)
	if len(decisions) == 0 {
		t.Fatalf("expected past decision hits")
	}
	mgr.appendProjectMemory(slug, "术语：ST-GAT 指时空图注意力网络")
	mem := mgr.searchMemory(slug, "ST-GAT 术语", 5)
	if len(mem) == 0 {
		t.Fatalf("expected memory hits")
	}
}

func TestStripMetaPreamble(t *testing.T) {
	leaked := "The user wants me to write the method chapter (第3章) — wait, the instruction says write two chapters.\n\nHmm. The Target Section is [method]. Let me write Chapter 2 and Chapter 3.\n\n## 第3章 方法\n\n本章的核心结论是：半监督时空图卷积在标签稀缺场景下可以接近全监督精度。\n\n具体地，我们给出符号表与形式化定义。"
	cleaned := StripMetaPreamble(leaked)
	if strings.Contains(cleaned, "The user wants me") || strings.Contains(cleaned, "Hmm.") {
		t.Fatalf("meta preamble not stripped: %s", clipText(cleaned, 160))
	}
	if !strings.Contains(cleaned, "本章的核心结论是") {
		t.Fatalf("prose lost during stripping: %s", clipText(cleaned, 160))
	}
	// 已经是干净正文时不改动
	clean := "## 第2章 相关工作\n\n已有研究分为四类。\n\n其中图神经网络方法仍有空白。"
	if got := StripMetaPreamble(clean); got != strings.TrimSpace(clean) {
		t.Fatalf("clean content must stay unchanged")
	}
}
