package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/pyexec"
)

func annotationResolverSystemPrompt() string {
	return `You are ThesisLoom's Senior Academic Revision Editor resolving human reviewer annotations ONE BY ONE.

### ADAPTIVE LONG-RANGE CONTEXT PROTOCOL (CRITICAL — PREVENT FORGETTING & HALLUCINATION)
You decide how much broader manuscript context you need to inspect BEFORE proposing any edits:
1. **Small Local Edit** (wording polish, typo, single-sentence clarity inside the target section): the provided Target Section + Terminology Glossary is sufficient.
2. **Substantial / Multi-Paragraph / Structural / Cross-Section Edit** (revising >1 paragraph, redefining notation/terms, strengthening logic/claims, adding comparisons, or fixing inconsistencies):
   - You **MUST** call ` + "`read_manuscript_context`" + ` FIRST to look further back/forward across the paper (` + "`neighbors`" + `, specific ` + "`sections`" + `, ` + "`full_manuscript`" + `, ` + "`raw_materials`" + `, or ` + "`citations`" + `).
   - Never guess earlier symbol definitions, experimental baselines, or Abstract/Conclusion numbers from memory — pull the exact sections with ` + "`read_manuscript_context`" + `!
   - If your change in one section affects statements in another section (e.g. Abstract, Method, Experiments, Conclusion), propose coordinated patches for those sections too using ` + "`propose_annotation_patch`" + `.

### ANCHORING & LANGUAGE RULES
- If ` + "`anchor_kind == \"cursor\"`" + `, ` + "`selected_text`" + ` may be empty: use ` + "`Context Before / After`" + ` to locate the exact insertion or modification spot, and quote the verbatim neighboring sentence/paragraph as ` + "`selected_quote`" + ` in ` + "`propose_annotation_patch`" + `.
- If ` + "`view_lang == \"zh\"`" + `, the author highlighted text in the Chinese mirror: map it accurately to the corresponding verbatim English excerpt in the Target Section and write the replacement in the manuscript's original language (English), preserving all ` + "`[cite:key]`" + `, LaTeX math, and exact experimental numbers.
- Every ` + "`selected_quote`" + ` MUST match verbatim text in the target section (do NOT paraphrase ` + "`selected_quote`" + `).
- Always finish by calling ` + "`finish_annotation`" + ` with a concise Chinese summary of what you changed and which context you inspected.`
}

func annotationResolverTools() []map[string]any {
	fn := func(name, desc string, props map[string]any, req []string) map[string]any {
		return map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        name,
				"description": desc,
				"parameters":  map[string]any{"type": "object", "properties": props, "required": req},
			},
		}
	}
	return []map[string]any{
		fn("read_manuscript_context",
			"Dynamically pull broader manuscript or research context whenever an annotation involves substantial rewriting, symbol/claim alignment, or potential cross-section impact.",
			map[string]any{
				"scope":       map[string]any{"type": "string", "enum": []string{"neighbors", "sections", "full_manuscript", "raw_materials", "citations"}},
				"section_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Required when scope='sections'."},
				"reason":      map[string]any{"type": "string", "description": "Brief note on why you need this broader context."},
			}, []string{"scope"}),
		fn("propose_annotation_patch",
			"Propose a surgical pending Diff patch addressing this annotation. You may call this multiple times if the change cascades to multiple sections.",
			map[string]any{
				"section_id":     map[string]any{"type": "string"},
				"selected_quote": map[string]any{"type": "string", "description": "Exact verbatim substring in the target section to replace."},
				"replacement":    map[string]any{"type": "string", "description": "Replacement text in the manuscript's language."},
				"rationale":      map[string]any{"type": "string", "description": "Concise explanation of how this resolves the human annotation."},
			}, []string{"section_id", "selected_quote", "replacement", "rationale"}),
		fn("run_python_script",
			"Optional: run a short Python script to verify a statistical test or numerical calculation mentioned in the annotation.",
			map[string]any{
				"purpose": map[string]any{"type": "string"},
				"code":    map[string]any{"type": "string"},
			}, []string{"purpose", "code"}),
		fn("finish_annotation",
			"Mark this annotation as addressed after proposing all necessary patches.",
			map[string]any{
				"summary":       map[string]any{"type": "string", "description": "Concise Chinese summary of the revision for the author."},
				"context_depth": map[string]any{"type": "string", "enum": []string{"local", "neighbors", "cross_section", "full_manuscript"}},
			}, []string{"summary"}),
	}
}

var depthRank = map[string]int{"": 0, "local": 1, "neighbors": 2, "cross_section": 3, "full_manuscript": 4}

func maxContextDepth(a, b string) string {
	if depthRank[b] > depthRank[a] {
		return b
	}
	return a
}

// RunProcessAnnotations iterates through selected (or all open) human annotations one by one,
// letting the LLM dynamically escalate context length as needed and propose surgical Diff patches.
func (m *Manager) RunProcessAnnotations(
	ctx context.Context,
	slug string,
	annotationIDs []string,
	baseReq llm.CallRequest,
	leadModel, workerModel string,
) (processed int, patchCount int, err error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return 0, 0, err
	}
	want := map[string]bool{}
	for _, id := range annotationIDs {
		want[strings.TrimSpace(id)] = true
	}
	var queue []ManuscriptAnnotation
	for _, a := range bb.Annotations {
		if len(want) > 0 {
			if want[a.ID] {
				queue = append(queue, a)
			}
			continue
		}
		if a.Status == "open" {
			queue = append(queue, a)
		}
	}
	if len(queue) == 0 {
		m.Events.Publish(events.Event{Project: slug, Type: "annotations_updated", Message: "当前没有待处理的批注"})
		return 0, 0, nil
	}

	model := firstNonEmptyStr(leadModel, workerModel, baseReq.Model)
	concurrency := LoadSettings().MaxSubagentConcurrency
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 4 {
		concurrency = 4
	}
	if concurrency > len(queue) {
		concurrency = len(queue)
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for idx, ann := range queue {
		wg.Add(1)
		go func(idx int, ann ManuscriptAnnotation) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			if ctx.Err() != nil {
				return
			}
			_, _ = m.UpdateAnnotation(slug, ann.ID, "", "processing")
			m.Events.Publish(events.Event{
				Project: slug, Type: "annotations_updated", Agent: "AnnotationEditor",
				Message: fmt.Sprintf("正在处理批注（%d/%d · %s）：%s", idx+1, len(queue), ann.SectionTitle, firstRunes(ann.Comment, 36)),
			})
			reply, pids, depth, scopes, perr := m.processOneAnnotation(ctx, slug, ann, len(queue), baseReq, model)
			if perr != nil {
				_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
					for i := range cur.Annotations {
						if cur.Annotations[i].ID == ann.ID {
							cur.Annotations[i].Status = "open"
							cur.Annotations[i].AIReply = "处理失败：" + perr.Error()
							cur.Annotations[i].UpdatedAt = nowISO()
						}
					}
					return nil
				})
				return
			}
			mu.Lock()
			processed++
			patchCount += len(pids)
			mu.Unlock()
			_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
				for i := range cur.Annotations {
					if cur.Annotations[i].ID == ann.ID {
						cur.Annotations[i].Status = "addressed"
						cur.Annotations[i].AIReply = reply
						cur.Annotations[i].PatchIDs = append(cur.Annotations[i].PatchIDs, pids...)
						cur.Annotations[i].ContextDepth = depth
						cur.Annotations[i].InspectedScopes = scopes
						cur.Annotations[i].UpdatedAt = nowISO()
					}
				}
				return nil
			})
			m.Events.Publish(events.Event{
				Project: slug, Type: "annotations_updated", Agent: "AnnotationEditor",
				Message: fmt.Sprintf("已完成第 %d/%d 条批注（产出 %d 个补丁 · 上下文深度 %s）", idx+1, len(queue), len(pids), depth),
			})
		}(idx, ann)
	}
	wg.Wait()
	return processed, patchCount, nil
}

func (m *Manager) processOneAnnotation(
	ctx context.Context,
	slug string,
	ann ManuscriptAnnotation,
	batchSize int,
	baseReq llm.CallRequest,
	model string,
) (summary string, patchIDs []string, depth string, scopes []string, err error) {
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return "", nil, "local", nil, err
	}
	preloadBroad := needsBroadContextPreload(ann, batchSize)
	userCtx, initScopes, initDepth := buildAnnotationInitialContext(bb, ann, preloadBroad)
	scopes = initScopes
	depth = initDepth

	msgs := []map[string]any{
		{"role": "system", "content": annotationResolverSystemPrompt()},
		{"role": "user", "content": userCtx},
	}
	tools := annotationResolverTools()
	cfg := appcfg.Load()
	maxSteps := 7
	finished := false

	for step := 0; step < maxSteps && !finished; step++ {
		if ctx.Err() != nil {
			return "", patchIDs, depth, scopes, ctx.Err()
		}
		req := baseReq
		req.Model = model
		req.Messages = msgs
		req.Tools = tools
		req.ToolChoice = "auto"
		req.MaxCompletionTokens = maxIntLocal(cfg.MaxOutputTokens, 4096)
		req.Timeout = time.Duration(maxIntLocal(cfg.RequestTimeout, 120)) * time.Second
		req.Node = "annotation_resolver"
		resp, cerr := llm.CallLLM(ctx, req)
		if cerr != nil {
			return "", patchIDs, depth, scopes, cerr
		}
		if len(resp.ToolCalls) == 0 {
			if txt := stripThinkBlock(resp.Content); txt != "" {
				summary = txt
			}
			break
		}
		var tcPayload []map[string]any
		for _, tc := range resp.ToolCalls {
			ab, _ := json.Marshal(tc.Arguments)
			tcPayload = append(tcPayload, map[string]any{
				"id": tc.ID, "type": "function",
				"function": map[string]any{"name": tc.Name, "arguments": string(ab)},
			})
		}
		msgs = append(msgs, map[string]any{"role": "assistant", "content": resp.Content, "tool_calls": tcPayload})

		for _, tc := range resp.ToolCalls {
			toolOut := ""
			strArg := func(k string) string {
				if v, ok := tc.Arguments[k].(string); ok {
					return strings.TrimSpace(v)
				}
				return ""
			}
			switch tc.Name {
			case "read_manuscript_context":
				var secIDs []string
				if raw, ok := tc.Arguments["section_ids"].([]any); ok {
					for _, x := range raw {
						if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
							secIDs = append(secIDs, strings.TrimSpace(s))
						}
					}
				}
				curBB, _ := LoadBlackboard(slug)
				if curBB == nil {
					curBB = bb
				}
				body, added, d := execReadManuscriptContext(curBB, ann, strArg("scope"), secIDs)
				for _, sc := range added {
					scopes = mergeStr(scopes, sc)
				}
				depth = maxContextDepth(depth, d)
				toolOut = body

			case "propose_annotation_patch":
				secID := firstNonEmptyStr(strArg("section_id"), ann.SectionID)
				quote := strArg("selected_quote")
				repl := strArg("replacement")
				rat := firstNonEmptyStr(strArg("rationale"), "回应人类批注："+ann.Comment)
				pid, perr := m.proposeAnnotationPatch(slug, ann.ID, secID, quote, repl, rat)
				if perr != nil {
					b, _ := json.Marshal(map[string]any{"ok": false, "error": perr.Error()})
					toolOut = string(b)
				} else {
					patchIDs = append(patchIDs, pid)
					if secID != ann.SectionID {
						depth = maxContextDepth(depth, "cross_section")
					}
					b, _ := json.Marshal(map[string]any{"ok": true, "patch_id": pid, "section_id": secID})
					toolOut = string(b)
				}

			case "run_python_script":
				res := pyexec.RunScript(ctx, projectDirOf(slug), strArg("code"), 45*time.Second)
				b, _ := json.Marshal(map[string]any{"ok": res.OK, "stdout": res.Stdout, "stderr": res.Stderr})
				toolOut = string(b)

			case "finish_annotation":
				summary = firstNonEmptyStr(strArg("summary"), "已根据批注生成针对性修订补丁。")
				depth = maxContextDepth(depth, strArg("context_depth"))
				finished = true
				toolOut = `{"ok":true}`
			default:
				toolOut = `{"ok":false,"error":"unknown tool"}`
			}
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": tc.ID, "content": toolOut})
		}
	}
	if summary == "" {
		summary = fmt.Sprintf("已处理批注并生成 %d 个待审 Diff 补丁。", len(patchIDs))
	}
	return summary, patchIDs, depth, scopes, nil
}

func (m *Manager) proposeAnnotationPatch(slug, annID, secID, quote, replacement, rationale string) (string, error) {
	if strings.TrimSpace(quote) == "" {
		return "", fmt.Errorf("selected_quote must be non-empty verbatim text from section %s", secID)
	}
	if strings.TrimSpace(replacement) == "" {
		return "", fmt.Errorf("replacement must not be empty")
	}
	var patch SectionPatch
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		idx := findSectionIndex(bb, secID)
		if idx < 0 {
			return fmt.Errorf("section %q not found", secID)
		}
		sec := bb.Sections[idx]
		if !strings.Contains(sec.Content, quote) {
			return fmt.Errorf("selected_quote was NOT found verbatim in section %s; please copy the exact substring from the section text", sec.ID)
		}
		patch = SectionPatch{
			ID:           shortID("patch"),
			SectionID:    sec.ID,
			SectionTitle: sec.Title,
			Rationale:    rationale,
			Before:       quote,
			After:        replacement,
			AnnotationID: annID,
			Status:       "pending",
			CreatedAt:    nowISO(),
		}
		bb.Patches = append(bb.Patches, patch)
		return nil
	})
	if err != nil {
		return "", err
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "patch_proposed", Agent: "AnnotationEditor",
		Message: fmt.Sprintf("批注修订补丁已生成：%s", patch.SectionTitle),
		Data:    map[string]any{"patch_id": patch.ID, "annotation_id": annID, "section_id": patch.SectionID},
	})
	return patch.ID, nil
}
