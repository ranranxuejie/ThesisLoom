package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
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
	return []map[string]any{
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
			"section_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"instruction": map[string]any{"type": "string"},
		}, []string{"instruction"}),
		fn("propose_section_patch", "Propose a surgical Diff patch (pending user Accept/Reject) for a specific section or selected quote. Ideal for revision or polish turns.", map[string]any{
			"section_id":     map[string]any{"type": "string"},
			"selected_quote": map[string]any{"type": "string"},
			"instruction":    map[string]any{"type": "string"},
			"rebuttal_reply": map[string]any{"type": "string"},
		}, []string{"section_id", "instruction"}),
		fn("run_peer_review", "Launch 3 independent peer-reviewers (writing editor, claim-data fidelity checker, literature reviewer) plus Meta-Summary & Rebuttal draft.", map[string]any{}, nil),
		fn("generate_figure", "Generate a monochrome academic SVG or Mermaid diagram for the paper.", map[string]any{
			"title":       map[string]any{"type": "string"},
			"description": map[string]any{"type": "string"},
			"format":      map[string]any{"type": "string", "enum": []string{"svg", "mermaid"}},
			"section_id":  map[string]any{"type": "string"},
		}, []string{"title", "description"}),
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
	}
}

// leadToolNames 返回当前可见工具名，用于按可见性渲染 tool guidance 段。
func leadToolNames() []string {
	return []string{
		"save_writing_preference", "set_paper_mode", "update_outline",
		"run_deep_research", "draft_sections", "propose_section_patch",
		"run_peer_review", "generate_figure", "audit_consistency",
		"query_knowledge_base", "read_draft_section",
		"search_claims", "search_past_decisions", "search_memory",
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
	}
	return m.executeLeadToolSwarm(ctx, slug, name, args, strArg, effProf, baseReq, workerModel)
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
		inst := strArg("instruction", "Draft clearly and faithfully from provided results.")
		updated, err := m.RunParallelDraftSwarm(ctx, slug, ids, inst, *effProf, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"updated_sections":%d}`, updated)

	case "propose_section_patch":
		secID := strArg("section_id", "intro")
		quote := strArg("selected_quote", "")
		inst := strArg("instruction", "Refine academic expression faithfully.")
		reb := strArg("rebuttal_reply", "")
		p, err := m.RunSurgicalPatchWorker(ctx, slug, secID, quote, inst, "", reb, *effProf, baseReq, workerModel)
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

	case "generate_figure":
		title := strArg("title", "Architecture Overview")
		desc := strArg("description", title)
		format := strArg("format", "svg")
		secID := strArg("section_id", "method")
		fig, err := m.RunFigureWorker(ctx, slug, title, desc, format, secID, baseReq, workerModel)
		if err != nil {
			return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
		}
		return fmt.Sprintf(`{"ok":true,"figure_id":%q,"format":%q,"title":%q}`, fig.ID, fig.Format, fig.Title)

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

	default:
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
