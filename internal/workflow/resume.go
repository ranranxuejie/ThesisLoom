package workflow

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/paths"
	"thesisloom/internal/state"
)

func completedSubIDSet(st *state.PaperWriterState) map[string]bool {
	done := make(map[string]bool)
	for _, sec := range st.CompletedSections {
		if sid := strings.TrimSpace(asString(sec["sub_chapter_id"], "")); sid != "" {
			done[sid] = true
		}
	}
	return done
}

func outlineSubIDSet(st *state.PaperWriterState) map[string]bool {
	out := make(map[string]bool)
	for _, major := range st.Outline {
		if rawSubs, ok := major["sub_sections"].([]any); ok {
			for _, rs := range rawSubs {
				if sm, ok2 := rs.(map[string]any); ok2 {
					if sid := strings.TrimSpace(asString(sm["sub_chapter_id"], "")); sid != "" {
						out[sid] = true
					}
				}
			}
		}
	}
	return out
}

func isSubset(sub, super map[string]bool) bool {
	for k := range sub {
		if !super[k] {
			return false
		}
	}
	return true
}

func majorSubSections(major map[string]any) []map[string]any {
	var out []map[string]any
	if rawSubs, ok := major["sub_sections"].([]any); ok {
		for _, rs := range rawSubs {
			if sm, ok2 := rs.(map[string]any); ok2 {
				out = append(out, sm)
			}
		}
	}
	return out
}

func majorHasPlannerCache(major map[string]any) bool {
	if coerceBool(major["planner_done"], false) {
		return true
	}
	for _, sub := range majorSubSections(major) {
		if rt, ok := sub["context_routing"].(map[string]any); ok && len(rt) > 0 {
			return true
		}
		if bp, ok := sub["paragraph_blueprints"].([]any); ok && len(bp) > 0 {
			return true
		}
		if strings.TrimSpace(asString(sub["selected_guidance_key"], "")) != "" || strings.TrimSpace(asString(sub["guidance_reason"], "")) != "" {
			return true
		}
	}
	return false
}

func majorHasHeaderCache(major map[string]any) bool {
	if strings.TrimSpace(asString(major["major_chapter_id"], "")) == "0" || coerceBool(major["chapter_header_ready"], false) {
		return true
	}
	return strings.TrimSpace(asString(major["chapter_header_title"], "")) != "" || strings.TrimSpace(asString(major["chapter_header_lead"], "")) != ""
}

func majorHasOpeningCache(major map[string]any) bool {
	if strings.TrimSpace(asString(major["major_chapter_id"], "")) == "0" || coerceBool(major["chapter_opening_ready"], false) {
		return true
	}
	return strings.TrimSpace(asString(major["chapter_opening_markdown"], "")) != ""
}

func refreshDraftingNextSteps(st *state.PaperWriterState, doneSubIDs map[string]bool) {
	queue := append([]map[string]any(nil), st.Outline...)
	sort.SliceStable(queue, func(i, j int) bool {
		wi := asInt(queue[i]["writing_order"])
		if wi == 0 {
			wi = 999
		}
		wj := asInt(queue[j]["writing_order"])
		if wj == 0 {
			wj = 999
		}
		return wi < wj
	})
	now := time.Now().Format("2006-01-02 15:04:05")
	var rows []map[string]any
	order := 0
	for _, major := range queue {
		mid := strings.TrimSpace(asString(major["major_chapter_id"], ""))
		mt := strings.TrimSpace(asString(major["major_title"], ""))
		for _, sub := range majorSubSections(major) {
			sid := strings.TrimSpace(asString(sub["sub_chapter_id"], ""))
			if sid == "" {
				continue
			}
			order++
			status := "todo"
			if doneSubIDs[sid] {
				status = "done"
			}
			rows = append(rows, map[string]any{
				"phase":            "drafting",
				"order":            order,
				"major_chapter_id": mid,
				"major_title":      mt,
				"sub_chapter_id":   sid,
				"sub_title":        strings.TrimSpace(asString(sub["sub_title"], "")),
				"status":           status,
				"updated_at":       now,
			})
		}
	}
	st.NextStepsPlan = rows
	st.NextStepsUpdatedAt = now
}

func markDraftingStepDone(st *state.PaperWriterState, subID string) {
	now := time.Now().Format("2006-01-02 15:04:05")
	changed := false
	for _, row := range st.NextStepsPlan {
		if strings.TrimSpace(asString(row["sub_chapter_id"], "")) == subID {
			if asString(row["status"], "") != "done" {
				row["status"] = "done"
				changed = true
			}
			row["updated_at"] = now
		}
	}
	if changed {
		st.NextStepsUpdatedAt = now
	}
}

var (
	revGlobalRe = regexp.MustCompile(`(?i)^###\s*GLOBAL\s*$`)
	revSubRe    = regexp.MustCompile(`(?i)^###\s*SUB\s+([0-9]+\.[0-9]+)\s*$`)
)

func parseManualRevisionNotes(notes string) map[string]string {
	res := map[string]string{}
	curKey := ""
	for _, ln := range strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
		tr := strings.TrimSpace(ln)
		if revGlobalRe.MatchString(tr) {
			curKey = "__global__"
			continue
		}
		if m := revSubRe.FindStringSubmatch(tr); m != nil {
			curKey = m[1]
			continue
		}
		if curKey != "" {
			if res[curKey] != "" {
				res[curKey] += "\n"
			}
			res[curKey] += ln
		}
	}
	for k, v := range res {
		if t := strings.TrimSpace(v); t == "" {
			delete(res, k)
		} else {
			res[k] = t
		}
	}
	return res
}

func attachManualRevisionInstruction(st *state.PaperWriterState, reviewItem map[string]any) map[string]any {
	subID := strings.TrimSpace(asString(reviewItem["sub_chapter_id"], ""))
	if subID == "" {
		return reviewItem
	}
	notes := parseManualRevisionNotes(st.ManualRevisionNotes)
	var comb []string
	if g := notes["__global__"]; g != "" {
		comb = append(comb, "[GLOBAL]\n"+g)
	}
	if s := notes[subID]; s != "" {
		comb = append(comb, "[SUB "+subID+"]\n"+s)
	}
	if len(comb) == 0 {
		return reviewItem
	}
	cp := copyMap(reviewItem)
	cp["manual_instruction"] = strings.Join(comb, "\n\n")
	return cp
}

func inferResumePhase(st *state.PaperWriterState) string {
	cur := strings.ToLower(strings.TrimSpace(st.WorkflowPhase))
	if cur == "done" {
		return "done"
	}
	outSubs := outlineSubIDSet(st)
	compSubs := completedSubIDSet(st)
	draftComplete := len(compSubs) > 0 && (len(outSubs) == 0 || isSubset(outSubs, compSubs))
	hasRevMarkers := cur == "reviewing" || st.ReviewRound > 0 || len(st.ReviewedSections) > 0 || len(st.RewriteDoneSubIDs) > 0
	if hasRevMarkers && draftComplete {
		return "reviewing"
	}
	if cur == "review_pending" {
		if draftComplete {
			return "review_pending"
		}
		return "drafting"
	}
	if len(compSubs) > 0 || draftComplete {
		if draftComplete {
			return "review_pending"
		}
		return "drafting"
	}
	if len(st.Outline) > 0 && !(cur == "pre_research" && len(compSubs) == 0 && !st.PreDoneRelatedConfirm && !st.PreDoneResearchGaps) {
		return "drafting"
	}
	if (strings.TrimSpace(st.ResearchGaps) != "" || st.PreDoneResearchGaps) && !(cur == "pre_research" && len(compSubs) == 0 && !st.PreDoneResearchGaps) {
		return "drafting"
	}
	if st.PendingAction == "enter_reviewing" {
		if draftComplete {
			return "review_pending"
		}
		return "drafting"
	}
	if st.PendingAction == "set_architecture_force_continue" {
		return "drafting"
	}
	return "pre_research"
}

func repairResumeState(st *state.PaperWriterState) []string {
	var notes []string
	compSubs := completedSubIDSet(st)
	curPhase := strings.ToLower(strings.TrimSpace(st.WorkflowPhase))
	hasLater := len(compSubs) > 0 || curPhase == "drafting" || curPhase == "review_pending" || curPhase == "reviewing" || curPhase == "done"
	if !isEmptyTopic(st.Topic) && st.EnableAutoTitle == nil {
		f := false
		st.EnableAutoTitle = &f
		if !st.PreDoneTitle {
			st.PreDoneTitle = true
		}
		notes = append(notes, "auto_title_state_repaired")
	}
	if st.EnableAutoTitle != nil && !*st.EnableAutoTitle && !st.PreDoneTitle {
		st.PreDoneTitle = true
		notes = append(notes, "auto_title_marked_done_by_choice")
	}
	if len(st.SearchQueries) > 0 && !st.PreDoneQueryBuilder {
		st.PreDoneQueryBuilder = true
		notes = append(notes, "query_builder_marked_done")
	}
	if st.EnablePaperSearch == nil && st.PreDoneQueryBuilder {
		t := true
		st.EnablePaperSearch = &t
	}
	if strings.TrimSpace(st.RelatedWorksSummary) == "" && (hasLater || st.PreDonePaperSearch || st.PreDoneRelatedConfirm) {
		if txt := state.ReadTextIfExists(st.RelatedWorksPath); txt != "" {
			st.RelatedWorksSummary = txt
			notes = append(notes, "related_works_summary_restored")
		}
	}
	if len(compSubs) > 0 && !st.PreDoneRelatedConfirm {
		st.PreDoneRelatedConfirm = true
		notes = append(notes, "related_works_confirm_marked_done")
	}
	if strings.TrimSpace(st.ResearchGaps) == "" && (hasLater || st.PreDoneResearchGaps) {
		if txt := state.ReadTextIfExists(st.ResearchGapOutputPath); txt != "" {
			st.ResearchGaps = txt
			notes = append(notes, "research_gaps_restored_from_file")
		}
	}
	if len(st.Outline) > 0 && !st.ArchitecturePassed && st.PendingAction != "set_architecture_force_continue" && (hasLater || st.PreDoneResearchGaps) {
		st.ArchitecturePassed = true
		notes = append(notes, "architecture_passed_inferred")
	}
	if inf := inferResumePhase(st); inf != st.WorkflowPhase {
		notes = append(notes, "phase:"+st.WorkflowPhase+"->"+inf)
		st.WorkflowPhase = inf
	}
	return notes
}

func reconcileMidrunChanges(st *state.PaperWriterState, token *ctxeng.CancellationToken, ckptPath string) {
	if token == nil {
		return
	}
	changed := token.DetectRequirementChange()
	if len(changed) == 0 {
		return
	}
	revPath := firstNonEmpty(strings.TrimSpace(st.ManualRevisionPath), paths.ProjectPath("inputs", "revision_requests.md"))
	newRev := state.ReadTextIfExists(revPath)
	oldRev := st.LastRevisionNotesSnapshot
	var compIDs []string
	for k := range completedSubIDSet(st) {
		compIDs = append(compIDs, k)
	}
	sort.Strings(compIDs)
	plan := ctxeng.ClassifyDelta(oldRev, newRev, compIDs, st.Outline)
	token.AcknowledgeChanges()
	st.LastRevisionNotesSnapshot = newRev
	st.ManualRevisionNotes = newRev
	if plan.DeltaType == "none" {
		return
	}
	existing := make(map[string]bool, len(st.StaleSubIDs))
	for _, s := range st.StaleSubIDs {
		existing[s] = true
	}
	for _, s := range plan.AffectedSubIDs {
		existing[s] = true
	}
	var mergedStale []string
	for k := range existing {
		mergedStale = append(mergedStale, k)
	}
	sort.Strings(mergedStale)
	st.StaleSubIDs = mergedStale
	ledger := ctxeng.ConstraintLedgerFromMap(st.ConstraintLedger)
	for _, ln := range plan.NewConstraints {
		ledger.IngestTextConstraints(ln)
	}
	st.ConstraintLedger = ledger.ToMap()
	st.ReconciliationHistory = append(st.ReconciliationHistory, map[string]any{
		"time": time.Now().Format("2006-01-02 15:04:05"), "delta_type": plan.DeltaType,
		"stale_sub_ids": mergedStale, "preserved_sub_ids": plan.PreservedSubIDs, "reason": plan.Reason,
	})
	if len(st.ReconciliationHistory) > 30 {
		st.ReconciliationHistory = st.ReconciliationHistory[len(st.ReconciliationHistory)-30:]
	}
	saveCheckpointWithEvent(st, ckptPath, "midrun_reconcile:"+plan.DeltaType, "reconciler", st.CurrentMajorChapterID, st.CurrentSubChapterID)
}

func ensureManualRevisionTemplate(p string) {
	if _, err := os.Stat(p); err == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	tpl := "# Manual Revision Instructions\n\n### GLOBAL\n- 全文要求\n\n### SUB 2.1\n- 2.1 小节修改建议\n"
	_ = os.WriteFile(p, []byte(tpl), 0o644)
}

func saveCheckpointWithEvent(st *state.PaperWriterState, ckptPath, reason, node, majorID, subID string) {
	st.RuntimeCheckpointPath = ckptPath
	st.MarkProgress(node, reason, majorID, subID)
	_ = state.SaveStateCheckpoint(st, ckptPath)
	AppendEvent("detail", "checkpoint: "+reason, map[string]any{
		"node": st.CurrentNode, "major_id": st.CurrentMajorChapterID,
		"sub_id": st.CurrentSubChapterID, "phase": st.WorkflowPhase,
	})
}

func toProjectAbs(p string) string {
	raw := strings.TrimSpace(p)
	if raw == "" {
		return raw
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") || strings.Contains(norm, ":") || strings.Contains(norm, "..") {
		return raw
	}
	return paths.AbsolutePathInProject(norm)
}
