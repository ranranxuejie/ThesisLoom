package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"thesisloom/internal/prompts"
	"thesisloom/internal/state"
)

func NodeArchitect(ctx context.Context, st *state.PaperWriterState) error {
	topicArch := strings.TrimSpace(st.Topic)
	if topicArch == "" {
		topicArch = "（题目未提供：请先自动构建一个高质量论文标题）"
	}
	archFeedback := "None"
	if len(st.ArchitectureIssues) > 0 {
		fbBytes, _ := json.MarshalIndent(map[string]any{
			"summary":             st.ArchitectureSummary,
			"issues":              st.ArchitectureIssues,
			"improvement_actions": st.ArchitectureImprovementActs,
		}, "", "  ")
		archFeedback = string(fbBytes)
	}
	prompt := prompts.Render("architect", map[string]string{
		"topic":                        topicArch,
		"existing_sections":            st.ExistingSections,
		"existing_material":            st.ExistingMaterial,
		"research_gap_all":             st.ResearchGaps,
		"overall_guidance":             st.GetOverallGuidance(),
		"language":                     st.Language,
		"architecture_review_feedback": archFeedback,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_architect", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_architect")
	outline := state.CoerceOutlineList(resp)
	outline = sanitizeOutlineTitles(outline)
	if len(outline) > 0 {
		st.Outline = outline
	}
	saveLLMCallCheckpoint(st, "node_architect")
	return nil
}

func NodeArchitectureReview(ctx context.Context, st *state.PaperWriterState) error {
	if len(st.Outline) == 0 {
		return errors.New("architecture review requires a non-empty outline")
	}
	st.ArchitectureReviewRound++
	outBytes, _ := json.MarshalIndent(st.Outline, "", "  ")
	prompt := prompts.Render("architecture_reviewer", map[string]string{
		"topic":                          st.Topic,
		"language":                       st.Language,
		"user_requirements":              st.UserRequirements,
		"outline":                        string(outBytes),
		"research_gap_all":               st.ResearchGaps,
		"overall_guidance":               st.GetOverallGuidance(),
		"architecture_review_round":      strconv.Itoa(st.ArchitectureReviewRound),
		"max_architecture_review_rounds": strconv.Itoa(st.MaxArchitectureReviewRounds),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_architecture_review", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_architecture_review")
	rev := coerceDictOrNil(resp)
	if rev == nil {
		rev = map[string]any{}
	}
	var issues []map[string]any
	if rawIss, ok := rev["issues"].([]any); ok {
		for _, it := range rawIss {
			if m, ok2 := it.(map[string]any); ok2 {
				issues = append(issues, m)
			}
		}
	}
	var actions []map[string]any
	if rawAct, ok := rev["improvement_actions"].([]any); ok {
		for _, it := range rawAct {
			if m, ok2 := it.(map[string]any); ok2 {
				actions = append(actions, m)
			}
		}
	}
	hasHigh := false
	for _, it := range issues {
		if strings.EqualFold(strings.TrimSpace(asString(it["severity"], "")), "high") {
			hasHigh = true
			break
		}
	}
	modelPassed := coerceBool(rev["passed"], !hasHigh)
	st.ArchitecturePassed = modelPassed && !hasHigh
	st.ArchitectureSummary = strings.TrimSpace(asString(rev["summary"], ""))
	st.ArchitectureIssues = issues
	st.ArchitectureImprovementActs = actions
	return nil
}

func NodeImagePlanner(ctx context.Context, st *state.PaperWriterState) error {
	userImgs := normalizeImageList(st.UserImageDescriptions)
	if len(userImgs) == 0 {
		userImgs = normalizeImageList(st.ImageDescriptions)
	}
	outBytes, _ := json.MarshalIndent(st.Outline, "", "  ")
	uBytes, _ := json.MarshalIndent(userImgs, "", "  ")
	prompt := prompts.Render("image_planner", map[string]string{
		"topic":                   st.Topic,
		"language":                st.Language,
		"user_requirements":       st.UserRequirements,
		"outline":                 string(outBytes),
		"user_image_descriptions": string(uBytes),
		"overall_guidance":        st.GetOverallGuidance(),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_image_planner", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_image_planner")
	rd := coerceDictOrNil(resp)
	var planned []map[string]string
	if rd != nil {
		planned = normalizeImageList(rd["planned_image_descriptions"])
	}
	merged := mergeImagePools(userImgs, planned)
	if len(merged) == 0 {
		merged = userImgs
	}
	added := len(merged) - len(userImgs)
	if added < 0 {
		added = 0
	}
	st.UserImageDescriptions = userImgs
	st.ImageDescriptions = merged
	st.PlannedImageDescriptions = merged
	st.ImagePlanningDone = true
	st.ImagePlanningSummary = fmt.Sprintf("user_images=%d, model_added=%d, total=%d", len(userImgs), added, len(merged))
	return nil
}

func NodePlanner(ctx context.Context, st *state.PaperWriterState, currentMajor map[string]any) error {
	majorTitle := asString(currentMajor["major_title"], "Unknown")
	rawSubs, _ := currentMajor["sub_sections"].([]any)
	var cleanSubs []map[string]any
	for _, rs := range rawSubs {
		if sm, ok := rs.(map[string]any); ok {
			cp := map[string]any{}
			for k, v := range sm {
				if k != "draft_content" {
					cp[k] = v
				}
			}
			cleanSubs = append(cleanSubs, cp)
		}
	}
	subBytes, _ := json.MarshalIndent(cleanSubs, "", "  ")
	outBytes, _ := json.Marshal(st.Outline)
	imgBytes, _ := json.MarshalIndent(normalizeImageList(st.ImageDescriptions), "", "  ")
	prompt := prompts.Render("planner", map[string]string{
		"language":                   st.Language,
		"paper_outline":              string(outBytes),
		"current_major_id":           asString(currentMajor["major_chapter_id"], ""),
		"major_title":                majorTitle,
		"major_purpose":              asString(currentMajor["major_purpose"], ""),
		"current_writing_order":      asString(currentMajor["writing_order"], "99"),
		"sub_sections_info":          string(subBytes),
		"overall_guidance":           st.GetOverallGuidance(),
		"writing_guidance_catalog":   state.SerializeGuidanceCatalog(st.WritingGuidanceLibrary),
		"available_image_descriptions": string(imgBytes),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_planner", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_planner")
	rd := coerceDictOrNil(resp)
	if rd != nil {
		if plansRaw, ok := rd["plans"].([]any); ok {
			mid := strings.TrimSpace(asString(currentMajor["major_chapter_id"], ""))
			if mid == "" {
				mid = "0"
			}
			imgSerial := 1
			for _, rs := range rawSubs {
				sm, ok := rs.(map[string]any)
				if !ok {
					continue
				}
				tid := asString(sm["sub_chapter_id"], "")
				for _, rp := range plansRaw {
					pm, ok2 := rp.(map[string]any)
					if ok2 && asString(pm["sub_chapter_id"], "") == tid {
						sm["context_routing"] = pm["context_routing"]
						sm["paragraph_blueprints"] = pm["paragraph_blueprints"]
						sm["selected_guidance_key"] = asString(pm["selected_guidance_key"], "none")
						sm["guidance_reason"] = asString(pm["guidance_reason"], "")
						reqImgs, nextIdx := withMajorImageIDs(normalizeImageList(pm["required_images"]), mid, imgSerial)
						imgSerial = nextIdx
						sm["required_images"] = reqImgs
						break
					}
				}
			}
		}
	}
	saveLLMCallCheckpoint(st, "node_planner")
	return nil
}

func NodeChapterHeader(ctx context.Context, st *state.PaperWriterState, currentMajor map[string]any) error {
	mid := strings.TrimSpace(asString(currentMajor["major_chapter_id"], ""))
	if mid == "0" {
		return nil
	}
	mTitleClean := firstNonEmpty(sanitizeTitleWithID(asString(currentMajor["major_title"], ""), mid), strings.TrimSpace(asString(currentMajor["major_title"], "")))
	if mTitleClean != "" {
		currentMajor["major_title"] = mTitleClean
	}
	subBytes, _ := json.MarshalIndent(currentMajor["sub_sections"], "", "  ")
	rg := strings.TrimSpace(st.ResearchGaps)
	if rg == "" {
		rg = "暂无"
	}
	prompt := prompts.Render("chapter_header_builder", map[string]string{
		"topic":             st.Topic,
		"language":          st.Language,
		"user_requirements": st.UserRequirements,
		"major_chapter_id":  mid,
		"major_title":       mTitleClean,
		"major_purpose":     asString(currentMajor["major_purpose"], ""),
		"sub_sections_info": string(subBytes),
		"research_gaps":     rg,
		"existing_material": st.ExistingMaterial,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_chapter_header", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_chapter_header")
	data := coerceDictOrNil(resp)
	title := ""
	lead := ""
	if data != nil {
		title = sanitizeTitleWithID(asString(data["chapter_header_title"], ""), mid)
		lead = strings.TrimSpace(asString(data["chapter_header_lead"], ""))
	}
	if title == "" {
		title = mTitleClean
	}
	currentMajor["chapter_header_title"] = title
	currentMajor["chapter_header_lead"] = lead
	return nil
}

func buildChapterOpeningMarkdown(majorID, headerTitle, lead string) string {
	safeTitle := firstNonEmpty(sanitizeTitleWithID(headerTitle, majorID), strings.TrimSpace(headerTitle))
	line := strings.TrimSpace(fmt.Sprintf("## %s %s", strings.TrimSpace(majorID), safeTitle))
	parts := []string{line, ""}
	if strings.TrimSpace(lead) != "" {
		parts = append(parts, strings.TrimSpace(lead), "")
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func ensureChapterHeaderInFirstSubsection(content, majorID, headerTitle, lead, openingMD string) string {
	text := strings.TrimSpace(content)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[0]), "## ") {
		i := 1
		for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "### ") {
			i++
		}
		lines = lines[i:]
	}
	opening := strings.TrimSpace(openingMD)
	if opening == "" {
		opening = buildChapterOpeningMarkdown(majorID, headerTitle, lead)
	}
	rebuilt := append([]string{opening, ""}, lines...)
	return strings.TrimSpace(strings.Join(rebuilt, "\n"))
}

func NodeChapterOpening(ctx context.Context, st *state.PaperWriterState, currentMajor map[string]any) error {
	mid := strings.TrimSpace(asString(currentMajor["major_chapter_id"], ""))
	if mid == "0" {
		return nil
	}
	headerTitle := firstNonEmpty(
		sanitizeTitleWithID(firstNonEmpty(asString(currentMajor["chapter_header_title"], ""), asString(currentMajor["major_title"], "")), mid),
		strings.TrimSpace(asString(currentMajor["major_title"], "")),
	)
	currentMajor["chapter_header_title"] = headerTitle
	lead := strings.TrimSpace(asString(currentMajor["chapter_header_lead"], ""))
	fallback := buildChapterOpeningMarkdown(mid, headerTitle, lead)
	subBytes, _ := json.MarshalIndent(currentMajor["sub_sections"], "", "  ")
	prompt := prompts.Render("chapter_opening_writer", map[string]string{
		"topic":                st.Topic,
		"language":             st.Language,
		"user_requirements":    st.UserRequirements,
		"major_chapter_id":     mid,
		"major_title":          firstNonEmpty(sanitizeTitleWithID(asString(currentMajor["major_title"], ""), mid), strings.TrimSpace(asString(currentMajor["major_title"], ""))),
		"chapter_header_title": headerTitle,
		"chapter_header_lead":  lead,
		"major_purpose":        asString(currentMajor["major_purpose"], ""),
		"sub_sections_info":    string(subBytes),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_chapter_opening", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_chapter_opening")
	opening := stripMarkdownFences(resp)
	if opening != "" {
		var kept []string
		for _, ln := range strings.Split(strings.ReplaceAll(opening, "\r\n", "\n"), "\n") {
			if strings.HasPrefix(strings.TrimSpace(ln), "### ") {
				break
			}
			kept = append(kept, ln)
		}
		opening = strings.TrimSpace(strings.Join(kept, "\n"))
	}
	lines := strings.Split(opening, "\n")
	if opening == "" || len(lines) == 0 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "## ") {
		opening = fallback
	}
	if lead == "" {
		opening = strings.TrimSpace(fmt.Sprintf("## %s %s", mid, headerTitle))
	}
	currentMajor["chapter_opening_markdown"] = opening
	return nil
}

var (
	zeroHeadingRe = regexp.MustCompile(`^#{1,6}\s*0\.\d+`)
	zeroPrefixRe  = regexp.MustCompile(`^0\.\d+`)
)

func normalizeZeroChapterContent(content string) string {
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(strings.TrimSpace(content), "\r\n", "\n"), "\n") {
		tr := strings.TrimSpace(ln)
		if zeroHeadingRe.MatchString(tr) || zeroPrefixRe.MatchString(tr) {
			continue
		}
		low := strings.ToLower(tr)
		if strings.HasPrefix(low, "this title explicitly encodes") || strings.HasPrefix(low, "standardized placeholders aligned with") {
			continue
		}
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func buildZeroChapterMinimalBlock(st *state.PaperWriterState, subID, subTitle string) string {
	sid := strings.TrimSpace(subID)
	lang := strings.ToLower(strings.TrimSpace(st.Language))
	if sid == "0.1" {
		t := firstNonEmpty(strings.TrimSpace(st.Topic), strings.TrimSpace(subTitle), "Title")
		return "# " + t
	}
	if sid == "0.2" {
		if lang == "chinese" {
			return "作者：<请填写作者姓名>"
		}
		return "Authors: <Fill in author names>"
	}
	return ""
}

func buildKeywordsBlock(keywords []string, lang string) string {
	heading := "## Keywords"
	if strings.EqualFold(strings.TrimSpace(lang), "chinese") {
		heading = "## 关键词"
	}
	payload := strings.Join(keywords, ", ")
	if payload == "" {
		payload = "keyword1, keyword2, keyword3"
	}
	return fmt.Sprintf("%s\n\nKeywords: %s", heading, payload)
}

func defaultZeroChapterSubsection(subID, lang string) string {
	sid := strings.TrimSpace(subID)
	zh := strings.EqualFold(strings.TrimSpace(lang), "chinese")
	if sid == "0.3" {
		if zh {
			return "## 摘要\n\n<请填写摘要内容>"
		}
		return "## Abstract\n\n<Provide abstract text>"
	}
	if sid == "0.4" {
		return buildKeywordsBlock([]string{"keyword1", "keyword2", "keyword3"}, lang)
	}
	if zh {
		return "## 前置信息\n\n<请填写内容>"
	}
	return "## Front Matter\n\n<Provide content>"
}

func ensureImageBlocksInDraft(content string, images []map[string]string) string {
	cleaned := strings.TrimSpace(content)
	for _, it := range images {
		det := strings.TrimSpace(it["detailed_description"])
		if det == "" {
			continue
		}
		block := fmt.Sprintf("【%s】\n【%s】", det, strings.TrimSpace(it["image_id"]+" "+it["title"]))
		if !strings.Contains(cleaned, block) {
			if cleaned != "" {
				cleaned += "\n\n" + block
			} else {
				cleaned = block
			}
		}
	}
	return strings.TrimSpace(cleaned)
}

func NodeWriter(ctx context.Context, st *state.PaperWriterState, currentMajor, currentSub map[string]any) error {
	subID := strings.TrimSpace(asString(currentSub["sub_chapter_id"], ""))
	subTitle := firstNonEmpty(sanitizeTitleWithID(asString(currentSub["sub_title"], ""), subID), strings.TrimSpace(asString(currentSub["sub_title"], "")))
	currentSub["sub_title"] = subTitle
	routing, _ := currentSub["context_routing"].(map[string]any)
	ctxMat := "无需参考核心实验数据。"
	if coerceBool(routing["need_existing_material"], false) {
		ctxMat = st.ExistingMaterial
	}
	ctxGap := "无需参考全局文献Gap。"
	if coerceBool(routing["need_research_gap_all"], false) {
		ctxGap = st.ResearchGaps
	}
	var reqIDs []string
	if rawReqs, ok := routing["required_section_ids"].([]any); ok {
		for _, r := range rawReqs {
			if s := strings.TrimSpace(asString(r, "")); s != "" {
				reqIDs = append(reqIDs, s)
			}
		}
	}
	reqSet := make(map[string]bool, len(reqIDs))
	for _, id := range reqIDs {
		reqSet[id] = true
	}
	var ctxSecParts []string
	for _, past := range st.CompletedSections {
		if reqSet[strings.TrimSpace(asString(past["sub_chapter_id"], ""))] {
			ctxSecParts = append(ctxSecParts, "### "+asString(past["content"], ""))
		}
	}
	ctxSections := strings.Join(ctxSecParts, "\n\n")
	if ctxSections == "" {
		ctxSections = "无需参考前文草稿。"
	}
	mid := strings.TrimSpace(asString(currentMajor["major_chapter_id"], ""))
	isZero := mid == "0" || strings.HasPrefix(subID, "0.")
	mTitleClean := firstNonEmpty(sanitizeTitleWithID(asString(currentMajor["major_title"], ""), mid), strings.TrimSpace(asString(currentMajor["major_title"], "")))
	if mTitleClean != "" {
		currentMajor["major_title"] = mTitleClean
	}
	headerTitle := firstNonEmpty(sanitizeTitleWithID(firstNonEmpty(asString(currentMajor["chapter_header_title"], ""), mTitleClean), mid), mTitleClean)
	currentMajor["chapter_header_title"] = headerTitle
	headerLead := strings.TrimSpace(asString(currentMajor["chapter_header_lead"], ""))
	reqImgs, _ := withMajorImageIDs(normalizeImageList(currentSub["required_images"]), mid, 1)
	currentSub["required_images"] = reqImgs

	if isZero {
		return writeZeroChapterSection(ctx, st, currentSub, subID, subTitle, mTitleClean, ctxMat, ctxGap)
	}
	return writeMainSection(ctx, st, currentMajor, currentSub, subID, subTitle, mid, mTitleClean, headerTitle, headerLead, ctxMat, ctxGap, ctxSections, reqIDs, reqImgs)
}

func writeZeroChapterSection(ctx context.Context, st *state.PaperWriterState, currentSub map[string]any, subID, subTitle, mTitleClean, ctxMat, ctxGap string) error {
	if minBlk := buildZeroChapterMinimalBlock(st, subID, subTitle); minBlk != "" {
		upsertCompletedSection(st, currentSub, subID, subTitle, mTitleClean, minBlk, false)
		saveLLMCallCheckpoint(st, "node_writer")
		return nil
	}
	prompt := prompts.Render("zero_chapter_writer", map[string]string{
		"language":          st.Language,
		"topic":             strings.TrimSpace(st.Topic),
		"sub_chapter_id":    subID,
		"sub_title":         subTitle,
		"user_requirements": st.UserRequirements,
		"existing_material": ctxMat,
		"research_gap_all":  ctxGap,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_writer", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_writer")
	var draft string
	if subID == "0.4" {
		rawList := coerceListOrNil(resp)
		var kws []string
		seen := make(map[string]bool)
		for _, it := range rawList {
			s := strings.TrimSpace(bulletPrefixRe.ReplaceAllString(fmt.Sprintf("%v", it), ""))
			if s != "" && !seen[strings.ToLower(s)] {
				seen[strings.ToLower(s)] = true
				kws = append(kws, s)
			}
		}
		if len(kws) > 8 {
			kws = kws[:8]
		}
		if len(kws) > 0 {
			draft = buildKeywordsBlock(kws, st.Language)
		} else {
			draft = defaultZeroChapterSubsection(subID, st.Language)
		}
	} else {
		draft = normalizeZeroChapterContent(stripMarkdownFences(resp))
		if draft == "" {
			draft = defaultZeroChapterSubsection(subID, st.Language)
		}
	}
	upsertCompletedSection(st, currentSub, subID, subTitle, mTitleClean, draft, false)
	saveLLMCallCheckpoint(st, "node_writer")
	return nil
}

func writeMainSection(
	ctx context.Context,
	st *state.PaperWriterState,
	currentMajor, currentSub map[string]any,
	subID, subTitle, mid, mTitleClean, headerTitle, headerLead, ctxMat, ctxGap, ctxSections string,
	reqIDs []string,
	reqImgs []map[string]string,
) error {
	v2Ctx := BuildWriterRAGAndContext(st, currentMajor, currentSub, reqIDs)
	if v2Ctx.OffloadedHandlesBlock != "" {
		ctxSections = strings.TrimSpace(ctxSections + "\n\n[Offloaded Section Handles (on-demand via read_draft_section)]\n" + v2Ctx.OffloadedHandlesBlock)
	}
	bpBytes, _ := json.MarshalIndent(currentSub["paragraph_blueprints"], "", "  ")
	imgBytes, _ := json.MarshalIndent(reqImgs, "", "  ")
	gKey := strings.TrimSpace(asString(currentSub["selected_guidance_key"], "none"))
	selGuidance := "未指定模块写作指导建议。"
	if gKey != "none" && gKey != "" {
		if gTxt := st.WritingGuidanceLibrary[gKey]; gTxt != "" {
			selGuidance = gTxt
		}
	}
	prompt := prompts.Render("writer", map[string]string{
		"major_chapter_id":        mid,
		"major_title":             mTitleClean,
		"chapter_header_title":    headerTitle,
		"chapter_header_lead":     headerLead,
		"sub_chapter_id":          subID,
		"sub_title":               subTitle,
		"architecture_role":       asString(currentSub["architecture_role"], ""),
		"content_anchors":         asString(currentSub["content_anchors"], ""),
		"expected_words":          asString(currentSub["expected_words"], ""),
		"paragraph_blueprints":    string(bpBytes),
		"existing_material":       ctxMat,
		"research_gap_all":        ctxGap,
		"existing_sections":       ctxSections,
		"constraint_ledger":       v2Ctx.LedgerBlock,
		"retrieved_evidence":      v2Ctx.RetrievedEvidence,
		"long_term_memory":        v2Ctx.LongTermMemory,
		"selected_writing_guidance": selGuidance,
		"required_images":         string(imgBytes),
		"language":                st.Language,
		"user_requirements":       st.UserRequirements,
		"is_zero_chapter":         "false",
		"target_reminder":         fmt.Sprintf("Only write subsection %s %s. Do not write any other subsection or previous chapter content.", subID, subTitle),
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_writer", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_writer")
	draft := stripMarkdownFences(resp)
	if draft == "" {
		draft = fmt.Sprintf("### %s %s\n\n[LLM 响应为空，待补写]", subID, subTitle)
	}
	draft, _ = VerifyAndRepairCitations(st, subID, draft, v2Ctx.Retriever, func(bad, inst string) (string, error) {
		rp := fmt.Sprintf("%s\n\n<Citation_Repair_Required>\n%s\nPrevious Draft:\n%s\nRewrite fixing ONLY citation/factual grounding issues.\n</Citation_Repair_Required>", prompt, inst, bad)
		rr, err := CallLLMSafe(ctx, rp, st.Model, "citation_repair", false)
		return stripMarkdownFences(rr), err
	}, 2)
	if strings.HasSuffix(subID, ".1") {
		draft = ensureChapterHeaderInFirstSubsection(draft, mid, headerTitle, headerLead, asString(currentMajor["chapter_opening_markdown"], ""))
	}
	draft = ensureImageBlocksInDraft(draft, reqImgs)
	upsertCompletedSection(st, currentSub, subID, subTitle, mTitleClean, draft, true)
	saveLLMCallCheckpoint(st, "node_writer")
	return nil
}

func upsertCompletedSection(st *state.PaperWriterState, currentSub map[string]any, subID, subTitle, majorTitle, content string, offload bool) {
	currentSub["draft_content"] = content
	var existing map[string]any
	for _, s := range st.CompletedSections {
		if strings.TrimSpace(asString(s["sub_chapter_id"], "")) == subID {
			existing = s
			break
		}
	}
	if existing != nil {
		existing["content"] = content
		existing["title"] = subTitle
		existing["major_title"] = majorTitle
	} else {
		st.CompletedSections = append(st.CompletedSections, map[string]any{
			"actual_order_index": len(st.CompletedSections) + 1,
			"major_title":        majorTitle,
			"sub_chapter_id":     subID,
			"title":              subTitle,
			"content":            content,
		})
	}
	if offload {
		RecordOffloadedSection(st, subID, subTitle, content)
	}
	keptStale := st.StaleSubIDs[:0]
	for _, x := range st.StaleSubIDs {
		if x != subID {
			keptStale = append(keptStale, x)
		}
	}
	st.StaleSubIDs = keptStale
}
