package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/attach"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
	"thesisloom/internal/standards"
	"thesisloom/internal/verify"
	"thesisloom/internal/writer"
)

// document.go —— v4 文档树写作。
//
// 旧路径（RunParallelDraftSwarm + buildWriterRequest）是"每章节一个固定提示词"。
// v4 把它换成：Lead 用工具决定写哪一块，WriterAgent 以「目标 + 上下文包」为输入，
// 自己读块、读附件、检索、分多次写入；提示词是通用的一份，不再按章节复制。

func sectionsToWriter(secs []SectionDoc) []writer.Section {
	out := make([]writer.Section, 0, len(secs))
	for _, s := range secs {
		out = append(out, writer.Section{
			ID: s.ID, Title: s.Title, Order: s.Order, Content: s.Content,
			Status: s.Status, WordCount: s.WordCount,
		})
	}
	return out
}

// DocumentFromBlackboard 把黑板章节解析成可自由折叠的文档树。
func DocumentFromBlackboard(bb *Blackboard) *writer.Document {
	if bb == nil {
		return writer.FromSections("", nil)
	}
	return writer.FromSections(bb.Title, sectionsToWriter(bb.Sections))
}

// LoadDocument 读取项目的文档树。
func (m *Manager) LoadDocument(slug string) (*writer.Document, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	return DocumentFromBlackboard(bb), nil
}

// SaveDocument 把文档树写回黑板章节（章节仍是唯一事实来源，导出/审稿/引用核验全部复用）。
func (m *Manager) SaveDocument(slug string, doc *writer.Document, touchStatus bool) error {
	if doc == nil {
		return fmt.Errorf("nil document")
	}
	secs := doc.ToSections()
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		byID := make(map[string]SectionDoc, len(bb.Sections))
		for _, s := range bb.Sections {
			byID[s.ID] = s
		}
		next := make([]SectionDoc, 0, len(secs))
		for _, s := range secs {
			prev, ok := byID[s.ID]
			cleanContent := SanitizeAcademicProse(s.Content)
			sec := SectionDoc{
				ID: s.ID, Title: s.Title, Order: s.Order, Content: cleanContent,
				Status: s.Status, WordCount: len([]rune(cleanContent)), UpdatedAt: nowISO(),
			}
			if ok {
				if strings.TrimSpace(sec.Content) != "" {
					// 空章校验：正文过短（截断/占位）不能算成稿，否则导出会出现空章节。
					chars := len([]rune(strings.TrimSpace(sec.Content)))
					if prev.Status == "revised" {
						sec.Status = "revised"
					} else if chars < minSectionChars {
						sec.Status = "drafting"
					} else if prev.Status == "" || prev.Status == "empty" || touchStatus {
						sec.Status = "drafted"
					} else {
						sec.Status = prev.Status
					}
				}
				if prev.Content == sec.Content {
					sec.UpdatedAt = prev.UpdatedAt
				}
			}
			next = append(next, sec)
		}
		bb.Sections = next
		bb.DocumentRevision++
		rebuildClaimsAndAudit(bb)
		return nil
	})
	if err != nil {
		return err
	}
	if bb, e := LoadBlackboard(slug); e == nil && bb != nil {
		m.offloadCompletedSections(slug, bb)
		m.publishDocument(slug, bb)
	}
	return nil
}

// publishDocument 广播文档树变化，画布据此增量刷新。
func (m *Manager) publishDocument(slug string, bb *Blackboard) {
	doc := DocumentFromBlackboard(bb)
	m.Events.Publish(events.Event{
		Project: slug, Type: "document_updated", Agent: "DocumentTree",
		Message: fmt.Sprintf("文档结构已更新：%d 节 / %d 块", doc.Stats().Sections, len(doc.Blocks)),
		Data: map[string]any{
			"revision": bb.DocumentRevision,
			"stats":    doc.Stats(),
		},
	})
}

// ApplyStructure 用模型建议的标题结构重建章节（保留已有同名章节内容）。
func (m *Manager) ApplyStructure(slug string, specs []writer.SectionSpec) []SectionDoc {
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		existing := make(map[string]SectionDoc, len(bb.Sections))
		for _, s := range bb.Sections {
			existing[strings.ToLower(strings.TrimSpace(s.Title))] = s
		}
		next := make([]SectionDoc, 0, len(specs))
		for i, sp := range specs {
			title := strings.TrimSpace(sp.Title)
			if title == "" {
				continue
			}
			id := fmt.Sprintf("sec_%02d_%s", i+1, slugID(title))
			if prev, ok := existing[strings.ToLower(title)]; ok {
				id = prev.ID
			}
			sec := SectionDoc{ID: id, Title: title, Order: i + 1, Status: "empty", UpdatedAt: nowISO()}
			if prev, ok := existing[strings.ToLower(title)]; ok {
				sec.Content = prev.Content
				sec.Status = prev.Status
				sec.WordCount = prev.WordCount
			}
			next = append(next, sec)
		}
		if len(next) > 0 {
			bb.Sections = next
			bb.DocumentRevision++
			rebuildClaimsAndAudit(bb)
		}
		return nil
	})
	bb, _ := LoadBlackboard(slug)
	if bb != nil {
		m.publishDocument(slug, bb)
		return bb.Sections
	}
	return nil
}

// ProposeStructure 让模型自由识别结构（不套固定章节模板）。
func (m *Manager) ProposeStructure(ctx context.Context, slug string, baseReq llm.CallRequest, workerModel string) ([]writer.SectionSpec, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	lang := "中文"
	if strings.TrimSpace(bb.ProfileOverride.Language) != "" {
		lang = bb.ProfileOverride.Language
	}
	combined := CombinedGroundTruthMaterials(slug, bb, 24000)
	specs, err := writer.ProposeStructure(ctx, baseReq, workerModel, bb.Title, combined, lang)
	if err != nil {
		return nil, err
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "outline_proposed", Agent: "StructureDetector",
		Message: fmt.Sprintf("识别出 %d 个章节标题", len(specs)),
	})
	return specs, nil
}

// BuildWriterPack 组装动态上下文包：材料 + 附件 + 规范 + 记忆 + 前文交接。
// extraText 可传目标章节标题等路由提示，让规范按当前章节精准注入。
func (m *Manager) BuildWriterPack(slug string, goal string, attachmentIDs []string, extraText ...string) writer.ContextPack {
	settings := appcfg.Load()
	bb, _ := LoadBlackboard(slug)
	pack := writer.ContextPack{Language: "中文"}
	if bb == nil {
		return pack
	}
	pack.Title = bb.Title
	pack.Mode = string(bb.Mode)
	if strings.TrimSpace(bb.ProfileOverride.Language) != "" {
		pack.Language = bb.ProfileOverride.Language
	}
	pack.Materials = truncateRaw(CombinedGroundTruthMaterials(slug, bb, 24000), 24000)
	pack.FactSheet = BuildProjectFactSheet(slug, bb).RenderPromptBlock()
	if settings.ConsistencyGuard {
		pack.FactLedger = BuildProjectCanonicalLedger(slug, bb).RenderPromptBlock()
	}
	ids := attachmentIDs
	if len(ids) == 0 {
		ids = bb.ActiveAttachments
	}
	if block, _ := attach.NewStore(slug).ContextBlock(ids, goal, settings.AttachmentTokens); block != "" {
		pack.Attachments = block
	}
	selectionText := goal
	if len(extraText) > 0 && strings.TrimSpace(strings.Join(extraText, " ")) != "" {
		selectionText += " " + strings.Join(extraText, " ")
	}
	standardCategories := standardCategoriesForText(bb.Mode, selectionText)
	if block, _ := standards.NewStore().RenderPromptBlockForCategories(settings.StandardsTokens, standardCategories...); block != "" {
		pack.Standards = block
	}
	var memParts []string
	if block := renderLongTermMemory(); strings.TrimSpace(block) != "" {
		memParts = append(memParts, block)
	}
	if block := m.renderProjectMemory(slug); strings.TrimSpace(block) != "" {
		memParts = append(memParts, block)
	}
	pack.Memory = strings.Join(memParts, "\n\n")
	var prior []string
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		h := bb.Handoffs[s.ID]
		line := "- " + s.Title + ": " + firstRunes(s.Content, 120)
		if strings.TrimSpace(h.Summary200) != "" {
			line = "- " + s.Title + ": " + h.Summary200
		}
		prior = append(prior, line)
	}
	pack.PriorSummaries = strings.Join(prior, "\n")
	keys := make([]string, 0, len(bb.PaperCards))
	for _, c := range bb.PaperCards {
		ck := strings.TrimSpace(c.CiteKey)
		if ck == "" {
			continue
		}
		// 携带标题与年份，杜绝 WriterAgent 凭 cite_key 盲猜导致引用张冠李戴
		entry := fmt.Sprintf("[cite:%s] (%d) %s", ck, c.Year, clipText(c.Title, 90))
		keys = append(keys, entry)
		if len(keys) >= 80 {
			break
		}
	}
	pack.CitationKeys = keys
	return pack
}

func targetSectionTitles(bb *Blackboard, doc *writer.Document, blockIDs []string) string {
	seen := map[string]bool{}
	titles := make([]string, 0, len(blockIDs))
	for _, blockID := range blockIDs {
		block := doc.FindBlock(blockID)
		if block == nil || block.SectionID == "" || seen[block.SectionID] {
			continue
		}
		seen[block.SectionID] = true
		for _, sec := range bb.Sections {
			if sec.ID == block.SectionID {
				titles = append(titles, sec.Title)
				break
			}
		}
	}
	return strings.Join(titles, " ")
}

// RunDocumentWriting 是 v4 的核心写作入口：工具驱动的文档写作会话。
func (m *Manager) RunDocumentWriting(
	ctx context.Context,
	slug, goal, constraints string,
	targets []string,
	attachmentIDs []string,
	effProf profile.WritingProfile,
	baseReq llm.CallRequest,
	workerModel string,
) (*writer.Result, error) {
	settings := appcfg.Load()
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	// 没有结构时先自由识别标题，而不是套模板
	if len(bb.Sections) == 0 {
		specs, e := m.ProposeStructure(ctx, slug, baseReq, workerModel)
		if e != nil {
			return nil, fmt.Errorf("还没有章节结构，且结构识别失败：%w", e)
		}
		m.ApplyStructure(slug, specs)
		bb, _ = LoadBlackboard(slug)
	}
	doc := DocumentFromBlackboard(bb)
	resolved := resolveWriteTargets(doc, targets)
	if len(resolved) == 0 {
		return &writer.Result{Summary: "所有块都已有正文；如需重写请指定 block_id。"}, nil
	}
	// 策略 1：当本次涉及 >=3 个独立章节且并发度 >=2 时，自动走两波并行章节写作（Wave 1 主体并发 + Wave 2 摘要/引言/结论收敛），
	// 共享 Static-First KV Cache 前缀，把整篇初稿耗时压缩 3–4×。
	if settings.Concurrency >= 2 {
		secSet := map[string]bool{}
		var targetSecIDs []string
		for _, bid := range resolved {
			if b := doc.FindBlock(bid); b != nil && b.SectionID != "" && !secSet[b.SectionID] {
				secSet[b.SectionID] = true
				targetSecIDs = append(targetSecIDs, b.SectionID)
			}
		}
		if len(targetSecIDs) >= 3 {
			res, err := m.RunParallelDocumentWriting(ctx, slug, goal, constraints, targetSecIDs, attachmentIDs, effProf, baseReq, workerModel)
			if err == nil && settings.ConsistencyGuard {
				m.RunConsistencyGuard(ctx, slug, baseReq, workerModel)
			}
			return res, err
		}
	}

	taskID := fmt.Sprintf("task_doc_%d", time.Now().UnixNano())
	m.recordTask(slug, TaskNode{
		ID: taskID, Title: "文档树写作：" + clipText(goal, 40), Kind: "draft",
		Worker: "WriterAgent", Status: "running", StartedAt: nowISO(),
	})
	m.UpsertBoardTask(slug, BoardTask{
		ID: "task_document_writer", Subject: "文档树写作", Kind: "draft",
		Status: "running", Owner: "WriterAgent", AttachmentIDs: attachmentIDs,
	})
	saID := "sa_writer_agent"
	m.startSubagent(slug, saID, "WriterAgent", "Writer", clipText(goal, 80))
	m.appendSubagentTurn(slug, saID, "architect", "请完成文档树写作任务：\n\n"+goal)
	m.touchSubagent(slug, saID, func(sa *SubagentState) { sa.CurrentTool = "document_write" })

	pack := m.BuildWriterPack(slug, goal, attachmentIDs, targetSectionTitles(bb, doc, resolved))
	store := attach.NewStore(slug)
	extraTool := func(name string, args map[string]any) string {
		switch name {
		case "read_attachment":
			id := asStrArg(args, "attachment_id")
			a, ok := store.Get(id)
			if !ok {
				return `{"ok":false,"error":"attachment not found"}`
			}
			text := store.ReadText(a)
			query := asStrArg(args, "query")
			maxChars := intArg(args["max_chars"], 4000)
			if maxChars > 12000 {
				maxChars = 12000
			}
			body := attach.Excerpt(text, query, maxChars)
			if body == "" {
				body = firstRunes(text, maxChars)
			}
			payload, _ := json.Marshal(map[string]any{
				"ok": true, "attachment_id": id, "name": a.Name, "kind": a.Kind,
				"chars": a.Chars, "content": body,
			})
			return string(payload)
		case "list_attachments":
			rows := make([]map[string]any, 0, 8)
			for _, a := range store.List() {
				row := map[string]any{"id": a.ID, "name": a.Name, "kind": a.Kind, "chars": a.Chars, "status": a.Status}
				if a.Positioning != nil {
					row["summary"] = a.Positioning.Summary
					row["use_for"] = a.Positioning.UseFor
				}
				rows = append(rows, row)
			}
			payload, _ := json.Marshal(rows)
			return fmt.Sprintf(`{"ok":true,"attachments":%s}`, string(payload))
		case "read_section":
			// 读相邻章节的已写正文，保证跨节连贯（不用把整篇塞进上下文包）
			sid := asStrArg(args, "section_id")
			for _, s := range bb.Sections {
				if s.ID != sid {
					continue
				}
				text := strings.TrimSpace(s.Content)
				if text == "" {
					return fmt.Sprintf(`{"ok":false,"error":"section %s has no content yet"}`, sid)
				}
				payload, _ := json.Marshal(map[string]any{
					"ok": true, "section_id": sid, "title": s.Title,
					"chars": len([]rune(text)), "content": firstRunes(text, 3000),
				})
				return string(payload)
			}
			return fmt.Sprintf(`{"ok":false,"error":"section not found: %s"}`, sid)
		case "search_knowledge":
			q := asStrArg(args, "query")
			topK := intArg(args["top_k"], 5)
			hits := m.retrieveEvidence(slug, bb, q, topK)
			payload, _ := json.Marshal(hitsToMaps(hits))
			return fmt.Sprintf(`{"ok":true,"count":%d,"hits":%s}`, len(hits), string(payload))
		}
		return `{"ok":false,"error":"unknown tool"}`
	}

	onBlock := func(blockID, content string) {
		if err := m.SaveDocument(slug, doc, false); err == nil {
			m.Events.Publish(events.Event{
				Project: slug, Type: "document_block", Agent: "WriterAgent",
				Message: "写入 " + blockID,
				Data:    map[string]any{"block_id": blockID, "chars": len([]rune(content))},
			})
		}
		m.touchSubagent(slug, saID, func(sa *SubagentState) {
			sa.CurrentTool = "write_block"
			sa.StepCount++
		})
	}

	res, runErr := writer.Run(ctx, &writer.Request{
		Goal: goal, Constraints: constraints, Document: doc, Targets: resolved,
		Pack: pack, BaseReq: baseReq, Model: workerModel,
		MaxSteps: settings.MaxAgentSteps, MaxOut: clampInt(settings.MaxOutputTokens, 1200, 8192),
		Timeout:   time.Duration(settings.RequestTimeout) * time.Second,
		ExtraTool: extraTool,
		ExtraToolDefs: []map[string]any{
			{
				"type": "function",
				"function": map[string]any{
					"name":        "read_attachment",
					"description": "Read an excerpt of one selected reference attachment. Use it to ground claims and numbers.",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"attachment_id": map[string]any{"type": "string"},
							"query":         map[string]any{"type": "string"},
							"max_chars":     map[string]any{"type": "integer"},
						},
						"required": []string{"attachment_id"},
					},
				},
			},
			{
				"type": "function",
				"function": map[string]any{
					"name":        "search_knowledge",
					"description": "Hybrid retrieval over local inputs and verified PaperCards; cite returned doc ids as [cite:doc_id].",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"query": map[string]any{"type": "string"},
							"top_k": map[string]any{"type": "integer"},
						},
						"required": []string{"query"},
					},
				},
			},
			{
				"type": "function",
				"function": map[string]any{
					"name":        "list_attachments",
					"description": "List reference attachments with their positioning summary, to decide which one to read.",
					"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
				},
			},
			{
				"type": "function",
				"function": map[string]any{
					"name":        "read_section",
					"description": "Read the already-written prose of another section (adjacent context for continuity). Use it before writing a section that must connect to earlier ones.",
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"section_id": map[string]any{"type": "string"},
						},
						"required": []string{"section_id"},
					},
				},
			},
		},
		OnEvent: func(kind, msg string) {
			m.Events.Publish(events.Event{
				Project: slug, Type: "writer_progress", Agent: "WriterAgent",
				Message: kind + ": " + clipText(msg, 80),
			})
		},
		OnBlockWritten: onBlock,
	})
	if runErr != nil {
		m.recordTask(slug, TaskNode{ID: taskID, Title: "文档树写作", Kind: "draft", Worker: "WriterAgent", Status: "failed", Summary: runErr.Error(), EndedAt: nowISO()})
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+runErr.Error())
		m.finishSubagent(slug, saID, "failed", clipText(runErr.Error(), 120))
		m.UpsertBoardTask(slug, BoardTask{ID: "task_document_writer", Subject: "文档树写作", Kind: "draft", Status: "failed", Owner: "WriterAgent", Result: clipText(runErr.Error(), 200)})
		return res, runErr
	}

	if err := m.SaveDocument(slug, doc, true); err != nil {
		return res, err
	}
	if settings.ConsistencyGuard {
		m.RunConsistencyGuard(ctx, slug, baseReq, workerModel)
	}
	m.recordModelUsage(slug, firstNonEmptyStr(workerModel, baseReq.Model), ModelRoleExecutor, res.Tokens, 0, res.CostUSD)
	fresh, _ := LoadBlackboard(slug)
	if fresh != nil {
		for _, s := range fresh.Sections {
			if strings.TrimSpace(s.Content) == "" {
				continue
			}
			m.verifySectionCitations(slug, fresh, s.ID, s.Content)
			m.SaveHandoff(slug, BuildHandoff(s, s.Content))
		}
		m.offloadCompletedSections(slug, fresh)
	}
	m.recordTask(slug, TaskNode{
		ID: taskID, Title: "文档树写作：" + clipText(goal, 40), Kind: "draft", Worker: "WriterAgent",
		Status: "done", Summary: fmt.Sprintf("写入 %d 块 / %d 步", res.Applied, res.Steps), EndedAt: nowISO(),
	})
	answer := strings.TrimSpace(res.Summary)
	if answer == "" {
		answer = fmt.Sprintf("已完成 %d 块写入（%d 步）。", res.Applied, res.Steps)
	}
	m.appendSubagentTurn(slug, saID, "subagent", answer)
	m.finishSubagent(slug, saID, "done", clipText(res.Summary, 160))
	m.UpsertBoardTask(slug, BoardTask{ID: "task_document_writer", Subject: "文档树写作", Kind: "draft", Status: "done", Owner: "WriterAgent", Result: clipText(res.Summary, 200)})
	if res.Applied > 0 {
		// 记录附件被这次写作任务用过（附件卡片 used_by 字段，避免重复挑选）
		m.markAttachmentsUsed(slug, attachmentIDs, "task:"+taskID)
		m.appendEpisodic(slug, EpisodicEntry{Kind: "milestone", Summary: fmt.Sprintf("文档树写作：%d 块 / %d 步", res.Applied, res.Steps)})
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "document_updated", Agent: "WriterAgent",
		Message: "写作完成：" + clipText(res.Summary, 120),
	})
	_ = effProf
	return res, nil
}

// minSectionChars 是「算作成稿」的最小正文长度，用来拦住被截断的空章节。
const minSectionChars = 120

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func resolveWriteTargets(doc *writer.Document, targets []string) []string {
	if doc == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, t := range targets {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if doc.FindBlock(t) != nil {
			add(t)
			continue
		}
		for _, id := range doc.SectionBlocks(t) {
			add(id)
		}
	}
	if len(out) == 0 {
		for _, id := range doc.EmptyTargets() {
			add(id)
		}
	}
	if len(out) == 0 {
		for _, b := range doc.Blocks {
			if b.Level == 1 {
				for _, id := range doc.SectionBlocks(b.SectionID) {
					add(id)
				}
				break
			}
		}
	}
	return out
}

func asStrArg(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok2 := v.(string); ok2 {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func slugID(s string) string {
	r := []rune(strings.ToLower(strings.TrimSpace(s)))
	var sb strings.Builder
	for _, c := range r {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			sb.WriteRune(c)
		case c >= 0x4e00 && c <= 0x9fff:
			sb.WriteRune(c)
		}
		if len([]rune(sb.String())) >= 12 {
			break
		}
	}
	if sb.Len() == 0 {
		return "s"
	}
	return sb.String()
}

// EvaluateManuscriptGate 对项目当前最新文稿执行确定性完备性与逻辑门禁检查。
func (m *Manager) EvaluateManuscriptGate(slug string) verify.GateReport {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return verify.GateReport{}
	}
	fs := BuildProjectFactSheet(slug, bb)
	secs := make([]verify.SectionInput, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		secs = append(secs, verify.SectionInput{ID: s.ID, Title: s.Title, Content: s.Content})
	}
	return verify.VerifyManuscriptGate(secs, fs)
}

func safeApplied(res *writer.Result) int {
	if res == nil {
		return 0
	}
	return res.Applied
}
