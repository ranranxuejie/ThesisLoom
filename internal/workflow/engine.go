package workflow

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
	"thesisloom/internal/state"
)

func scoreResumeCheckpoint(p, model, topic string) (int, time.Time) {
	score := 0
	var mt time.Time
	if info, err := os.Stat(p); err == nil {
		mt = info.ModTime()
	}
	fn := strings.ToLower(filepath.Base(p))
	sm := strings.ToLower(state.SafeToken(model))
	tDisp := topic
	if strings.TrimSpace(tDisp) == "" {
		tDisp = "auto_title_pending"
	}
	stTok := strings.ToLower(state.SafeToken(tDisp))
	if sm != "" && strings.Contains(fn, sm) {
		score += 15
	}
	if stTok != "" && strings.Contains(fn, stTok) {
		score += 12
	}
	payload, err := state.LoadStateCheckpoint(p)
	if err != nil {
		return score, mt
	}
	switch strings.ToLower(strings.TrimSpace(asString(payload["workflow_phase"], ""))) {
	case "done":
		score += 80
	case "reviewing", "review_pending":
		score += 60
	case "drafting":
		score += 45
	case "pre_research":
		score += 15
	}
	if len(state.CoerceOutlineList(payload["outline"])) > 0 {
		score += 80
	}
	if comp, ok := payload["completed_sections"].([]any); ok {
		cnt := 0
		for _, it := range comp {
			if _, ok2 := it.(map[string]any); ok2 {
				cnt++
			}
		}
		if cnt*6 > 60 {
			score += 60
		} else {
			score += cnt * 6
		}
	}
	if coerceBool(payload["architecture_passed"], false) {
		score += 20
	}
	if qs, ok := payload["search_queries"].([]any); ok && len(qs) > 0 {
		score += 8
	}
	return score, mt
}

func selectBestResumeCheckpoint(defaultCkpt, model, topic, promptLang string) string {
	seen := make(map[string]bool)
	var cands []string
	addCand := func(p string) {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return
		}
		if _, err := os.Stat(trimmed); err != nil {
			return
		}
		norm := strings.ToLower(filepath.Clean(trimmed))
		if seen[norm] {
			return
		}
		seen[norm] = true
		cands = append(cands, trimmed)
	}
	addCand(defaultCkpt)
	addCand(state.FindLatestCheckpointForResume(model, promptLang))
	if files, _ := filepath.Glob(paths.ProjectPath("completed_history", "*_checkpoint.json")); len(files) > 0 {
		sort.Slice(files, func(i, j int) bool {
			si, _ := os.Stat(files[i])
			sj, _ := os.Stat(files[j])
			if si == nil || sj == nil {
				return files[i] > files[j]
			}
			return si.ModTime().After(sj.ModTime())
		})
		for i := 0; i < len(files) && i < 8; i++ {
			addCand(files[i])
		}
	}
	if len(cands) == 0 {
		return defaultCkpt
	}
	best := cands[0]
	bestScore, bestTime := scoreResumeCheckpoint(best, model, topic)
	for _, c := range cands[1:] {
		sc, tm := scoreResumeCheckpoint(c, model, topic)
		if sc > bestScore || (sc == bestScore && tm.After(bestTime)) {
			best, bestScore, bestTime = c, sc, tm
		}
	}
	return best
}

func waitForAction(ctx context.Context, st *state.PaperWriterState, ckptPath, actionName, promptMsg, node, mode string) (map[string]any, error) {
	st.PendingAction = actionName
	st.PendingActionMessage = promptMsg
	saveCheckpointWithEvent(st, ckptPath, "wait_"+actionName, node, st.CurrentMajorChapterID, st.CurrentSubChapterID)
	WriteRuntimeStatus("waiting_action", promptMsg, map[string]any{
		"pending_action": actionName, "node": node, "interaction_mode": mode,
	})
	AppendEvent("key", "等待动作: "+actionName, map[string]any{"node": node, "interaction_mode": mode})

	if mode == "cli" {
		fmt.Printf("| [CLI] %s\n", promptMsg)
		reader := bufio.NewReader(os.Stdin)
		action := map[string]any{"action": actionName}
		switch actionName {
		case "set_enable_search", "set_architecture_force_continue":
			fmt.Print("| Confirm? [y/N]: ")
			ln, _ := reader.ReadString('\n')
			low := strings.ToLower(strings.TrimSpace(ln))
			action["value"] = low == "y" || low == "yes" || low == "1" || low == "true"
		case "confirm_next_review_round", "set_enable_auto_title":
			fmt.Print("| Confirm? [Y/n]: ")
			ln, _ := reader.ReadString('\n')
			low := strings.ToLower(strings.TrimSpace(ln))
			val := low != "n" && low != "no" && low != "0" && low != "false"
			if actionName == "confirm_next_review_round" {
				action["continue"] = val
			} else {
				action["value"] = val
			}
		case "enter_reviewing":
			fmt.Print("| Load custom requirements? [Y/n]: ")
			ln, _ := reader.ReadString('\n')
			low := strings.ToLower(strings.TrimSpace(ln))
			action["load_requirements"] = low != "n" && low != "no" && low != "0" && low != "false"
			action["requirements_path"] = "inputs/write_requests.md"
		default:
			fmt.Print("| Press Enter to continue...")
			_, _ = reader.ReadString('\n')
		}
		st.PendingAction = ""
		st.PendingActionMessage = ""
		saveCheckpointWithEvent(st, ckptPath, "action_"+actionName+"_received", node, st.CurrentMajorChapterID, st.CurrentSubChapterID)
		WriteRuntimeStatus("running", "已接收动作: "+actionName, map[string]any{"node": node, "interaction_mode": mode})
		return action, nil
	}

	for {
		if err := checkStop(ctx, mode, node, st.WorkflowPhase); err != nil {
			return nil, err
		}
		if action := consumeAction(actionName); action != nil {
			st.PendingAction = ""
			st.PendingActionMessage = ""
			saveCheckpointWithEvent(st, ckptPath, "action_"+actionName+"_received", node, st.CurrentMajorChapterID, st.CurrentSubChapterID)
			WriteRuntimeStatus("running", "已接收动作: "+actionName, map[string]any{"node": node, "interaction_mode": mode})
			AppendEvent("key", "已接收动作: "+actionName, map[string]any{"node": node, "interaction_mode": mode})
			return action, nil
		}
		time.Sleep(800 * time.Millisecond)
	}
}

func waitForRetryAction(ctx context.Context, mode string) error {
	if mode == "cli" {
		fmt.Println("| [CLI] LLM 调用失败已暂停。按回车继续重试...")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		return nil
	}
	WriteRuntimeStatus("waiting_action", "LLM 连续重试失败，等待前端点击“继续重试”。", map[string]any{
		"interaction_mode":       mode,
		"pending_action":         "retry_after_llm_failure",
		"pending_action_message": "请在前端点击‘继续重试’，系统将从最近断点自动续跑。",
	})
	for {
		if err := checkStop(ctx, mode, "llm_retry", "runtime_retry"); err != nil {
			return err
		}
		if act := consumeAction("retry_after_llm_failure"); act != nil {
			WriteRuntimeStatus("running", "已接收动作: retry_after_llm_failure", map[string]any{"interaction_mode": mode})
			AppendEvent("key", "已接收动作: retry_after_llm_failure", map[string]any{"interaction_mode": mode})
			return nil
		}
		time.Sleep(800 * time.Millisecond)
	}
}

func RunWorkflow(ctx context.Context, mode string, forceResume bool) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "web" && mode != "cli" {
		mode = "web"
	}
	_ = os.MkdirAll(paths.ProjectPath("completed_history"), 0o755)
	WriteRuntimeStatus("starting", "workflow 正在启动", map[string]any{"interaction_mode": mode})
	AppendEvent("key", "workflow 启动", map[string]any{"interaction_mode": mode})

	if err := waitForManualResumeOnStart(ctx, mode, forceResume); err != nil {
		return err
	}
	rawInputs := map[string]any{}
	if txt, err := paths.ReadFileText(state.ResolveInputsPath()); err == nil {
		_ = json.Unmarshal([]byte(txt), &rawInputs)
	}
	tempState := state.NewPaperWriterState(rawInputs, true)
	outPath, ckptPath := state.BuildOutputPaths(tempState.Model, tempState.Topic, tempState.GetPromptLanguage())

	var selected string
	if forceResume {
		selected = ckptPath
		if _, err := os.Stat(selected); err != nil {
			selected = state.FindLatestCheckpointForResume(tempState.Model, tempState.GetPromptLanguage())
		}
	} else {
		selected = selectBestResumeCheckpoint(ckptPath, tempState.Model, tempState.Topic, tempState.GetPromptLanguage())
	}
	if selected != "" {
		if _, err := os.Stat(selected); err == nil {
			ckptPath = selected
			if fbOut := state.OutputPathFromCheckpoint(selected); fbOut != "" {
				outPath = fbOut
			}
		}
	}

	var st *state.PaperWriterState
	_, ckptExistsErr := os.Stat(ckptPath)
	if ckptExistsErr == nil {
		if ckptData, err := state.LoadStateCheckpoint(ckptPath); err == nil {
			st = state.NewPaperWriterState(ckptData, false)
			st.RuntimeCheckpointPath = ckptPath
			st.ResumeCount++
			notes := repairResumeState(st)
			saveCheckpointWithEvent(st, ckptPath, "resume_from_checkpoint", "resume", st.CurrentMajorChapterID, st.CurrentSubChapterID)
			if len(notes) > 0 {
				AppendEvent("key", "断点修复: "+strings.Join(notes, ", "), map[string]any{
					"node": "resume", "phase": st.WorkflowPhase, "interaction_mode": mode,
				})
			}
			WriteRuntimeStatus("running", "已恢复到 "+st.WorkflowPhase, map[string]any{"interaction_mode": mode})
			AppendEvent("key", "断点恢复: "+st.WorkflowPhase, map[string]any{"interaction_mode": mode})
		}
	}
	if st == nil {
		st = tempState
		st.RuntimeCheckpointPath = ckptPath
		WriteRuntimeStatus("running", "从初始输入启动", map[string]any{"interaction_mode": mode})
		AppendEvent("key", "从初始输入启动", map[string]any{"interaction_mode": mode})
	}

	tid := observability.WithTraceID(ctx, st.TraceID)
	runCtx := tid
	st.TraceID = observability.ActiveTraceID(runCtx)
	SyncStateConstraintLedger(st)
	revWatch := firstNonEmpty(strings.TrimSpace(st.ManualRevisionPath), paths.ProjectPath("inputs", "revision_requests.md"))
	reqWatch := paths.ProjectPath("inputs", "write_requests.md")
	if st.LastRevisionNotesSnapshot == "" {
		st.LastRevisionNotesSnapshot = state.ReadTextIfExists(revWatch)
	}
	cancelTok := ctxeng.NewCancellationToken(runCtx, []string{revWatch, reqWatch})
	st.AutoApplySavedActions = false

	if ckptExistsErr != nil && mode == "web" {
		if err := timedCall(runCtx, "wait_confirm_inputs_ready", "pre_start", st.WorkflowPhase, mode, func(c context.Context) error {
			_, e := waitForAction(c, st, ckptPath, "confirm_inputs_ready", "请在 Web 面板编辑并保存 inputs.json，完成后点击开始工作流。", "pre_start", mode)
			return e
		}); err != nil {
			return err
		}
		if txt, err := paths.ReadFileText(state.ResolveInputsPath()); err == nil {
			var rel map[string]any
			if json.Unmarshal([]byte(txt), &rel) == nil {
				if t := strings.TrimSpace(asString(rel["topic"], "")); t != "" {
					st.Topic = t
				}
				if m := strings.TrimSpace(asString(rel["model"], "")); m != "" {
					st.Model = m
				}
				if l := strings.TrimSpace(asString(rel["language"], "")); l != "" {
					st.Language = l
				}
				st.UserRequirements = firstNonEmpty(asString(rel["write_requests"], ""), asString(rel["user_requirements"], ""), st.UserRequirements)
			}
		}
		saveCheckpointWithEvent(st, ckptPath, "inputs_confirmed", "pre_start", "", "")
		AppendEvent("key", "inputs 已确认，开始流程", map[string]any{"interaction_mode": mode})
	}

	if st.WorkflowPhase == "drafting" && strings.TrimSpace(st.ResearchGaps) == "" && len(st.Outline) == 0 && len(completedSubIDSet(st)) == 0 {
		st.WorkflowPhase = "pre_research"
		saveCheckpointWithEvent(st, ckptPath, "migrate_to_pre_research", "phase_migration", "", "")
	}
	if err := executePreResearchPhase(runCtx, st, &outPath, &ckptPath, mode); err != nil {
		return err
	}
	if err := executeDraftingPhase(runCtx, st, outPath, ckptPath, mode, cancelTok); err != nil {
		return err
	}
	return executeReviewPhase(runCtx, st, outPath, ckptPath, mode, cancelTok)
}

func executePreResearchPhase(ctx context.Context, st *state.PaperWriterState, outPath, ckptPath *string, mode string) error {
	if st.WorkflowPhase != "pre_research" {
		return nil
	}
	if len(completedSubIDSet(st)) > 0 {
		st.PreDoneTitle = true
		st.PreDoneRelatedConfirm = true
		st.PreDoneResearchGaps = true
		st.WorkflowPhase = "drafting"
		saveCheckpointWithEvent(st, *ckptPath, "skip_pre_research_existing_drafting_progress", "pre_research", "", "")
		return nil
	}
	if isEmptyTopic(st.Topic) {
		if ti := state.LoadTopicFromInputsJSON(); ti != "" {
			st.Topic = ti
			saveCheckpointWithEvent(st, *ckptPath, "topic_synced_from_inputs", "pre_research", "", "")
		}
	}
	hasValidTopic := !isEmptyTopic(st.Topic)
	if hasValidTopic && st.EnableAutoTitle == nil {
		f := false
		st.EnableAutoTitle = &f
		st.PreDoneTitle = true
	} else if !hasValidTopic && st.EnableAutoTitle == nil {
		t := true
		st.EnableAutoTitle = &t
	}
	if st.EnableAutoTitle != nil && *st.EnableAutoTitle && !st.PreDoneTitle {
		if err := timedCall(ctx, "node_title_builder", "node_title_builder", st.WorkflowPhase, mode, func(c context.Context) error {
			return NodeTitleBuilder(c, st)
		}); err != nil {
			return err
		}
		st.PreDoneTitle = true
		saveCheckpointWithEvent(st, *ckptPath, "node_title_builder_done", "node_title_builder", "", "")
		*outPath, *ckptPath = state.MigratePathsAfterTopicUpdate(st.Model, st.Topic, st.GetPromptLanguage(), *outPath, *ckptPath)
		saveCheckpointWithEvent(st, *ckptPath, "checkpoint_path_migrated_after_title", "node_title_builder", "", "")
	} else {
		st.PreDoneTitle = true
	}
	if st.EnablePaperSearch == nil {
		if err := timedCall(ctx, "wait_set_enable_search", "pre_research", st.WorkflowPhase, mode, func(c context.Context) error {
			act, e := waitForAction(c, st, *ckptPath, "set_enable_search", "请在【流程】面板选择是否执行文献检索。", "pre_research", mode)
			if e == nil {
				v := coerceBool(act["value"], true)
				st.EnablePaperSearch = &v
			}
			return e
		}); err != nil {
			return err
		}
		saveCheckpointWithEvent(st, *ckptPath, "set_enable_paper_search", "pre_research", "", "")
	}
	if st.EnablePaperSearch != nil && *st.EnablePaperSearch {
		if !st.PreDoneQueryBuilder {
			if err := timedCall(ctx, "node_search_query_builder", "node_search_query_builder", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeSearchQueryBuilder(c, st)
			}); err != nil {
				return err
			}
			st.PreDoneQueryBuilder = true
			saveCheckpointWithEvent(st, *ckptPath, "node_search_query_builder_done", "node_search_query_builder", "", "")
		}
		if !st.PreDonePaperSearch {
			if err := timedCall(ctx, "node_search_paper", "node_search_paper", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeSearchPaper(c, st)
			}); err != nil {
				return err
			}
			st.PreDonePaperSearch = true
			saveCheckpointWithEvent(st, *ckptPath, "node_search_paper_done", "node_search_paper", "", "")
		}
		if !st.PreDoneRelatedConfirm {
			if err := timedCall(ctx, "wait_confirm_related_works", "pre_research", st.WorkflowPhase, mode, func(c context.Context) error {
				_, e := waitForAction(c, st, *ckptPath, "confirm_related_works", "文献检索已完成。请先补充 "+st.RelatedWorksPath+"，然后在 Web 中点击继续。", "pre_research", mode)
				return e
			}); err != nil {
				return err
			}
			st.WaitForManualRelatedWorks = false
			st.PreDoneRelatedConfirm = true
			saveCheckpointWithEvent(st, *ckptPath, "manual_related_works_confirmed", "pre_research", "", "")
		}
	}
	if !st.PreDoneResearchGaps {
		if (st.EnablePaperSearch == nil || !*st.EnablePaperSearch) && st.ResearchGapOutputPath != "" {
			if info, err := os.Stat(st.ResearchGapOutputPath); err == nil && info.Size() > 0 {
				st.ResearchGaps = state.ReadTextIfExists(st.ResearchGapOutputPath)
				st.PreDoneResearchGaps = true
			}
		}
		if !st.PreDoneResearchGaps {
			if err := timedCall(ctx, "node_research_gaps", "node_research_gaps", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeResearchGaps(c, st)
			}); err != nil {
				return err
			}
			st.PreDoneResearchGaps = true
		}
	}
	st.WorkflowPhase = "drafting"
	saveCheckpointWithEvent(st, *ckptPath, "node_research_gaps_done", "node_research_gaps", "", "")
	return nil
}

func executeDraftingPhase(ctx context.Context, st *state.PaperWriterState, outPath, ckptPath, mode string, cancelTok *ctxeng.CancellationToken) error {
	if st.WorkflowPhase == "review_pending" || st.WorkflowPhase == "reviewing" {
		if !isSubset(outlineSubIDSet(st), completedSubIDSet(st)) || len(completedSubIDSet(st)) == 0 {
			st.WorkflowPhase = "drafting"
			saveCheckpointWithEvent(st, ckptPath, "review_phase_guard_redirect_to_drafting", "drafting", "", "")
		}
	}
	if st.WorkflowPhase != "drafting" {
		return nil
	}
	saveCheckpointWithEvent(st, ckptPath, "enter_drafting_phase", "drafting", "", "")
	if len(st.Outline) > 0 {
		if !st.ArchitecturePassed {
			st.ArchitecturePassed = true
			saveCheckpointWithEvent(st, ckptPath, "architecture_passed_via_existing_outline", "drafting", "", "")
		}
	} else if !st.ArchitecturePassed {
		maxR := st.MaxArchitectureReviewRounds
		if maxR <= 0 {
			maxR = 3
		}
		for i := 0; i < maxR; i++ {
			if err := checkStop(ctx, mode, "node_architect", st.WorkflowPhase); err != nil {
				return err
			}
			if err := timedCall(ctx, "node_architect", "node_architect", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeArchitect(c, st)
			}); err != nil {
				return err
			}
			saveCheckpointWithEvent(st, ckptPath, "node_architect_done", "node_architect", "", "")
			if !st.ArchitectureReviewEnabled || i == maxR-1 {
				st.ArchitecturePassed = true
				break
			}
			if err := timedCall(ctx, "node_architecture_review", "node_architecture_review", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeArchitectureReview(c, st)
			}); err != nil {
				return err
			}
			saveCheckpointWithEvent(st, ckptPath, "node_architecture_review_done", "node_architecture_review", "", "")
			if st.ArchitecturePassed {
				break
			}
			hasHigh := false
			for _, iss := range st.ArchitectureIssues {
				if strings.EqualFold(strings.TrimSpace(asString(iss["severity"], "")), "high") {
					hasHigh = true
					break
				}
			}
			if !hasHigh {
				var forceVal bool
				if err := timedCall(ctx, "wait_set_architecture_force_continue", "drafting", st.WorkflowPhase, mode, func(c context.Context) error {
					act, e := waitForAction(c, st, ckptPath, "set_architecture_force_continue", "架构审查仅剩中低优问题，是否人工放行？", "drafting", mode)
					if e == nil {
						forceVal = coerceBool(act["value"], false)
					}
					return e
				}); err != nil {
					return err
				}
				if forceVal {
					st.ArchitectureForceContinue = true
					st.ArchitecturePassed = true
					saveCheckpointWithEvent(st, ckptPath, "architecture_force_continue", "drafting", "", "")
					break
				}
			}
		}
		if !st.ArchitecturePassed {
			WriteRuntimeStatus("paused", "架构审查在最大轮次内未通过。", map[string]any{"interaction_mode": mode})
			return errors.New("ARCHITECTURE_REVIEW_NOT_PASSED")
		}
	}
	if len(st.Outline) > 12 {
		st.Outline = st.Outline[:12]
	}
	if !st.ImagePlanningDone {
		hasPlannerCache := false
		for _, m := range st.Outline {
			if majorHasPlannerCache(m) {
				hasPlannerCache = true
				break
			}
		}
		if len(completedSubIDSet(st)) > 0 || hasPlannerCache {
			st.ImagePlanningDone = true
		} else {
			if err := timedCall(ctx, "node_image_planner", "node_image_planner", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeImagePlanner(c, st)
			}); err != nil {
				return err
			}
			saveCheckpointWithEvent(st, ckptPath, "node_image_planner_done", "node_image_planner", "", "")
		}
	}
	return runDraftingMajorLoop(ctx, st, outPath, ckptPath, mode, cancelTok)
}

func runDraftingMajorLoop(ctx context.Context, st *state.PaperWriterState, outPath, ckptPath, mode string, cancelTok *ctxeng.CancellationToken) error {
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
	doneSubIDs := completedSubIDSet(st)
	for _, s := range st.StaleSubIDs {
		delete(doneSubIDs, s)
	}
	refreshDraftingNextSteps(st, doneSubIDs)
	saveCheckpointWithEvent(st, ckptPath, "drafting_next_steps_planned", "drafting", "", "")

	for _, major := range queue {
		mid := strings.TrimSpace(asString(major["major_chapter_id"], ""))
		subs := majorSubSections(major)
		var pending []map[string]any
		for _, sub := range subs {
			if !doneSubIDs[strings.TrimSpace(asString(sub["sub_chapter_id"], ""))] {
				pending = append(pending, sub)
			}
		}
		if len(pending) == 0 {
			continue
		}
		saveCheckpointWithEvent(st, ckptPath, "enter_major_chapter", "major_loop", mid, "")
		if !majorHasPlannerCache(major) {
			if err := timedCall(ctx, "node_planner", "node_planner", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodePlanner(c, st, major)
			}); err != nil {
				return err
			}
			major["planner_done"] = true
			saveCheckpointWithEvent(st, ckptPath, "node_planner_done", "node_planner", mid, "")
		}
		if !majorHasHeaderCache(major) {
			if err := timedCall(ctx, "node_chapter_header", "node_chapter_header", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeChapterHeader(c, st, major)
			}); err != nil {
				return err
			}
			major["chapter_header_ready"] = true
			saveCheckpointWithEvent(st, ckptPath, "node_chapter_header_done", "node_chapter_header", mid, "")
		}
		if !majorHasOpeningCache(major) {
			if err := timedCall(ctx, "node_chapter_opening", "node_chapter_opening", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeChapterOpening(c, st, major)
			}); err != nil {
				return err
			}
			major["chapter_opening_ready"] = true
			saveCheckpointWithEvent(st, ckptPath, "node_chapter_opening_done", "node_chapter_opening", mid, "")
		}
		for _, sub := range pending {
			reconcileMidrunChanges(st, cancelTok, ckptPath)
			sid := strings.TrimSpace(asString(sub["sub_chapter_id"], ""))
			saveCheckpointWithEvent(st, ckptPath, "before_node_writer", "node_writer", mid, sid)
			if err := timedCall(ctx, "node_writer", "node_writer", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeWriter(c, st, major, sub)
			}); err != nil {
				return err
			}
			_ = state.SaveMarkdownSnapshot(st, outPath)
			doneSubIDs[sid] = true
			markDraftingStepDone(st, sid)
			saveCheckpointWithEvent(st, ckptPath, "node_writer_done", "node_writer", mid, sid)
			AppendEvent("key", "写作完成: "+sid, map[string]any{"node": "node_writer"})
		}
	}
	if len(completedSubIDSet(st)) == 0 {
		WriteRuntimeStatus("error", "drafting 阶段未生成任何正文，无法进入审稿", map[string]any{"interaction_mode": mode})
		return errors.New("DRAFTING_NO_CONTENT")
	}
	st.WorkflowPhase = "review_pending"
	st.CurrentMajorChapterID = ""
	st.CurrentSubChapterID = ""
	_, _ = state.SaveVersionedSnapshot(st, outPath, "draft_initial")
	saveCheckpointWithEvent(st, ckptPath, "draft_initial_saved", "drafting_completed", "", "")
	return nil
}

func executeReviewPhase(ctx context.Context, st *state.PaperWriterState, outPath, ckptPath, mode string, cancelTok *ctxeng.CancellationToken) error {
	if st.WorkflowPhase == "review_pending" {
		ensureManualRevisionTemplate(st.ManualRevisionPath)
		var act map[string]any
		if err := timedCall(ctx, "wait_enter_reviewing", "review_pending", st.WorkflowPhase, mode, func(c context.Context) error {
			var e error
			act, e = waitForAction(c, st, ckptPath, "enter_reviewing", "请在 Web 面板确认是否进入审稿阶段，并可选择加载自定义修改要求文件。", "review_pending", mode)
			return e
		}); err != nil {
			return err
		}
		if coerceBool(act["load_requirements"], true) {
			reqP := toProjectAbs(firstNonEmpty(strings.TrimSpace(asString(act["requirements_path"], "")), "inputs/write_requests.md"))
			if txt := state.ReadTextIfExists(reqP); txt != "" {
				st.UserRequirements = txt
			}
		}
		if mrp := toProjectAbs(firstNonEmpty(strings.TrimSpace(asString(act["manual_revision_path"], "")), st.ManualRevisionPath)); mrp != "" {
			st.ManualRevisionPath = mrp
			ensureManualRevisionTemplate(st.ManualRevisionPath)
			st.ManualRevisionNotes = state.ReadTextIfExists(st.ManualRevisionPath)
		}
		st.WorkflowPhase = "reviewing"
		saveCheckpointWithEvent(st, ckptPath, "enter_reviewing_phase", "reviewing", "", "")
	}
	if st.WorkflowPhase != "reviewing" {
		return nil
	}
	st.MaxReviewRounds = state.MaxReviewRoundsSafetyLimit
	for r := 0; r < state.MaxReviewRoundsSafetyLimit; r++ {
		st.RewriteDoneSubIDs = []string{}
		if err := checkStop(ctx, mode, "reviewing", st.WorkflowPhase); err != nil {
			return err
		}
		st.ManualRevisionNotes = state.ReadTextIfExists(st.ManualRevisionPath)
		saveCheckpointWithEvent(st, ckptPath, "before_overall_review", "node_overall_review", "", "")
		if err := timedCall(ctx, "node_overall_review", "node_overall_review", st.WorkflowPhase, mode, func(c context.Context) error {
			return NodeOverallReview(c, st)
		}); err != nil {
			return err
		}
		saveCheckpointWithEvent(st, ckptPath, "node_overall_review_done", "node_overall_review", "", "")
		if err := timedCall(ctx, "node_major_review", "node_major_review", st.WorkflowPhase, mode, func(c context.Context) error {
			return NodeMajorReview(c, st)
		}); err != nil {
			return err
		}
		saveCheckpointWithEvent(st, ckptPath, "node_major_review_done", "node_major_review", "", "")
		if st.Passed {
			st.WorkflowPhase = "done"
			_, _ = state.SaveVersionedSnapshot(st, outPath, fmt.Sprintf("final_round_%d", st.ReviewRound))
			saveCheckpointWithEvent(st, ckptPath, "review_passed_final_saved", "done", "", "")
			WriteRuntimeStatus("done", "workflow 已完成", map[string]any{"interaction_mode": mode})
			AppendEvent("key", "workflow 审稿通过并完成", map[string]any{"interaction_mode": mode})
			return nil
		}
		if len(st.ReviewedSections) == 0 {
			_, _ = state.SaveVersionedSnapshot(st, outPath, fmt.Sprintf("review_round_%d_no_rewrite", st.ReviewRound))
			saveCheckpointWithEvent(st, ckptPath, "no_rewrite_sections_break", "reviewing", "", "")
			return nil
		}
		for _, subItem := range st.ReviewedSections {
			if err := checkStop(ctx, mode, "node_rewrite", st.WorkflowPhase); err != nil {
				return err
			}
			reconcileMidrunChanges(st, cancelTok, ckptPath)
			sid := strings.TrimSpace(asString(subItem["sub_chapter_id"], ""))
			saveCheckpointWithEvent(st, ckptPath, "before_node_rewrite", "node_rewrite", "", sid)
			enh := attachManualRevisionInstruction(st, subItem)
			if err := timedCall(ctx, "node_rewrite", "node_rewrite", st.WorkflowPhase, mode, func(c context.Context) error {
				return NodeRewrite(c, st, enh)
			}); err != nil {
				return err
			}
			st.RewriteDoneSubIDs = append(st.RewriteDoneSubIDs, sid)
			saveCheckpointWithEvent(st, ckptPath, "node_rewrite_done", "node_rewrite", "", sid)
			AppendEvent("key", "重写完成: "+sid, map[string]any{"node": "node_rewrite"})
		}
		_, _ = state.SaveVersionedSnapshot(st, outPath, fmt.Sprintf("rewrite_round_%d", st.ReviewRound))
		saveCheckpointWithEvent(st, ckptPath, "rewrite_round_snapshot_saved", "reviewing", "", "")
		var nextAct map[string]any
		if err := timedCall(ctx, "wait_confirm_next_review_round", "reviewing", st.WorkflowPhase, mode, func(c context.Context) error {
			var e error
			nextAct, e = waitForAction(c, st, ckptPath, "confirm_next_review_round", fmt.Sprintf("第 %d 轮审稿/重写已完成。请确认是否进入下一轮审稿，或停止并保留当前结果。", st.ReviewRound), "reviewing", mode)
			return e
		}); err != nil {
			return err
		}
		if !coerceBool(nextAct["continue"], true) {
			WriteRuntimeStatus("done", fmt.Sprintf("用户停止审稿，保留第 %d 轮结果", st.ReviewRound), map[string]any{"interaction_mode": mode})
			st.WorkflowPhase = "done"
			saveCheckpointWithEvent(st, ckptPath, "user_stopped_review", "done", "", "")
			return nil
		}
	}
	WriteRuntimeStatus("done", "达到系统审稿安全上限，等待人工复核", map[string]any{"interaction_mode": mode})
	return nil
}

func RunWorkflowSafely(ctx context.Context, mode string) error {
	forceResumeNext := false
	for {
		err := RunWorkflow(ctx, mode, forceResumeNext)
		forceResumeNext = false
		if err == nil {
			return nil
		}
		if errors.Is(err, ErrStopRequested) {
			WriteRuntimeStatus("stopped", "收到停止信号并安全退出", map[string]any{"interaction_mode": mode})
			AppendEvent("key", "workflow 收到停止信号并退出", map[string]any{"interaction_mode": mode})
			return nil
		}
		if errors.Is(err, ErrResumeFromCheckpoint) {
			forceResumeNext = true
			AppendEvent("key", "流程继续：从 checkpoint 重新续跑", map[string]any{"interaction_mode": mode})
			continue
		}
		msg := err.Error()
		if strings.Contains(msg, "LLM_RETRY_EXHAUSTED") {
			WriteRuntimeStatus("paused", "LLM 连续重试失败，流程已暂停并保留断点；可在前端点击继续重试。", map[string]any{"interaction_mode": mode})
			AppendEvent("key", "LLM 连续重试失败，workflow 已暂停并保留断点", map[string]any{"interaction_mode": mode})
			if e2 := waitForRetryAction(ctx, mode); e2 != nil {
				return nil
			}
			forceResumeNext = true
			continue
		}
		if strings.Contains(msg, "SEARCH_QUERY_BUILDER_EMPTY") {
			WriteRuntimeStatus("paused", "检索词生成失败（空结果），流程已暂停并保留断点；请补充 topic/已有材料后重启续跑。", map[string]any{"interaction_mode": mode})
			return nil
		}
		WriteRuntimeStatus("failed", "workflow 异常退出: "+msg, map[string]any{"interaction_mode": mode})
		AppendEvent("key", "workflow 异常退出: "+msg, map[string]any{"interaction_mode": mode})
		return err
	}
}
