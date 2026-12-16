package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/prompts"
	"thesisloom/internal/state"
)

func inferReviewKey(section map[string]any, revLib map[string]string) string {
	title := strings.ToLower(asString(section["major_title"], "") + " " + asString(section["title"], ""))
	subID := asString(section["sub_chapter_id"], "")
	has := func(k string) bool { _, ok := revLib[k]; return ok }
	if strings.HasPrefix(subID, "0.") || strings.Contains(title, "front matter") || strings.Contains(title, "摘要") || strings.Contains(title, "abstract") {
		if has("front_matter_review") {
			return "front_matter_review"
		}
		if has("abstract_review") {
			return "abstract_review"
		}
	}
	if strings.Contains(title, "introduction") || strings.Contains(title, "引言") {
		if has("introduction_review") {
			return "introduction_review"
		}
	}
	if strings.Contains(title, "method") || strings.Contains(title, "方法") {
		if has("methods_review") {
			return "methods_review"
		}
	}
	if strings.Contains(title, "result") || strings.Contains(title, "结果") {
		if has("results_review") {
			return "results_review"
		}
	}
	if strings.Contains(title, "discussion") || strings.Contains(title, "讨论") {
		if has("discussion_review") {
			return "discussion_review"
		}
	}
	if strings.Contains(title, "conclusion") || strings.Contains(title, "结论") {
		if has("conclusion_review") {
			return "conclusion_review"
		}
	}
	return "none"
}

func NodeOverallReview(ctx context.Context, st *state.PaperWriterState) error {
	st.ReviewRound++
	revLib := st.ReviewGuidanceLibrary
	var sectionsPayload []map[string]any
	majorMap := make(map[string]map[string]any)
	var majorOrder []string
	for _, sec := range st.CompletedSections {
		subID := asString(sec["sub_chapter_id"], "")
		mid := "unknown"
		if idx := strings.Index(subID, "."); idx >= 0 {
			mid = subID[:idx]
		}
		mObj, ok := majorMap[mid]
		if !ok {
			mObj = map[string]any{
				"major_chapter_id": mid,
				"major_title":      sec["major_title"],
				"sub_section_ids":  []string{},
			}
			majorMap[mid] = mObj
			majorOrder = append(majorOrder, mid)
		}
		sids, _ := mObj["sub_section_ids"].([]string)
		mObj["sub_section_ids"] = append(sids, subID)
		sectionsPayload = append(sectionsPayload, map[string]any{
			"sub_chapter_id": subID, "major_title": sec["major_title"],
			"title": sec["title"], "content": sec["content"],
		})
	}
	majorSections := make([]map[string]any, 0, len(majorOrder))
	for _, mid := range majorOrder {
		majorSections = append(majorSections, majorMap[mid])
	}
	secBytes, _ := json.MarshalIndent(sectionsPayload, "", "  ")
	majBytes, _ := json.MarshalIndent(majorSections, "", "  ")
	prompt := prompts.Render("overall_reviewer", map[string]string{
		"topic":                  st.Topic,
		"language":               st.Language,
		"user_requirements":      st.UserRequirements,
		"overall_review_rules":   st.GetOverallReview(),
		"completed_sections":     string(secBytes),
		"major_sections":         string(majBytes),
		"review_guidance_catalog": state.SerializeReviewCatalog(revLib),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_overall_review", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_overall_review")
	rd := coerceDictOrNil(resp)
	if rd == nil {
		st.MajorReviewPlans = nil
		var allKeys []string
		for k := range revLib {
			if k != "overall_review" {
				allKeys = append(allKeys, k)
			}
		}
		for _, major := range majorSections {
			st.MajorReviewPlans = append(st.MajorReviewPlans, map[string]any{
				"major_chapter_id":             major["major_chapter_id"],
				"major_title":                  major["major_title"],
				"need_rewrite":                 true,
				"rewrite_rationale":            "总审稿输出异常，回退为全量大章节复审",
				"required_context_section_ids": major["sub_section_ids"],
				"review_guidance_keys":         allKeys,
				"review_focus":                 "默认全量审稿",
			})
		}
		st.ReviewSummary = "总审稿师输出非结构化，已使用默认计划。"
		return nil
	}
	st.ReviewSummary = strings.TrimSpace(asString(rd["global_summary"], ""))
	var normPlans []map[string]any
	if rawPlans, ok := rd["major_review_plans"].([]any); ok {
		for _, rp := range rawPlans {
			pm, ok2 := rp.(map[string]any)
			if !ok2 {
				continue
			}
			mid := strings.TrimSpace(asString(pm["major_chapter_id"], ""))
			if mid == "" {
				continue
			}
			meta := majorMap[mid]
			var ctxIDs, revKeys []string
			if rawC, ok3 := pm["required_context_section_ids"].([]any); ok3 {
				for _, x := range rawC {
					if s := strings.TrimSpace(asString(x, "")); s != "" {
						ctxIDs = append(ctxIDs, s)
					}
				}
			}
			seenRK := make(map[string]bool)
			if rawK, ok3 := pm["review_guidance_keys"].([]any); ok3 {
				for _, x := range rawK {
					ks := strings.TrimSpace(asString(x, ""))
					if _, inLib := revLib[ks]; inLib && ks != "" && ks != "overall_review" && !seenRK[ks] {
						seenRK[ks] = true
						revKeys = append(revKeys, ks)
					}
				}
			}
			normPlans = append(normPlans, map[string]any{
				"major_chapter_id":             mid,
				"major_title":                  firstNonEmpty(strings.TrimSpace(asString(pm["major_title"], "")), strings.TrimSpace(asString(meta["major_title"], ""))),
				"need_rewrite":                 coerceBool(pm["need_rewrite"], true),
				"rewrite_rationale":            strings.TrimSpace(asString(pm["rewrite_rationale"], "")),
				"required_context_section_ids": ctxIDs,
				"review_guidance_keys":         revKeys,
				"review_focus":                 strings.TrimSpace(asString(pm["review_focus"], "")),
			})
		}
	}
	st.MajorReviewPlans = normPlans
	return nil
}

func NodeMajorReview(ctx context.Context, st *state.PaperWriterState) error {
	revLib := st.ReviewGuidanceLibrary
	validIDs := make(map[string]bool, len(st.CompletedSections))
	for _, sec := range st.CompletedSections {
		validIDs[asString(sec["sub_chapter_id"], "")] = true
	}
	var mergedItems []map[string]any
	var majorSums []string
	reviewedCount := 0

	for _, plan := range st.MajorReviewPlans {
		mid := strings.TrimSpace(asString(plan["major_chapter_id"], ""))
		mTitle := strings.TrimSpace(asString(plan["major_title"], ""))
		if !coerceBool(plan["need_rewrite"], true) {
			msg := mid + " " + mTitle + ": 总审稿判定无需重写"
			if rat := strings.TrimSpace(asString(plan["rewrite_rationale"], "")); rat != "" {
				msg += "（" + rat + "）"
			}
			majorSums = append(majorSums, msg)
			continue
		}
		reviewedCount++
		revFocus := strings.TrimSpace(asString(plan["review_focus"], ""))
		ctxIDs := make(map[string]bool)
		if rawC, ok := plan["required_context_section_ids"].([]any); ok {
			for _, x := range rawC {
				ctxIDs[asString(x, "")] = true
			}
		} else if strC, ok := plan["required_context_section_ids"].([]string); ok {
			for _, x := range strC {
				ctxIDs[x] = true
			}
		}
		var majorSecs, ctxSecs []map[string]any
		for _, sec := range st.CompletedSections {
			sid := asString(sec["sub_chapter_id"], "")
			if strings.HasPrefix(sid, mid+".") {
				majorSecs = append(majorSecs, sec)
			}
			if ctxIDs[sid] {
				ctxSecs = append(ctxSecs, sec)
			}
		}
		if len(ctxSecs) == 0 {
			ctxSecs = majorSecs
		}
		selRules := collectSelectedReviewRules(plan["review_guidance_keys"], majorSecs, revLib)

		rd := RunAgenticMajorReview(ctx, st, mid, mTitle, majorSecs, revFocus, selRules)
		if rd == nil {
			majB, _ := json.MarshalIndent(majorSecs, "", "  ")
			ctxB, _ := json.MarshalIndent(ctxSecs, "", "  ")
			rulB, _ := json.MarshalIndent(selRules, "", "  ")
			prompt := prompts.Render("major_reviewer", map[string]string{
				"topic":                   st.Topic,
				"language":                st.Language,
				"user_requirements":       st.UserRequirements,
				"major_chapter_id":        mid,
				"major_title":             mTitle,
				"review_focus":            revFocus,
				"major_sections":          string(majB),
				"required_context":        string(ctxB),
				"review_guidance_catalog": state.SerializeReviewCatalog(revLib),
				"review_guidance_payload": string(rulB),
			})
			resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_major_review", false)
			if err != nil {
				return err
			}
			saveLLMCallCheckpoint(st, "node_major_review")
			rd = coerceDictOrNil(resp)
		} else {
			saveLLMCallCheckpoint(st, "node_major_review")
		}
		if rd == nil {
			majorSums = append(majorSums, mid+" "+mTitle+": 非结构化输出")
			continue
		}
		if ms := strings.TrimSpace(asString(rd["major_summary"], "")); ms != "" {
			majorSums = append(majorSums, mid+" "+mTitle+": "+ms)
		}
		if rawRevs, ok := rd["sections_to_revise"].([]any); ok {
			for _, it := range rawRevs {
				if im, ok2 := it.(map[string]any); ok2 {
					if validIDs[strings.TrimSpace(asString(im["sub_chapter_id"], ""))] {
						mergedItems = append(mergedItems, im)
					}
				}
			}
		}
		if mid != "0" {
			if hdrItem := checkMajorHeaderReview(ctx, st, mid, mTitle, majorSecs); hdrItem != nil {
				mergedItems = append(mergedItems, hdrItem)
			}
		}
	}
	if reviewedCount == 0 {
		st.ReviewedSections = nil
		st.Passed = true
		if len(majorSums) > 0 {
			st.ReviewSummary = strings.Join(majorSums, "\n")
		} else {
			st.ReviewSummary = "总审稿未选择任何需要重写的大章节。"
		}
		return nil
	}
	st.ReviewedSections = mergedItems
	st.Passed = len(mergedItems) == 0
	if len(majorSums) > 0 {
		st.ReviewSummary = strings.Join(majorSums, "\n")
	}
	return nil
}

func collectSelectedReviewRules(rawKeys any, majorSecs []map[string]any, revLib map[string]string) []map[string]any {
	var out []map[string]any
	addKey := func(k string) {
		if k == "" || k == "overall_review" {
			return
		}
		if c, ok := revLib[k]; ok {
			out = append(out, map[string]any{"review_key": k, "content": c})
		}
	}
	switch xs := rawKeys.(type) {
	case []string:
		for _, k := range xs {
			addKey(k)
		}
	case []any:
		for _, x := range xs {
			addKey(strings.TrimSpace(asString(x, "")))
		}
	}
	if len(out) == 0 {
		seen := make(map[string]bool)
		for _, sec := range majorSecs {
			k := inferReviewKey(sec, revLib)
			if k != "none" && k != "overall_review" && !seen[k] {
				seen[k] = true
				addKey(k)
			}
		}
	}
	return out
}

func checkMajorHeaderReview(ctx context.Context, st *state.PaperWriterState, mid, mTitle string, majorSecs []map[string]any) map[string]any {
	for _, mo := range st.Outline {
		if strings.TrimSpace(asString(mo["major_chapter_id"], "")) != mid {
			continue
		}
		ht := strings.TrimSpace(firstNonEmpty(asString(mo["chapter_header_title"], ""), asString(mo["major_title"], "")))
		hl := strings.TrimSpace(asString(mo["chapter_header_lead"], ""))
		majB, _ := json.MarshalIndent(majorSecs, "", "  ")
		prompt := prompts.Render("chapter_header_reviewer", map[string]string{
			"topic": st.Topic, "language": st.Language, "user_requirements": st.UserRequirements,
			"major_chapter_id": mid, "major_title": mTitle, "chapter_header_title": ht,
			"chapter_header_lead": hl, "major_sections": string(majB),
		})
		resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_major_review", false)
		if err != nil {
			return nil
		}
		saveLLMCallCheckpoint(st, "node_major_review")
		if hd := coerceDictOrNil(resp); hd != nil && coerceBool(hd["need_rewrite"], false) {
			return map[string]any{
				"item_type":        "chapter_header",
				"major_chapter_id": mid,
				"sub_chapter_id":   mid + ".1",
				"priority":         asString(hd["priority"], "medium"),
				"issues":           hd["issues"],
				"rewrite_guidance": hd["rewrite_guidance"],
			}
		}
		break
	}
	return nil
}

func NodeRewrite(ctx context.Context, st *state.PaperWriterState, reviewItem map[string]any) error {
	if strings.TrimSpace(asString(reviewItem["item_type"], "")) == "chapter_header" {
		mid := strings.TrimSpace(asString(reviewItem["major_chapter_id"], ""))
		var targetMO map[string]any
		for _, mo := range st.Outline {
			if strings.TrimSpace(asString(mo["major_chapter_id"], "")) == mid {
				targetMO = mo
				break
			}
		}
		if targetMO == nil {
			return nil
		}
		ct := strings.TrimSpace(firstNonEmpty(asString(targetMO["chapter_header_title"], ""), asString(targetMO["major_title"], "")))
		cl := strings.TrimSpace(asString(targetMO["chapter_header_lead"], ""))
		rgB, _ := json.MarshalIndent(reviewItem, "", "  ")
		prompt := prompts.Render("chapter_header_rewriter", map[string]string{
			"topic": st.Topic, "language": st.Language, "major_chapter_id": mid,
			"major_title": asString(targetMO["major_title"], ""), "current_header_title": ct,
			"current_header_lead": cl, "review_guidance": string(rgB),
			"research_gaps": st.ResearchGaps, "existing_material": st.ExistingMaterial,
		})
		resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_rewrite", false)
		if err != nil {
			return err
		}
		saveLLMCallCheckpoint(st, "node_rewrite")
		d := coerceDictOrNil(resp)
		nt, nl := ct, cl
		if d != nil {
			nt = firstNonEmpty(strings.TrimSpace(asString(d["chapter_header_title"], "")), ct)
			nl = strings.TrimSpace(asString(d["chapter_header_lead"], ""))
		}
		targetMO["chapter_header_title"] = nt
		targetMO["chapter_header_lead"] = nl
		omd := buildChapterOpeningMarkdown(mid, nt, nl)
		targetMO["chapter_opening_markdown"] = omd
		for _, sec := range st.CompletedSections {
			if asString(sec["sub_chapter_id"], "") == mid+".1" {
				sec["content"] = ensureChapterHeaderInFirstSubsection(asString(sec["content"], ""), mid, nt, nl, omd)
				break
			}
		}
		return nil
	}

	return rewriteRegularSubsection(ctx, st, reviewItem)
}

func rewriteRegularSubsection(ctx context.Context, st *state.PaperWriterState, reviewItem map[string]any) error {
	subID := strings.TrimSpace(asString(reviewItem["sub_chapter_id"], ""))
	var target map[string]any
	for _, sec := range st.CompletedSections {
		if asString(sec["sub_chapter_id"], "") == subID {
			target = sec
			break
		}
	}
	if target == nil {
		return nil
	}
	ledger := SyncStateConstraintLedger(st)
	retEv := "No retrieved evidence."
	ret := EnsureProjectRAG(st, nil, false)
	if st.EnableHybridRAG {
		hits := ret.Search(fmt.Sprintf("%s %s %v", st.Topic, asString(target["title"], ""), reviewItem["rewrite_guidance"]), 6, nil, "hybrid", true)
		retEv = FormatRAGHitsForPrompt(hits)
	}
	rgB, _ := json.MarshalIndent(reviewItem, "", "  ")
	prompt := prompts.Render("rewriter", map[string]string{
		"topic": st.Topic, "language": st.Language, "sub_chapter_id": subID,
		"sub_title": asString(target["title"], ""), "original_content": asString(target["content"], ""),
		"review_guidance": string(rgB), "existing_material": st.ExistingMaterial,
		"research_gaps": st.ResearchGaps, "constraint_ledger": ledger.RenderPinnedBlock(),
		"retrieved_evidence": retEv,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_rewrite", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_rewrite")
	rewritten := stripMarkdownFences(resp)
	if rewritten == "" {
		return nil
	}
	rewritten, _ = VerifyAndRepairCitations(st, subID, rewritten, ret, func(bad, inst string) (string, error) {
		rp := fmt.Sprintf("%s\n\n<Citation_Repair_Required>\n%s\nPrevious Rewrite:\n%s\nFix ONLY citation grounding errors.\n</Citation_Repair_Required>", prompt, inst, bad)
		rr, err := CallLLMSafe(ctx, rp, st.Model, "rewrite_citation_repair", false)
		return stripMarkdownFences(rr), err
	}, 2)
	if !strings.HasPrefix(subID, "0.") && strings.HasSuffix(subID, ".1") {
		mid := strings.SplitN(subID, ".", 2)[0]
		for _, mo := range st.Outline {
			if strings.TrimSpace(asString(mo["major_chapter_id"], "")) == mid {
				ht := strings.TrimSpace(firstNonEmpty(asString(mo["chapter_header_title"], ""), asString(mo["major_title"], "")))
				hl := strings.TrimSpace(asString(mo["chapter_header_lead"], ""))
				omd := strings.TrimSpace(asString(mo["chapter_opening_markdown"], ""))
				rewritten = ensureChapterHeaderInFirstSubsection(rewritten, mid, ht, hl, omd)
				break
			}
		}
	}
	target["content"] = rewritten
	RecordOffloadedSection(st, subID, asString(target["title"], ""), rewritten)
	kept := st.StaleSubIDs[:0]
	for _, x := range st.StaleSubIDs {
		if x != subID {
			kept = append(kept, x)
		}
	}
	st.StaleSubIDs = kept
	return nil
}
