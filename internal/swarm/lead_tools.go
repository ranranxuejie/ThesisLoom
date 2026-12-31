package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/attach"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
	"thesisloom/internal/standards"
	"thesisloom/internal/writer"
)

func leadArchitectTools() []map[string]any {
	fn := func(name, desc string, props map[string]any, req []string) map[string]any {
		return map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        name,
				"description": desc,
				"parameters": map[string]any{
					"type":       "object",
					"properties": props,
					"required":   req,
				},
			},
		}
	}
	baseTools := []map[string]any{
		fn("save_writing_preference", "Persist a user writing preference, style constraint, forbidden phrase, target venue, or terminology rule so future turns and new chats remember it automatically.", map[string]any{
			"rule":         map[string]any{"type": "string", "description": "Writing rule or stylistic preference to remember permanently."},
			"scope":        map[string]any{"type": "string", "enum": []string{"global", "project"}},
			"target_venue": map[string]any{"type": "string"},
			"tone":         map[string]any{"type": "string"},
			"language":     map[string]any{"type": "string"},
		}, []string{"rule"}),
		fn("set_paper_mode", "Switch manuscript lifecycle mode between drafting (初稿撰写), revision (大修改稿/Rebuttal), and polish (终稿小幅润色).", map[string]any{
			"mode": map[string]any{"type": "string", "enum": []string{"drafting", "revision", "polish"}},
		}, []string{"mode"}),
		fn("update_outline", "Create or update paper outline sections.", map[string]any{
			"title": map[string]any{"type": "string"},
			"sections": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":    map[string]any{"type": "string"},
						"title": map[string]any{"type": "string"},
					},
					"required": []string{"id", "title"},
				},
			},
		}, []string{"sections"}),
		fn("run_deep_research", "Search arXiv + OpenAlex + Semantic Scholar with citation snowballing and extract structured PaperCards.", map[string]any{
			"query":    map[string]any{"type": "string"},
			"limit":    map[string]any{"type": "integer"},
			"snowball": map[string]any{"type": "boolean"},
		}, []string{"query"}),
		fn("draft_sections", "Dispatch parallel SectionWriter workers to write or update specified sections (empty list = all sections). Strictly preserves user experimental data.", map[string]any{
			"section_ids":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"instruction":    map[string]any{"type": "string"},
			"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Reference attachments to carry into this drafting task (ids from list_attachments)."},
		}, []string{"instruction"}),
		fn("propose_section_patch", "Propose ONE atomic surgical Diff patch (pending user Accept/Reject) for a single contiguous excerpt (`selected_quote` must appear verbatim in the current section). IMPORTANT: To modify two separate places in the same section, make two separate propose_section_patch calls rather than cramming multiple fixes into one selected_quote.", map[string]any{
			"section_id":     map[string]any{"type": "string"},
			"selected_quote": map[string]any{"type": "string"},
			"instruction":    map[string]any{"type": "string"},
			"rebuttal_reply": map[string]any{"type": "string"},
			"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Reference attachments that ground this patch (ids from list_attachments)."},
		}, []string{"section_id", "instruction"}),
		fn("run_peer_review", "Launch 2-4 dynamic specialized peer-reviewers (method/math, claim-data fidelity, experimental fairness/stats, narrative/citations) plus Meta-Summary & Rebuttal draft.", map[string]any{}, nil),
		fn("insert_figure_placeholder", "Insert a structured figure placeholder block into a manuscript section when the user has not prepared the figure yet. Clearly specifies what figure belongs here (modules, axes, data comparisons) AND provides a ready-to-use AI image generation prompt (no SVG/Mermaid).", map[string]any{
			"section_id":      map[string]any{"type": "string", "description": "Target section id where the figure placeholder should be placed (e.g. method, experiments)."},
			"figure_id":       map[string]any{"type": "string", "description": "Figure label such as Fig. 1 or Fig. 2."},
			"caption":         map[string]any{"type": "string", "description": "Academic figure caption."},
			"what_to_put":     map[string]any{"type": "string", "description": "Clear instructions telling the user exactly what visual content, modules, axes, or experimental comparisons should be placed here."},
			"ai_image_prompt": map[string]any{"type": "string", "description": "Detailed, copy-ready prompt for an AI image generator (Nano Banana / Midjourney / Scientific Figure AI) to generate this figure."},
		}, []string{"section_id", "figure_id", "caption", "what_to_put", "ai_image_prompt"}),
		fn("set_paper_title", "Finalize or refine the paper title AFTER drafting the manuscript, updating both the blackboard and the paper canvas document tree.", map[string]any{
			"title":     map[string]any{"type": "string", "description": "Final publication-grade paper title."},
			"rationale": map[string]any{"type": "string", "description": "Brief rationale for why this title best captures the completed paper's core contribution."},
		}, []string{"title"}),
		fn("spawn_custom_subagent", "Dynamically design and launch a specialized subagent with a custom role and system prompt (NOT restricted to built-in roles). Use this whenever a task benefits from dedicated deep reasoning, e.g., Code-to-Math Analyst, Formula Verifier, Ablation Storyteller, Cross-Paper Contrast Reviewer, or Academic Style Editor.", map[string]any{
			"role":              map[string]any{"type": "string", "description": "Custom specialist role name (e.g. 'CodeToMathAnalyst', 'AblationNarrator', 'StyleEditor')."},
			"system_prompt":     map[string]any{"type": "string", "description": "Tailored system prompt defining this subagent's expertise and output contract."},
			"task":              map[string]any{"type": "string", "description": "Concrete task and deliverable for this subagent."},
			"attachment_ids":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional subset of attachment ids; leave empty to automatically pass all ready attachments."},
			"max_output_tokens": map[string]any{"type": "integer", "description": "Optional max output tokens for this subagent."},
		}, []string{"role", "task"}),
		fn("audit_consistency", "Audit numeric values across all drafted sections against user raw experimental results.", map[string]any{}, nil),
		fn("query_knowledge_base", "Hybrid BM25 + dense retrieval over the project's local inputs and verified PaperCards. Returns doc_id + snippet; cite using [cite:doc_id]. Call this BEFORE asserting literature claims.", map[string]any{
			"query": map[string]any{"type": "string"},
			"top_k": map[string]any{"type": "integer"},
		}, []string{"query"}),
		fn("read_draft_section", "Read the exact text of an already-written section (optionally a line range) from the offloaded artifact. Use it to stay consistent with prior sections instead of guessing.", map[string]any{
			"section_id": map[string]any{"type": "string"},
			"line_start": map[string]any{"type": "integer"},
			"line_end":   map[string]any{"type": "integer"},
		}, []string{"section_id"}),
		fn("search_claims", "Search the claim-evidence graph (verified/weak/unverified claims) to reuse existing claims or avoid contradicting them.", map[string]any{
			"query": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, []string{"query"}),
		fn("search_past_decisions", "Search past decisions: episodic memory (patch accept/reject, review rounds), earlier chat turns and finished task results. Use before changing something that was already decided.", map[string]any{
			"query": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, []string{"query"}),
		fn("search_memory", "Search long-term user preferences, pitfall rules and project memory before assuming a convention.", map[string]any{
			"query": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, []string{"query"}),
		fn("write_paper", "Write the paper as a document tree through an agentic writer. You give the GOAL and constraints; the writer reads blocks/attachments itself and writes block by block. Use this instead of dumping prose in chat. Empty targets = every block that is still empty.", map[string]any{
			"goal":           map[string]any{"type": "string", "description": "What this writing pass must achieve, in your own words (not a fixed template)."},
			"constraints":    map[string]any{"type": "string", "description": "Scope, length, what to preserve, what to avoid."},
			"targets":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Block ids or section ids; empty = all empty blocks."},
			"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Reference attachments this pass should use."},
		}, []string{"goal"}),
		fn("read_document", "Read the document outline, one block, or one section. Call before editing so you never overwrite text you have not read.", map[string]any{
			"block_id":   map[string]any{"type": "string"},
			"section_id": map[string]any{"type": "string"},
			"mode":       map[string]any{"type": "string", "enum": []string{"outline", "block", "section"}},
		}, nil),
		fn("edit_document", "Edit the document tree directly: replace_block / append_paragraph / insert_heading / add_section / rename_section / delete_block. Headings are detected freely from the text, so you can restructure at any time.", map[string]any{
			"op":             map[string]any{"type": "string", "enum": []string{"replace_block", "append_paragraph", "insert_heading", "add_section", "rename_section", "delete_block"}},
			"block_id":       map[string]any{"type": "string"},
			"section_id":     map[string]any{"type": "string"},
			"after_block_id": map[string]any{"type": "string"},
			"title":          map[string]any{"type": "string"},
			"text":           map[string]any{"type": "string"},
			"level":          map[string]any{"type": "integer"},
		}, []string{"op"}),
		fn("detect_structure", "Detect the paper's heading structure freely from the materials/draft (no fixed template). apply=true writes it into the canvas.", map[string]any{
			"apply": map[string]any{"type": "boolean"},
		}, nil),
		fn("list_attachments", "List reference attachments uploaded by the user with their positioning summary, so you can decide which ones to attach to this task.", map[string]any{}, nil),
		fn("read_attachment", "Read an excerpt of one reference attachment (grounding for claims and numbers).", map[string]any{
			"attachment_id": map[string]any{"type": "string"},
			"query":         map[string]any{"type": "string"},
			"max_chars":     map[string]any{"type": "integer"},
		}, []string{"attachment_id"}),
		fn("describe_attachment", "Generate/refresh the model positioning description for one attachment (what it is, what it supports, where to locate facts).", map[string]any{
			"attachment_id": map[string]any{"type": "string"},
		}, []string{"attachment_id"}),
		fn("set_active_attachments", "Choose which attachments are carried into the current task context.", map[string]any{
			"attachment_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, []string{"attachment_ids"}),
		fn("list_standards", "List the writing standards / routines library (imported skills, paper routines, venue rules) with enabled state.", map[string]any{}, nil),
		fn("read_standard", "Read the full text of one writing standard by id.", map[string]any{
			"standard_id": map[string]any{"type": "string"},
		}, []string{"standard_id"}),
		fn("update_plan", "Create or update the explicit multi-step research & writing plan shown to the user. Always call this first for complex tasks (e.g., codebase analysis -> literature search -> outline -> parallel drafting -> consistency audit) and update step statuses as you progress.", map[string]any{
			"steps": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":     map[string]any{"type": "string"},
						"title":  map[string]any{"type": "string"},
						"status": map[string]any{"type": "string", "enum": []string{"pending", "running", "done", "failed"}},
						"detail": map[string]any{"type": "string"},
					},
					"required": []string{"title", "status"},
				},
			},
		}, []string{"steps"}),
		fn("list_local_files", "List files in a local codebase or experiment directory provided by the user (e.g., model.py, train_eval.py, results/*.json). Use this to inspect the user's implementation before summarizing methods or designing the paper outline.", map[string]any{
			"path":      map[string]any{"type": "string", "description": "Absolute or workspace-relative path to the local directory or file."},
			"max_depth": map[string]any{"type": "integer", "description": "Maximum directory traversal depth (default 4, max 8)."},
		}, []string{"path"}),
		fn("read_local_file", "Read a local source code, config, or experiment result file with line numbers. Use this to extract exact model architecture, equations, hyperparameters, and metrics directly from the user's codebase.", map[string]any{
			"path":       map[string]any{"type": "string", "description": "Absolute path to the file to read."},
			"start_line": map[string]any{"type": "integer", "description": "1-based start line (default 1)."},
			"end_line":   map[string]any{"type": "integer", "description": "1-based end line (inclusive, max 800 lines per call)."},
		}, []string{"path"}),
	}
	// v4.5: Python verification, publication figure engine, metadata & dynamic venue templates
	return append(baseTools, leadArchitectV45Tools(fn)...)
}

// leadToolNames 返回当前可见工具名，用于按可见性渲染 tool guidance 段。
func leadToolNames() []string {
	return []string{
		"save_writing_preference", "set_paper_mode", "update_outline",
		"run_deep_research", "draft_sections", "propose_section_patch",
		"run_peer_review", "insert_figure_placeholder", "set_paper_title", "spawn_custom_subagent", "audit_consistency",
		"query_knowledge_base", "read_draft_section",
		"search_claims", "search_past_decisions", "search_memory",
		"write_paper", "read_document", "edit_document", "detect_structure",
		"list_attachments", "read_attachment", "describe_attachment", "set_active_attachments",
		"list_standards", "read_standard",
		"update_plan", "list_local_files", "read_local_file",
		"run_python_script", "generate_python_figure", "update_paper_metadata", "build_venue_template",
		"translate_manuscript", "process_annotations", "ask_user_clarification", "run_model_meeting",
	}
}

func (m *Manager) executeLeadTool(
	ctx context.Context,
	slug string,
	name string,
	args map[string]any,
	effProf *profile.WritingProfile,
	baseReq llm.CallRequest,
	workerModel string,
	ov RuntimeOverrides,
) string {
	if args == nil {
		args = map[string]any{}
	}
	strArg := func(k, def string) string {
		if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
		return def
	}

	switch name {
	case "save_writing_preference":
		rule := strArg("rule", "")
		scope := strArg("scope", "global")
		venue := strArg("target_venue", "")
		tone := strArg("tone", "")
		lang := strArg("language", "")
		applyFn := func(p *profile.WritingProfile) {
			if rule != "" {
				p.CustomRules = mergeStr(p.CustomRules, rule)
			}
			if venue != "" {
				p.TargetVenue = venue
			}
			if tone != "" {
				p.Tone = tone
			}
			if lang != "" {
				p.Language = lang
			}
		}
		if scope == "project" {
			_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
				applyFn(&bb.ProfileOverride)
				return nil
			})
		} else {
			gp := profile.LoadGlobal()
			applyFn(&gp)
			_ = profile.SaveGlobal(gp)
		}
		*effProf = profile.LoadGlobal()
		if bb, err := LoadBlackboard(slug); err == nil {
			*effProf = profile.Merge(*effProf, bb.ProfileOverride)
		}
		// 同步写入长期记忆库：右栏记忆面板、跨项目召回与冲突消解都依赖它。
		if rule != "" {
			m.saveConfirmedRule(rule, "semantic_preference", "general", slug, true)
		}
		m.Events.Publish(events.Event{Project: slug, Type: "profile_updated", Agent: "LeadArchitect", Message: "已持久化写作规范: " + rule})
		return fmt.Sprintf(`{"ok":true,"scope":%q,"saved_rule":%q}`, scope, rule)

	case "set_paper_mode":
		mode := NormalizePaperMode(strArg("mode", "drafting"))
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			bb.Mode = mode
			return nil
		})
		m.Events.Publish(events.Event{Project: slug, Type: "mode_changed", Agent: "LeadArchitect", Message: "切换阶段模式: " + string(mode)})
		return fmt.Sprintf(`{"ok":true,"mode":%q}`, mode)

	case "update_outline":
		newTitle := strArg("title", "")
		rawSecs, _ := args["sections"].([]any)
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			if newTitle != "" {
				bb.Title = newTitle
			}
			if len(rawSecs) > 0 {
				existing := make(map[string]SectionDoc)
				for _, s := range bb.Sections {
					existing[s.ID] = s
				}
				var next []SectionDoc
				for idx, it := range rawSecs {
					if sm, ok := it.(map[string]any); ok {
						id, _ := sm["id"].(string)
						title, _ := sm["title"].(string)
						if id == "" || title == "" {
							continue
						}
						doc := existing[id]
						doc.ID = id
						doc.Title = title
						doc.Order = idx + 1
						if doc.Status == "" {
							doc.Status = "empty"
						}
						doc.UpdatedAt = nowISO()
						next = append(next, doc)
					}
				}
				if len(next) > 0 {
					bb.Sections = next
				}
			}
			return nil
		})
		return `{"ok":true,"message":"outline updated"}`

	case "write_paper":
		goal := strArg("goal", "Write the next part of the paper from the user's materials.")
		constraints := strArg("constraints", "")
		var targets []string
		if raw, ok := args["targets"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					targets = append(targets, strings.TrimSpace(s))
				}
			}
		}
		var attIDs []string
		if raw, ok := args["attachment_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					attIDs = append(attIDs, strings.TrimSpace(s))
				}
			}
		}
		m.SyncAttachments(slug)
		res, err := m.RunDocumentWriting(ctx, slug, goal, constraints, targets, attIDs, *effProf, baseReq, workerModel)
		gate := m.EvaluateManuscriptGate(slug)
		if err != nil {
			payload, _ := json.Marshal(map[string]any{
				"ok": false, "error": err.Error(), "applied_blocks": safeApplied(res),
				"empty_sections": gate.EmptySections, "truncated_sections": gate.TruncatedSections,
				"directional_issues": gate.DirectionalIssues, "missing_figures": gate.MissingFigures,
			})
			return string(payload)
		}
		okFlag := len(res.Errors) == 0 && len(gate.TruncatedSections) == 0
		payload, _ := json.Marshal(map[string]any{
			"ok": okFlag, "applied_blocks": res.Applied, "steps": res.Steps,
			"summary": res.Summary, "tokens": res.Tokens, "errors": res.Errors,
			"empty_sections": gate.EmptySections, "truncated_sections": gate.TruncatedSections,
			"directional_issues": gate.DirectionalIssues, "missing_figures": gate.MissingFigures,
		})
		return string(payload)

	case "read_document":
		doc, err := m.LoadDocument(slug)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		blockID := strArg("block_id", "")
		sectionID := strArg("section_id", "")
		if blockID != "" {
			b := doc.FindBlock(blockID)
			if b == nil {
				return `{"ok":false,"error":"block not found"}`
			}
			payload, _ := json.Marshal(map[string]any{
				"ok": true, "block_id": b.ID, "level": b.Level, "title": b.Title,
				"content": firstRunes(b.Content, 6000), "word_count": b.WordCount,
			})
			return string(payload)
		}
		if sectionID != "" {
			for _, s := range doc.ToSections() {
				if s.ID == sectionID {
					payload, _ := json.Marshal(map[string]any{
						"ok": true, "section_id": s.ID, "title": s.Title,
						"content": firstRunes(s.Content, 8000), "word_count": s.WordCount, "status": s.Status,
					})
					return string(payload)
				}
			}
			return `{"ok":false,"error":"section not found"}`
		}
		payload, _ := json.Marshal(map[string]any{"ok": true, "outline": doc.Outline(), "stats": doc.Stats()})
		return string(payload)

	case "edit_document":
		doc, err := m.LoadDocument(slug)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		op := strArg("op", "")
		blockID := strArg("block_id", "")
		sectionIDArg := strArg("section_id", "")
		// 允许只给 section_id：追加写该节最后一个正文块，替换写第一个正文块
		if blockID == "" && sectionIDArg != "" {
			ids := doc.SectionBlocks(sectionIDArg)
			if len(ids) > 0 {
				if op == "replace_block" {
					blockID = ids[0]
				} else {
					blockID = ids[len(ids)-1]
				}
			}
		}
		text := strArg("text", "")
		ok := false
		switch op {
		case "replace_block":
			ok = doc.ApplyBlock(blockID, text)
		case "append_paragraph":
			ok = doc.AppendParagraph(blockID, text)
		case "insert_heading":
			after := strArg("after_block_id", blockID)
			level := intArg(args["level"], 2)
			_, ok = doc.InsertHeading(after, strArg("title", "新小节"), level)
		case "add_section":
			id := doc.AddSection(strArg("title", "新章节"))
			if strings.TrimSpace(text) != "" {
				for _, bid := range doc.SectionBlocks(id) {
					doc.ApplyBlock(bid, text)
					break
				}
			}
			ok = true
		case "rename_section":
			sectionID := strArg("section_id", "")
			title := strArg("title", "")
			for i := range doc.Blocks {
				if doc.Blocks[i].Level == 1 && doc.Blocks[i].SectionID == sectionID {
					doc.Blocks[i].Title = title
					ok = true
					break
				}
			}
		case "delete_block":
			next := make([]writer.Block, 0, len(doc.Blocks))
			for _, b := range doc.Blocks {
				if b.ID == blockID && b.Level != 1 {
					ok = true
					continue
				}
				next = append(next, b)
			}
			doc.Blocks = next
			doc.Reindex()
		}
		if !ok {
			return `{"ok":false,"error":"operation not applied (check block_id / section_id)"}`
		}
		if err := m.SaveDocument(slug, doc, true); err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"op":%q,"blocks":%d}`, op, len(doc.Blocks))

	case "detect_structure":
		specs, err := m.ProposeStructure(ctx, slug, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		apply, _ := args["apply"].(bool)
		if apply {
			m.ApplyStructure(slug, specs)
		}
		payload, _ := json.Marshal(specs)
		return fmt.Sprintf(`{"ok":true,"applied":%v,"sections":%s}`, apply, string(payload))

	case "list_attachments":
		return attachmentToolResult(attach.NewStore(slug).List())

	case "read_attachment":
		id := strArg("attachment_id", "")
		store := attach.NewStore(slug)
		a, ok := store.Get(id)
		if !ok {
			return `{"ok":false,"error":"attachment not found"}`
		}
		text := store.ReadText(a)
		if strings.TrimSpace(text) == "" {
			return `{"ok":false,"error":"attachment has no extractable text"}`
		}
		maxChars := intArg(args["max_chars"], 24000)
		if maxChars > 64000 {
			maxChars = 64000
		}
		body := attach.Excerpt(text, strArg("query", ""), maxChars)
		if body == "" {
			body = firstRunes(text, maxChars)
		}
		payload, _ := json.Marshal(map[string]any{
			"ok": true, "attachment_id": id, "name": a.Name, "chars": a.Chars, "content": body,
		})
		return string(payload)

	case "describe_attachment":
		a, err := m.DescribeAttachment(ctx, slug, strArg("attachment_id", ""), baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		payload, _ := json.Marshal(map[string]any{"ok": true, "attachment": a})
		return string(payload)

	case "set_active_attachments":
		var ids []string
		if raw, ok := args["attachment_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 {
					ids = append(ids, s)
				}
			}
		}
		active := m.SetActiveAttachments(slug, ids)
		payload, _ := json.Marshal(active)
		return fmt.Sprintf(`{"ok":true,"active":%s}`, string(payload))

	case "list_standards":
		return standardsToolResult()

	case "read_standard":
		it, ok := standards.NewStore().Get(strArg("standard_id", ""))
		if !ok {
			return `{"ok":false,"error":"standard not found"}`
		}
		payload, _ := json.Marshal(map[string]any{
			"ok": true, "id": it.ID, "name": it.Name, "category": it.Category,
			"enabled": it.Enabled, "content": it.Content,
		})
		return string(payload)
	}
	return m.executeLeadToolSwarm(ctx, slug, name, args, strArg, effProf, baseReq, workerModel, ov)
}

func (m *Manager) executeLeadToolSwarm(
	ctx context.Context,
	slug string,
	name string,
	args map[string]any,
	strArg func(string, string) string,
	effProf *profile.WritingProfile,
	baseReq llm.CallRequest,
	workerModel string,
	ov RuntimeOverrides,
) string {
	switch name {
	case "run_deep_research":
		query := strArg("query", "")
		limit := 6
		if f, ok := args["limit"].(float64); ok && int(f) > 0 {
			limit = int(f)
		}
		snowball, _ := args["snowball"].(bool)
		added, err := m.RunDeepResearchSwarm(ctx, slug, query, limit, snowball, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"added_paper_cards":%d,"query":%q}`, added, query)

	case "draft_sections":
		var ids []string
		if rawIDs, ok := args["section_ids"].([]any); ok {
			for _, x := range rawIDs {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					ids = append(ids, strings.TrimSpace(s))
				}
			}
		}
		var attIDs []string
		if rawAtt, ok := args["attachment_ids"].([]any); ok {
			for _, x := range rawAtt {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					attIDs = append(attIDs, strings.TrimSpace(s))
				}
			}
		}
		inst := strArg("instruction", "Draft clearly and faithfully from provided results.")
		// v4：不再按章节套固定提示词，统一走文档树写作 agent
		res, err := m.RunDocumentWriting(ctx, slug, inst, "严格保留用户实验数据，不得改写数字。", ids, attIDs, *effProf, baseReq, workerModel)
		gate := m.EvaluateManuscriptGate(slug)
		if err != nil {
			payload, _ := json.Marshal(map[string]any{
				"ok": false, "error": err.Error(), "updated_blocks": safeApplied(res),
				"empty_sections": gate.EmptySections, "truncated_sections": gate.TruncatedSections,
				"directional_issues": gate.DirectionalIssues,
			})
			return string(payload)
		}
		okFlag := len(res.Errors) == 0 && len(gate.TruncatedSections) == 0
		payload, _ := json.Marshal(map[string]any{
			"ok": okFlag, "updated_blocks": res.Applied, "summary": clipText(res.Summary, 200),
			"errors": res.Errors, "empty_sections": gate.EmptySections,
			"truncated_sections": gate.TruncatedSections, "directional_issues": gate.DirectionalIssues,
			"missing_figures": gate.MissingFigures,
		})
		return string(payload)

	case "propose_section_patch":
		secID := strArg("section_id", "intro")
		quote := strArg("selected_quote", "")
		inst := strArg("instruction", "Refine academic expression faithfully.")
		reb := strArg("rebuttal_reply", "")
		var attIDs []string
		if rawAtt, ok := args["attachment_ids"].([]any); ok {
			for _, x := range rawAtt {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					attIDs = append(attIDs, strings.TrimSpace(s))
				}
			}
		}
		p, err := m.RunSurgicalPatchWorker(ctx, slug, secID, quote, inst, "", reb, attIDs, *effProf, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"patch_id":%q,"section_id":%q,"status":"pending"}`, p.ID, p.SectionID)

	case "run_peer_review":
		round, err := m.RunPeerReviewSwarm(ctx, slug, *effProf, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"round":%d,"meta_summary":%q}`, round.Round, round.MetaSummary)

	case "insert_figure_placeholder":
		secID := strArg("section_id", "method")
		figID := strArg("figure_id", "Fig. 1")
		caption := strArg("caption", "Figure Caption")
		whatToPut := strArg("what_to_put", "")
		aiPrompt := strArg("ai_image_prompt", "")
		placeholder := fmt.Sprintf(
			"> **[图片占位符 · %s] %s**\n>\n> - **建议放置内容**：%s\n> - **AI 绘图提示词（可直接复制生成）**：`%s`",
			figID, caption, whatToPut, aiPrompt,
		)
		marker := fmt.Sprintf("[图片占位符 · %s]", figID)
		// 单写路径 + 幂等去重：只更新 Blackboard 目标章节（绝不双写导致重复占位符）
		updated := false
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			for i := range bb.Sections {
				if bb.Sections[i].ID == secID || strings.EqualFold(bb.Sections[i].Title, secID) {
					if strings.Contains(bb.Sections[i].Content, marker) {
						updated = true
						return nil
					}
					bb.Sections[i].Content = strings.TrimSpace(bb.Sections[i].Content) + "\n\n" + placeholder + "\n"
					bb.Sections[i].WordCount = len([]rune(bb.Sections[i].Content))
					updated = true
					break
				}
			}
			stripBrokenLocalFigureLinks(bb, projectDirOf(slug))
			return nil
		})
		if updated {
			if bb, e := LoadBlackboard(slug); e == nil && bb != nil {
				m.publishDocument(slug, bb)
			}
		}
		return fmt.Sprintf(`{"ok":true,"figure_id":%q,"section_id":%q,"inserted":%v}`, figID, secID, updated)

	case "set_paper_title":
		newTitle := strArg("title", "")
		rationale := strArg("rationale", "")
		if newTitle == "" {
			return `{"ok":false,"error":"title is required"}`
		}
		missingFigures := []int(nil)
		_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
			stripBrokenLocalFigureLinks(cur, projectDirOf(slug))
			missingFigures = missingFigureNumbers(cur)
			return nil
		})
		if len(missingFigures) > 0 {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, figureNudgeMessage(missingFigures))
		}
		if doc, err := m.LoadDocument(slug); err == nil && doc != nil {
			doc.Title = newTitle
			_ = m.SaveDocument(slug, doc, true)
		}
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			bb.Title = newTitle
			return nil
		})
		m.Events.Publish(events.Event{
			Project: slug, Type: "document_updated", Agent: "LeadArchitect",
			Message: "已定稿论文题目：" + newTitle,
			Data:    map[string]any{"title": newTitle, "rationale": rationale},
		})
		return fmt.Sprintf(`{"ok":true,"title":%q,"rationale":%q}`, newTitle, rationale)

	case "spawn_custom_subagent":
		role := strArg("role", "SpecialistAgent")
		sysPrompt := strArg("system_prompt", "")
		task := strArg("task", "")
		maxOut := intArg(args["max_output_tokens"], 0)
		var attIDs []string
		if rawAtt, ok := args["attachment_ids"].([]any); ok {
			for _, x := range rawAtt {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					attIDs = append(attIDs, strings.TrimSpace(s))
				}
			}
		}
		resText, err := m.RunCustomSubagent(ctx, slug, role, sysPrompt, task, attIDs, maxOut, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		payload, _ := json.Marshal(map[string]any{"ok": true, "role": role, "output": resText})
		return string(payload)

	case "audit_consistency":
		issues, err := m.RunAuditWorker(slug)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		b, _ := json.Marshal(issues)
		return fmt.Sprintf(`{"ok":true,"issue_count":%d,"issues":%s}`, len(issues), string(b))

	case "query_knowledge_base":
		query := strArg("query", "")
		topK := 5
		if f, ok := args["top_k"].(float64); ok && int(f) > 0 {
			topK = int(f)
		}
		bb, _ := LoadBlackboard(slug)
		hits := m.retrieveEvidence(slug, bb, query, topK)
		payload, _ := json.Marshal(hitsToMaps(hits))
		return fmt.Sprintf(`{"ok":true,"count":%d,"hits":%s}`, len(hits), string(payload))

	case "read_draft_section":
		sid := strArg("section_id", "")
		lineStart, lineEnd := 0, 0
		if f, ok := args["line_start"].(float64); ok {
			lineStart = int(f)
		}
		if f, ok := args["line_end"].(float64); ok {
			lineEnd = int(f)
		}
		txt, found := m.readOffloadedSection(slug, sid, lineStart, lineEnd)
		if !found {
			if bb, e := LoadBlackboard(slug); e == nil && bb != nil {
				for _, s := range bb.Sections {
					if s.ID == sid && strings.TrimSpace(s.Content) != "" {
						txt, found = s.Content, true
						break
					}
				}
			}
		}
		if !found {
			return fmt.Sprintf(`{"ok":false,"error":"section %s has no readable content yet"}`, sid)
		}
		// 默认只回前 2500 字，避免整章反复读入把上下文打爆；需要更多用行范围精确读取
		budget := 2500
		truncated := false
		if len([]rune(txt)) > budget {
			truncated = true
		}
		payload, _ := json.Marshal(map[string]any{
			"section_id": sid,
			"chars":      len([]rune(txt)),
			"content":    firstRunes(txt, budget),
			"truncated":  truncated,
			"hint":       "如需更多内容，请用 line_start/line_end 精确读取指定行范围；不要重复整章读取。",
		})
		return string(payload)

	case "search_claims":
		query := strArg("query", "")
		limit := intArg(args["limit"], 5)
		bb, _ := LoadBlackboard(slug)
		rows := m.searchClaims(bb, query, limit)
		payload, _ := json.Marshal(rows)
		return fmt.Sprintf(`{"ok":true,"count":%d,"claims":%s}`, len(rows), string(payload))

	case "search_past_decisions":
		query := strArg("query", "")
		limit := intArg(args["limit"], 5)
		bb, _ := LoadBlackboard(slug)
		rows := m.searchPastDecisions(slug, bb, query, limit)
		payload, _ := json.Marshal(rows)
		return fmt.Sprintf(`{"ok":true,"count":%d,"decisions":%s}`, len(rows), string(payload))

	case "search_memory":
		query := strArg("query", "")
		limit := intArg(args["limit"], 5)
		rows := m.searchMemory(slug, query, limit)
		payload, _ := json.Marshal(rows)
		return fmt.Sprintf(`{"ok":true,"count":%d,"memory":%s}`, len(rows), string(payload))

	case "update_plan":
		rawSteps, _ := args["steps"].([]any)
		steps := make([]PlanStep, 0, len(rawSteps))
		for i, item := range rawSteps {
			mp, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id := strings.TrimSpace(fmt.Sprint(mp["id"]))
			if id == "" || id == "<nil>" {
				id = fmt.Sprintf("plan_%d", i+1)
			}
			title := strings.TrimSpace(fmt.Sprint(mp["title"]))
			status := strings.TrimSpace(fmt.Sprint(mp["status"]))
			if status == "" || status == "<nil>" {
				status = "pending"
			}
			detail := strings.TrimSpace(fmt.Sprint(mp["detail"]))
			if detail == "<nil>" {
				detail = ""
			}
			if title != "" && title != "<nil>" {
				steps = append(steps, PlanStep{ID: id, Title: title, Status: status, Detail: detail})
			}
		}
		if len(steps) > 0 {
			_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
				bb.Plan = steps
				return nil
			})
			m.Events.Publish(events.Event{Project: slug, Type: "plan_updated", Agent: "LeadArchitect", Message: fmt.Sprintf("更新执行计划（%d 步）", len(steps)), Data: map[string]any{"plan": steps}})
		}
		return fmt.Sprintf(`{"ok":true,"step_count":%d}`, len(steps))

	case "list_local_files":
		res := execListLocalFiles(strArg("path", ""), intArg(args["max_depth"], 4))
		payload, _ := json.Marshal(res)
		return string(payload)

	case "read_local_file":
		res := execReadLocalFile(strArg("path", ""), intArg(args["start_line"], 1), intArg(args["end_line"], 0))
		payload, _ := json.Marshal(res)
		return string(payload)

	default:
		if handled, out := m.execV45LeadTool(ctx, slug, name, args, strArg, baseReq, workerModel, ov); handled {
			return out
		}
		return fmt.Sprintf(`{"ok":false,"error":"unknown tool %s"}`, name)
	}
}

func intArg(v any, fallback int) int {
	switch n := v.(type) {
	case float64:
		if int(n) > 0 {
			return int(n)
		}
	case int:
		if n > 0 {
			return n
		}
	}
	return fallback
}

func mergeStr(list []string, item string) []string {
	for _, x := range list {
		if x == item {
			return list
		}
	}
	return append(list, item)
}
