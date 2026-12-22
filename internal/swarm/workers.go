package swarm

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
	"thesisloom/internal/publish"
	"thesisloom/internal/research"
	"thesisloom/internal/review"
	"thesisloom/internal/standards"
	"thesisloom/internal/verify"
)

func (m *Manager) recordTask(slug string, node TaskNode) {
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		replaced := false
		for i := range bb.Tasks {
			if bb.Tasks[i].ID == node.ID {
				bb.Tasks[i] = node
				replaced = true
				break
			}
		}
		if !replaced {
			bb.Tasks = append(bb.Tasks, node)
			if len(bb.Tasks) > 40 {
				bb.Tasks = bb.Tasks[len(bb.Tasks)-40:]
			}
		}
		return nil
	})
	m.Events.Publish(events.Event{
		Project: slug, Type: "task_update", Agent: node.Worker, TaskID: node.ID,
		Message: fmt.Sprintf("[%s] %s (%s)", node.Status, node.Title, node.Summary),
		Data:    map[string]any{"task": node},
	})
}

// RunDeepResearchSwarm 跑多源检索 + 引文滚雪球，并用 executor 模型抽取 PaperCard。
func (m *Manager) RunDeepResearchSwarm(ctx context.Context, slug, query string, limit int, snowball bool, baseReq llm.CallRequest, workerModel string) (int, error) {
	taskID := fmt.Sprintf("task_res_%d", time.Now().UnixNano())
	node := TaskNode{
		ID: taskID, Title: "Deep Research: " + query, Kind: "research",
		Worker: "ResearchSwarm", Status: "running", StartedAt: nowISO(),
	}
	m.recordTask(slug, node)
	// 稳定 ID：同一角色的子智能体在右栏是「当前状态」而不是历史流水
	saID := "sa_research"
	m.UpsertBoardTask(slug, BoardTask{ID: "task_research", Subject: "深度文献调研", Kind: "research", Status: "running", Owner: "ResearchSwarm", WriteScope: []string{"literature"}})
	m.startSubagent(slug, saID, "ResearchSwarm", "Researcher", "多源检索 + 引文滚雪球："+clipText(query, 60))
	m.appendSubagentTurn(slug, saID, "architect", "请围绕以下主题进行多源文献检索与结构化抽取：\n\n"+query)
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "search_arxiv_openalex" })

	raws := research.DeepSearchPapers(ctx, query, limit, snowball)
	if len(raws) == 0 {
		node.Status, node.Summary, node.EndedAt = "done", "未检索到新文献（请检查网络或更换关键词）", nowISO()
		m.recordTask(slug, node)
		m.appendSubagentTurn(slug, saID, "subagent", node.Summary)
		m.finishSubagent(slug, saID, "done", node.Summary)
		m.UpsertBoardTask(slug, BoardTask{ID: "task_research", Subject: "深度文献调研", Kind: "research", Status: "done", Owner: "ResearchSwarm", Result: node.Summary})
		return 0, nil
	}
	if strings.TrimSpace(workerModel) == "" {
		workerModel = baseReq.Model
	}
	m.touchSubagent(slug, saID, func(sa *SubagentState) {
		sa.CurrentTool = "extract_paper_cards"
		sa.StepCount = 2
	})
	cards := research.ExtractPaperCardsParallel(ctx, raws, workerModel, 3, baseReq)

	added := 0
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		seen := make(map[string]bool, len(bb.PaperCards))
		for _, c := range bb.PaperCards {
			seen[strings.ToLower(strings.TrimSpace(c.Title))] = true
		}
		for _, c := range cards {
			k := strings.ToLower(strings.TrimSpace(c.Title))
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			bb.PaperCards = append(bb.PaperCards, c)
			added++
		}
		rebuildClaimsAndAudit(bb)
		return nil
	})
	node.Status = "done"
	node.Summary = fmt.Sprintf("新增 %d 篇结构化 PaperCard（检索原始 %d 篇）", added, len(raws))
	node.EndedAt = nowISO()
	m.recordTask(slug, node)
	answer := node.Summary
	if len(cards) > 0 {
		var titles []string
		for i, c := range cards {
			if i >= 8 {
				break
			}
			titles = append(titles, "· "+c.Title)
		}
		if len(titles) > 0 {
			answer += "\n\n新增文献：\n" + strings.Join(titles, "\n")
		}
	}
	m.appendSubagentTurn(slug, saID, "subagent", answer)
	m.finishSubagent(slug, saID, "done", node.Summary)
	m.UpsertBoardTask(slug, BoardTask{ID: "task_research", Subject: "深度文献调研", Kind: "research", Status: "done", Owner: "ResearchSwarm", Result: node.Summary})
	return added, err
}

// writerRequestInput 是构造单章节写作请求所需的最小上下文。
// 抽成独立结构是为了让「executor 模型路由」可以脱离网络做单测。
type writerRequestInput struct {
	ProfBlock     string
	Title         string
	Mode          PaperMode
	Instruction   string
	OutlineDigest string
	RawMaterials  string
	CardsDigest   string
	Section       SectionDoc
	// AttachmentsBlock 是选中参考附件的正文段（每个附件已截断），没有则不加。
	AttachmentsBlock string
}

// buildWriterRequest 构造 SectionWriter 的 LLM 请求，并强制使用 executor（worker）模型。
func buildWriterRequest(baseReq llm.CallRequest, workerModel string, in writerRequestInput) llm.CallRequest {
	req := baseReq
	req.Model = strings.TrimSpace(workerModel)
	if req.Model == "" {
		req.Model = baseReq.Model
	}
	req.SystemInput = in.ProfBlock + "\nYou are drafting or revising one academic paper section. Cite verified PaperCards using `[cite_key]` or `\\cite{cite_key}` ONLY from the Verified Literature list. NEVER alter or invent numbers from User Raw Experimental Materials. Output ONLY the section prose: no reasoning, no planning, no self-talk, no meta-commentary, no rule lists. Format display equations as $$...$$ on their own lines and inline math as $...$ with standard LaTeX inside; never leave bare math notation such as x_t or R^{...} outside math delimiters."
	req.UserInput = fmt.Sprintf("Paper Title: %s\nLifecycle Mode: %s\nInstruction: %s\n\nFull Outline:\n%s\n\nUser Raw Experimental Materials (IMMUTABLE FACTS):\n%s\n\nVerified Literature PaperCards:\n%s\n\nTarget Section: [%s] %s\nExisting Draft (if any):\n%s\n\nWrite the complete, cohesive prose for this section ONLY (without repeating the top-level section title heading).",
		in.Title, in.Mode, in.Instruction, in.OutlineDigest, in.RawMaterials, in.CardsDigest, in.Section.ID, in.Section.Title, in.Section.Content)
	if block := strings.TrimSpace(in.AttachmentsBlock); block != "" {
		req.UserInput += "\n\nSelected attachments:\n" + block
	}
	req.MaxCompletionTokens = 3500
	req.Timeout = time.Duration(LoadSettings().LLMTimeoutSeconds) * time.Second
	if req.Timeout <= 0 {
		req.Timeout = 110 * time.Second
	}
	req.Node = "writer_" + in.Section.ID
	return req
}

func (m *Manager) RunParallelDraftSwarm(ctx context.Context, slug string, targetIDs []string, instruction string, attachmentIDs []string, effProf profile.WritingProfile, baseReq llm.CallRequest, workerModel string) (int, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return 0, err
	}
	idSet := make(map[string]bool)
	for _, id := range targetIDs {
		idSet[strings.TrimSpace(id)] = true
	}
	var targets []SectionDoc
	for _, s := range bb.Sections {
		if len(idSet) == 0 || idSet[s.ID] {
			targets = append(targets, s)
		}
	}
	if len(targets) == 0 {
		return 0, nil
	}

	taskID := fmt.Sprintf("task_draft_%d", time.Now().UnixNano())
	node := TaskNode{
		ID: taskID, Title: fmt.Sprintf("并行撰写 %d 个章节", len(targets)), Kind: "draft",
		Worker: "SectionWriterSwarm", Status: "running", StartedAt: nowISO(),
	}
	m.recordTask(slug, node)

	// 任务板：每章一个任务，写作用域=该章节；CAS 认领防止两个 writer 同时写同一节
	boardSpecs := make([]BoardTask, 0, len(targets))
	for _, s := range targets {
		boardSpecs = append(boardSpecs, BoardTask{
			ID: boardSectionTaskID(s.ID), Subject: "撰写 " + s.Title, Kind: "draft",
			SectionID: s.ID, Status: "pending", WriteScope: []string{"section:" + s.ID},
		})
	}
	m.CreateBoardTasks(slug, boardSpecs)
	boardSnapshot := m.ListBoard(slug)

	profBlock := profile.FormatPromptBlock(effProf)
	cardsDigest := formatCardsForPrompt(bb.PaperCards)
	outlineDigest := formatOutlineForPrompt(bb.Sections)
	attachmentsBlock := m.renderAttachmentContext(slug, attachmentIDs, 6000)

	type secResult struct {
		id      string
		content string
		err     error
	}
	results := make([]secResult, len(targets))
	concurrency := LoadSettings().MaxSubagentConcurrency
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 8 {
		concurrency = 8
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for i, sec := range targets {
		wg.Add(1)
		go func(idx int, s SectionDoc) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = secResult{id: s.ID, err: ctx.Err()}
				return
			}
			saID := "sa_writer_" + s.ID
			m.startSubagent(slug, saID, "Writer:"+s.ID, "SectionWriter", "撰写 "+s.Title)
			m.appendSubagentTurn(slug, saID, "architect", "请撰写章节《"+s.Title+"》。\n\n"+instruction)
			m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "llm_write" })
			var bt BoardTask
			for _, t := range boardSnapshot {
				if t.SectionID != s.ID || t.Status != "pending" {
					continue
				}
				if claimed, ce := m.ClaimBoardTask(slug, t.ID, t.Revision, "Writer:"+s.ID); ce == nil {
					bt = claimed
				}
				break
			}
			m.Events.Publish(events.Event{
				Project: slug, Type: "worker_status", Agent: "Writer:" + s.ID, TaskID: taskID,
				Message: "正在撰写章节: " + s.Title,
			})
			req := buildWriterRequest(baseReq, workerModel, writerRequestInput{
				ProfBlock:        profBlock,
				Title:            bb.Title,
				Mode:             bb.Mode,
				Instruction:      instruction,
				OutlineDigest:    outlineDigest,
				RawMaterials:     bb.RawMaterials,
				CardsDigest:      cardsDigest,
				Section:          s,
				AttachmentsBlock: attachmentsBlock,
			})
			req.OnRetry = m.llmRetryHook(slug)
			resp, e := llm.CallLLM(ctx, req)
			if e != nil {
				m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+e.Error())
				m.finishSubagent(slug, saID, "failed", clipText(e.Error(), 120))
				if bt.ID != "" {
					_, _ = m.FailBoardTask(slug, bt.ID, bt.Revision, clipText(e.Error(), 200))
				}
				results[idx] = secResult{id: s.ID, err: e}
				return
			}
			m.recordModelUsage(slug, resp.Model, ModelRoleExecutor, resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
			content := strings.TrimSpace(StripMetaPreamble(resp.Content))
			m.appendSubagentTurn(slug, saID, "subagent", content)
			m.finishSubagent(slug, saID, "done", fmt.Sprintf("%d 字", len([]rune(strings.TrimSpace(resp.Content)))))
			if bt.ID != "" {
				_, _ = m.CompleteBoardTask(slug, bt.ID, bt.Revision, fmt.Sprintf("%d 字", len([]rune(strings.TrimSpace(resp.Content)))))
			}
			results[idx] = secResult{id: s.ID, content: content}
			m.markAttachmentsUsed(slug, attachmentIDs, "section:"+s.ID)
		}(i, sec)
	}
	wg.Wait()

	updated := 0
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		for _, r := range results {
			if r.err != nil || r.content == "" {
				continue
			}
			for si := range cur.Sections {
				if cur.Sections[si].ID == r.id {
					cur.Sections[si].Content = r.content
					cur.Sections[si].Status = "drafted"
					cur.Sections[si].UpdatedAt = nowISO()
					updated++
					break
				}
			}
		}
		rebuildClaimsAndAudit(cur)
		return nil
	})
	node.Status = "done"
	node.Summary = fmt.Sprintf("完成 %d/%d 章节并更新论点证据图谱", updated, len(targets))
	node.EndedAt = nowISO()
	m.recordTask(slug, node)

	// 定稿章节外置为句柄 + 确定性引用核验 + 情景记忆
	if fresh, e := LoadBlackboard(slug); e == nil && fresh != nil {
		m.offloadCompletedSections(slug, fresh)
		for _, r := range results {
			if r.err != nil || strings.TrimSpace(r.content) == "" {
				continue
			}
			m.verifySectionCitations(slug, fresh, r.id, r.content)
		}
		// 结构化交接：Lead 后续只拿摘要 + 引用 + 待办，全文留在黑板/artifact
		for _, s := range fresh.Sections {
			if strings.TrimSpace(s.Content) == "" {
				continue
			}
			m.SaveHandoff(slug, BuildHandoff(s, s.Content))
		}
	}
	if updated > 0 {
		m.appendEpisodic(slug, EpisodicEntry{
			Kind:    "milestone",
			Summary: fmt.Sprintf("完成 %d 个章节撰写/更新", updated),
		})
	}
	return updated, err
}

// patchRequestInput 是构造局部补丁请求所需的最小上下文（同样便于单测模型路由）。
type patchRequestInput struct {
	ProfBlock     string
	Title         string
	SectionTitle  string
	Instruction   string
	RawMaterials  string
	CardsDigest   string
	BeforeText    string
	PrefixContext string
	SuffixContext string
	WholeSection  bool
	SectionID     string
	// AttachmentsBlock 是选中参考附件的正文段（每个附件已截断），没有则不加。
	AttachmentsBlock string
}

// buildPatchRequest 构造 PatchWorker 的 LLM 请求，并强制使用 executor（worker）模型。
func buildPatchRequest(baseReq llm.CallRequest, workerModel string, in patchRequestInput) llm.CallRequest {
	req := baseReq
	req.Model = strings.TrimSpace(workerModel)
	if req.Model == "" {
		req.Model = baseReq.Model
	}
	if in.WholeSection {
		req.SystemInput = in.ProfBlock +
			"\nRewrite the COMPLETE section strictly following the user's instruction. Preserve every experimental number verbatim. " +
			"Keep the same section structure and comparable length. Return ONLY the rewritten section text — every paragraph, no summary, no markdown fences, no commentary."
		req.UserInput = fmt.Sprintf("Paper Title: %s\nSection: %s\nInstruction: %s\n\nRaw Experimental Results (IMMUTABLE):\n%s\n\nVerified Literature:\n%s\n\nCurrent Section Text (rewrite ALL of it):\n%s",
			in.Title, in.SectionTitle, in.Instruction, in.RawMaterials, in.CardsDigest, in.BeforeText)
		req.MaxCompletionTokens = clampInt(appcfg.Load().MaxOutputTokens, 6144, 12288)
	} else {
		req.SystemInput = in.ProfBlock +
			"\nPerform a surgical edit on ONE excerpt strictly following the user's instruction and preserving all experimental numbers verbatim. " +
			"Return ONLY the replacement text for the target excerpt (roughly comparable length). " +
			"CRITICAL: Do NOT repeat any words from the Read-Only Preceding Context or Read-Only Following Context! No headings, no markdown fences, no commentary."
		ctxBlock := ""
		if strings.TrimSpace(in.PrefixContext) != "" || strings.TrimSpace(in.SuffixContext) != "" {
			ctxBlock = fmt.Sprintf("\n\nRead-Only Preceding Context (DO NOT REPEAT):\n...%s\n\nRead-Only Following Context (DO NOT REPEAT):\n%s...",
				in.PrefixContext, in.SuffixContext)
		}
		req.UserInput = fmt.Sprintf("Section: %s\nInstruction: %s\nRaw Experimental Results:\n%s\n\nVerified Citations:\n%s%s\n\nTarget Excerpt to Replace (%d 字，只返回该片段的替换文本):\n%s",
			in.SectionTitle, in.Instruction, in.RawMaterials, in.CardsDigest, ctxBlock, len([]rune(in.BeforeText)), in.BeforeText)
		req.MaxCompletionTokens = clampInt(appcfg.Load().MaxOutputTokens, 4096, 8192)
	}
	if block := strings.TrimSpace(in.AttachmentsBlock); block != "" {
		req.UserInput += "\n\nSelected attachments:\n" + block
	}
	req.Timeout = time.Duration(LoadSettings().LLMTimeoutSeconds) * time.Second
	if req.Timeout <= 0 {
		req.Timeout = 75 * time.Second
	}
	req.Node = "patch_worker_" + in.SectionID
	return req
}

func (m *Manager) RunSurgicalPatchWorker(
	ctx context.Context,
	slug, sectionID, selectedQuote, instruction, reviewCommentID, rebuttalReply string,
	attachmentIDs []string,
	effProf profile.WritingProfile,
	baseReq llm.CallRequest,
	workerModel string,
) (*SectionPatch, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	var target *SectionDoc
	for i := range bb.Sections {
		if bb.Sections[i].ID == sectionID {
			s := bb.Sections[i]
			target = &s
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("section %q not found", sectionID)
	}
	taskID := fmt.Sprintf("task_patch_%d", time.Now().UnixNano())
	m.recordTask(slug, TaskNode{
		ID: taskID, Title: "局部修改补丁: " + target.Title, Kind: "patch",
		Worker: "PatchWorker", Status: "running", StartedAt: nowISO(),
	})
	saID := "sa_patch"
	m.UpsertBoardTask(slug, BoardTask{ID: "task_patch_" + sectionID, Subject: "生成修订补丁：" + target.Title, Kind: "patch", SectionID: sectionID, Status: "running", Owner: "PatchWorker", WriteScope: []string{"section:" + sectionID}})
	m.startSubagent(slug, saID, "PatchWorker", "Surgeon", "生成可审阅 Diff："+target.Title)
	patchQuestion := "请针对《" + target.Title + "》生成局部修订补丁。\n\n修改要求：" + instruction
	if strings.TrimSpace(selectedQuote) != "" {
		patchQuestion += "\n\n目标片段：\n" + selectedQuote
	}
	m.appendSubagentTurn(slug, saID, "architect", patchQuestion)
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "llm_surgical_edit" })

	beforeText := strings.TrimSpace(selectedQuote)
	wholeSection := beforeText == ""
	prefixCtx, suffixCtx := "", ""
	if beforeText == "" {
		beforeText = target.Content
	} else {
		idx := strings.Index(target.Content, beforeText)
		if idx < 0 {
			m.recordTask(slug, TaskNode{ID: taskID, Title: "局部修改补丁: " + target.Title, Kind: "patch", Worker: "PatchWorker", Status: "failed", Summary: "selected_quote 未命中最新正文", EndedAt: nowISO()})
			m.appendSubagentTurn(slug, saID, "subagent", "处理失败：selected_quote 未命中最新正文")
			m.finishSubagent(slug, saID, "failed", "selected_quote 未命中最新正文")
			return nil, fmt.Errorf("selected_quote 在当前章节 %s 最新正文中不存在，请先调用 read_draft_section 获取最新原文后再提补丁", target.ID)
		}
		preRunes := []rune(target.Content[:idx])
		if len(preRunes) > 220 {
			preRunes = preRunes[len(preRunes)-220:]
		}
		sufRunes := []rune(target.Content[idx+len(beforeText):])
		if len(sufRunes) > 220 {
			sufRunes = sufRunes[:220]
		}
		prefixCtx = string(preRunes)
		suffixCtx = string(sufRunes)
	}
	combinedRaw := CombinedGroundTruthMaterials(slug, bb, 24000)
	req := buildPatchRequest(baseReq, workerModel, patchRequestInput{
		ProfBlock:        profile.FormatPromptBlock(effProf),
		Title:            bb.Title,
		SectionTitle:     target.Title,
		Instruction:      instruction,
		RawMaterials:     combinedRaw,
		CardsDigest:      formatCardsForPrompt(bb.PaperCards),
		BeforeText:       beforeText,
		PrefixContext:    prefixCtx,
		SuffixContext:    suffixCtx,
		WholeSection:     wholeSection,
		SectionID:        sectionID,
		AttachmentsBlock: m.renderAttachmentContext(slug, attachmentIDs, 6000),
	})

	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		m.recordTask(slug, TaskNode{ID: taskID, Title: "局部修改补丁: " + target.Title, Kind: "patch", Worker: "PatchWorker", Status: "failed", Summary: err.Error(), EndedAt: nowISO()})
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+err.Error())
		m.finishSubagent(slug, saID, "failed", clipText(err.Error(), 120))
		m.UpsertBoardTask(slug, BoardTask{ID: "task_patch_" + sectionID, Subject: "生成修订补丁：" + target.Title, Kind: "patch", SectionID: sectionID, Status: "failed", Owner: "PatchWorker", Result: clipText(err.Error(), 200)})
		return nil, err
	}
	m.recordModelUsage(slug, resp.Model, ModelRoleExecutor, resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
	m.markAttachmentsUsed(slug, attachmentIDs, "patch:"+sectionID)
	patch := SectionPatch{
		ID:              fmt.Sprintf("patch_%d", time.Now().UnixNano()),
		SectionID:       target.ID,
		SectionTitle:    target.Title,
		Rationale:       instruction,
		Before:          beforeText,
		After:           strings.TrimSpace(StripMetaPreamble(resp.Content)),
		RebuttalReply:   rebuttalReply,
		ReviewCommentID: reviewCommentID,
		Status:          "pending",
		CreatedAt:       nowISO(),
	}
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.Patches = append([]SectionPatch{patch}, cur.Patches...)
		return nil
	})
	m.recordTask(slug, TaskNode{ID: taskID, Title: "局部修改补丁: " + target.Title, Kind: "patch", Worker: "PatchWorker", Status: "done", Summary: "已生成 Diff 补丁等待审阅", EndedAt: nowISO()})
	m.appendSubagentTurn(slug, saID, "subagent", patch.After)
	m.finishSubagent(slug, saID, "done", "已生成 Diff 补丁等待审阅")
	m.UpsertBoardTask(slug, BoardTask{ID: "task_patch_" + sectionID, Subject: "生成修订补丁：" + target.Title, Kind: "patch", SectionID: sectionID, Status: "done", Owner: "PatchWorker", Result: "已生成 Diff 待审阅"})
	m.Events.Publish(events.Event{Project: slug, Type: "patch_proposed", Agent: "PatchWorker", Message: "生成修订补丁: " + target.Title})
	return &patch, err
}

// RunPeerReviewSwarm 跑 3 位审稿人并行盲审；面板内部（含 Meta-Summary 与 Rebuttal）
// 全部使用 executor 模型，避免把审稿这种执行型任务压到 planner 模型上。
func (m *Manager) RunPeerReviewSwarm(ctx context.Context, slug string, effProf profile.WritingProfile, baseReq llm.CallRequest, workerModel string) (*review.ReviewRound, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	taskID := fmt.Sprintf("task_rev_%d", time.Now().UnixNano())
	m.recordTask(slug, TaskNode{
		ID: taskID, Title: "3 视角盲审与 Rebuttal 评审面板", Kind: "review",
		Worker: "ReviewPanel(3)", Status: "running", StartedAt: nowISO(),
	})
	saID := "sa_review"
	m.UpsertBoardTask(slug, BoardTask{ID: "task_review", Subject: "3 视角盲审与 Rebuttal", Kind: "review", Status: "running", Owner: "ReviewPanel(3)"})
	m.startSubagent(slug, saID, "ReviewPanel(3)", "Reviewer", "3 位审稿人并行盲审")
	m.appendSubagentTurn(slug, saID, "architect", "请对当前全文进行 3 视角盲审，并给出综合评审摘要与 Rebuttal。")
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "peer_review_panel" })

	ordered := make([]review.OrderedSection, 0, len(bb.Sections))
	nonEmpty := 0
	for _, s := range bb.Sections {
		ordered = append(ordered, review.OrderedSection{
			ID: s.ID, Title: s.Title, Order: s.Order, Content: s.Content,
		})
		if strings.TrimSpace(s.Content) != "" {
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		m.recordTask(slug, TaskNode{ID: taskID, Title: "多视角盲审与 Rebuttal 评审面板", Kind: "review", Worker: "ReviewPanel", Status: "failed", Summary: "尚无正文内容可审阅", EndedAt: nowISO()})
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败：尚无正文内容可审阅")
		m.finishSubagent(slug, saID, "failed", "尚无正文内容可审阅")
		m.UpsertBoardTask(slug, BoardTask{ID: "task_review", Subject: "多视角盲审与 Rebuttal", Kind: "review", Status: "failed", Owner: "ReviewPanel", Result: "尚无正文内容可审阅"})
		return nil, fmt.Errorf("no drafted sections available for review")
	}
	// 策略 5：异构对抗审稿优先使用用户配置的 reviewer_model（打破同模型自审盲区）
	reviewModel := m.ResolveReviewerModel(slug, RuntimeOverrides{})
	if strings.TrimSpace(reviewModel) == "" {
		reviewModel = workerModel
	}
	if strings.TrimSpace(reviewModel) == "" {
		reviewModel = baseReq.Model
	}
	// 审稿吃完整合并材料（RawMaterials + v4 附件）+ 确定性事实表 + 门禁报告 + 已启用的写作规范
	profBlock := profile.FormatPromptBlock(effProf)
	if block, _ := standards.NewStore().RenderPromptBlock(appcfg.Load().StandardsTokens); strings.TrimSpace(block) != "" {
		profBlock += "\n\n" + block
	}
	combinedRaw := CombinedGroundTruthMaterials(slug, bb, 64000)
	fs := BuildProjectFactSheet(slug, bb)
	gateInputs := make([]verify.SectionInput, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		gateInputs = append(gateInputs, verify.SectionInput{ID: s.ID, Title: s.Title, Content: s.Content})
	}
	gateBlock := verify.VerifyManuscriptGate(gateInputs, fs).RenderPromptBlock()
	round, err := review.RunPeerReviewPanelOrdered(
		ctx, len(bb.ReviewRounds)+1, bb.Title, ordered, combinedRaw,
		fs.RenderPromptBlock(), gateBlock, bb.PaperCards, profBlock, reviewModel, baseReq,
	)
	if err != nil {
		m.recordTask(slug, TaskNode{ID: taskID, Title: "3 视角盲审与 Rebuttal 评审面板", Kind: "review", Worker: "ReviewPanel(3)", Status: "failed", Summary: err.Error(), EndedAt: nowISO()})
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+err.Error())
		m.finishSubagent(slug, saID, "failed", clipText(err.Error(), 120))
		m.UpsertBoardTask(slug, BoardTask{ID: "task_review", Subject: "3 视角盲审与 Rebuttal", Kind: "review", Status: "failed", Owner: "ReviewPanel(3)", Result: clipText(err.Error(), 200)})
		return nil, err
	}
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.ReviewRounds = append(cur.ReviewRounds, *round)
		rebuildClaimsAndAudit(cur)
		return nil
	})
	m.recordTask(slug, TaskNode{ID: taskID, Title: "3 视角盲审与 Rebuttal 评审面板", Kind: "review", Worker: "ReviewPanel(3)", Status: "done", Summary: fmt.Sprintf("第 %d 轮审稿完成（3 位审稿人）", round.Round), EndedAt: nowISO()})
	reviewAnswer := strings.TrimSpace(round.MetaSummary)
	if reviewAnswer == "" {
		reviewAnswer = fmt.Sprintf("第 %d 轮审稿完成（3 位审稿人）", round.Round)
	}
	if rb := strings.TrimSpace(round.RebuttalLetter); rb != "" {
		reviewAnswer += "\n\nRebuttal：\n" + rb
	}
	m.appendSubagentTurn(slug, saID, "subagent", reviewAnswer)
	m.finishSubagent(slug, saID, "done", fmt.Sprintf("第 %d 轮审稿完成", round.Round))
	m.UpsertBoardTask(slug, BoardTask{ID: "task_review", Subject: "3 视角盲审与 Rebuttal", Kind: "review", Status: "done", Owner: "ReviewPanel(3)", Result: fmt.Sprintf("第 %d 轮完成", round.Round)})
	m.appendEpisodic(slug, EpisodicEntry{
		Kind:     "review_round",
		Summary:  fmt.Sprintf("第 %d 轮审稿：%s", round.Round, clipText(round.MetaSummary, 160)),
		Feedback: clipText(strings.Join(round.OptionalExperimentAdvice, "；"), 160),
	})
	m.Events.Publish(events.Event{Project: slug, Type: "review_done", Agent: "ReviewPanel", Message: fmt.Sprintf("完成第 %d 轮多角色评审", round.Round)})
	return round, err
}

func (m *Manager) RunFigureWorker(ctx context.Context, slug, title, desc, format, sectionID string, baseReq llm.CallRequest, workerModel string) (*publish.FigureAsset, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	ctxText := bb.RawMaterials
	for _, s := range bb.Sections {
		if s.ID == sectionID && s.Content != "" {
			ctxText = s.Content + "\n\n" + ctxText
			break
		}
	}
	saID := "sa_figure"
	m.UpsertBoardTask(slug, BoardTask{ID: "task_figure", Subject: "生成学术插图", Kind: "figure", SectionID: sectionID, Status: "running", Owner: "FigureDesigner", WriteScope: []string{"figures"}})
	m.startSubagent(slug, saID, "FigureDesigner", "Designer", "生成学术插图："+clipText(title, 40))
	m.appendSubagentTurn(slug, saID, "architect", "请生成学术插图《"+title+"》。\n\n说明："+desc)
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "llm_diagram" })
	if strings.TrimSpace(workerModel) == "" {
		workerModel = baseReq.Model
	}
	fig, err := publish.GenerateFigure(ctx, title, desc, ctxText, format, sectionID, workerModel, baseReq)
	if err != nil {
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+err.Error())
		m.finishSubagent(slug, saID, "failed", clipText(err.Error(), 120))
		m.UpsertBoardTask(slug, BoardTask{ID: "task_figure", Subject: "生成学术插图", Kind: "figure", Status: "failed", Owner: "FigureDesigner", Result: clipText(err.Error(), 200)})
		return nil, err
	}
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.Figures = append([]publish.FigureAsset{*fig}, cur.Figures...)
		return nil
	})
	m.Events.Publish(events.Event{Project: slug, Type: "figure_created", Agent: "FigureDesigner", Message: "生成学术图表: " + fig.Title})
	figureAnswer := strings.TrimSpace(fig.Caption)
	if figureAnswer == "" {
		figureAnswer = "已生成插图：" + fig.Title
	}
	figureAnswer += "\n\n格式：" + fig.Format
	m.appendSubagentTurn(slug, saID, "subagent", figureAnswer)
	m.finishSubagent(slug, saID, "done", "已生成 "+fig.Format)
	m.UpsertBoardTask(slug, BoardTask{ID: "task_figure", Subject: "生成学术插图", Kind: "figure", Status: "done", Owner: "FigureDesigner", Result: fig.Title})
	return fig, err
}

func (m *Manager) RunAuditWorker(slug string) ([]publish.ConsistencyIssue, error) {
	var issues []publish.ConsistencyIssue
	saID := "sa_audit"
	m.UpsertBoardTask(slug, BoardTask{ID: "task_audit", Subject: "数值一致性审计", Kind: "audit", Status: "running", Owner: "ConsistencyAuditor"})
	m.startSubagent(slug, saID, "ConsistencyAuditor", "Verifier", "跨章节数值一致性审计")
	m.appendSubagentTurn(slug, saID, "architect", "请审计全文跨章节数值一致性，检查实验数字、方向性表述与原始材料是否一致。")
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "numeric_audit" })
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		rebuildClaimsAndAudit(bb)
		issues = bb.ConsistencyIssues
		return nil
	})
	status := "done"
	summary := fmt.Sprintf("发现 %d 项数值差异", len(issues))
	if err != nil {
		status = "failed"
		summary = clipText(err.Error(), 120)
	}
	auditAnswer := summary
	for i, issue := range issues {
		if i >= 8 {
			break
		}
		if d := strings.TrimSpace(issue.Description); d != "" {
			auditAnswer += "\n· " + d
		}
	}
	m.appendSubagentTurn(slug, saID, "subagent", auditAnswer)
	m.finishSubagent(slug, saID, status, summary)
	m.UpsertBoardTask(slug, BoardTask{ID: "task_audit", Subject: "数值一致性审计", Kind: "audit", Status: status, Owner: "ConsistencyAuditor", Result: summary})
	m.Events.Publish(events.Event{Project: slug, Type: "audit_done", Agent: "ConsistencyAuditor", Message: fmt.Sprintf("一致性审计完成，发现 %d 项数值差异提醒", len(issues))})
	return issues, err
}

func formatCardsForPrompt(cards []research.PaperCard) string {
	if len(cards) == 0 {
		return "(No PaperCards fetched yet; do NOT invent citations.)"
	}
	var sb strings.Builder
	for _, c := range cards {
		sb.WriteString(fmt.Sprintf("- [%s] %s (%d): %s\n", c.CiteKey, c.Title, c.Year, c.KeyFindings))
	}
	return sb.String()
}

func formatOutlineForPrompt(secs []SectionDoc) string {
	var sb strings.Builder
	for _, s := range secs {
		sb.WriteString(fmt.Sprintf("- %s (%s) [%s, %d chars]\n", s.ID, s.Title, s.Status, s.WordCount))
	}
	return sb.String()
}
