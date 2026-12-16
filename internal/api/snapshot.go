package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/state"
	"thesisloom/internal/workflow"
)

var editableInputRelFiles = []string{
	"inputs/existing_material.md",
	"inputs/existing_sections.md",
	"inputs/related_works.md",
	"inputs/write_requests.md",
	"inputs/revision_requests.md",
}

var editableTemplateRelDirs = []string{
	"inputs/guidance",
	"inputs/review",
}

var editableTemplateDefaults = map[string]string{
	"inputs/guidance/overall_guidance.md": "# Overall Guidance\n\nProvide overall writing guidance for all sections.\n",
	"inputs/review/overall_review.md":     "# Overall Review Rules\n\nProvide global review criteria and quality checks.\n",
}

func ensureEditableTemplateDefaults() {
	for rel, content := range editableTemplateDefaults {
		abs := paths.AbsolutePathInProject(rel)
		if _, err := os.Stat(abs); err == nil {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		_ = os.WriteFile(abs, []byte(content), 0o644)
	}
}

func GetEditableInputDisplayFiles() []string {
	ensureEditableTemplateDefaults()
	files := append([]string(nil), editableInputRelFiles...)
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f] = true
	}
	for _, relDir := range editableTemplateRelDirs {
		absDir := paths.AbsolutePathInProject(relDir)
		entries, err := os.ReadDir(absDir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, nm := range names {
			rel := relDir + "/" + nm
			if !seen[rel] {
				seen[rel] = true
				files = append(files, rel)
			}
		}
	}
	return files
}

func IsAllowedEditableInputFile(absTarget string) bool {
	cleanTarget := strings.ToLower(filepath.Clean(absTarget))
	for _, rel := range GetEditableInputDisplayFiles() {
		cand := strings.ToLower(filepath.Clean(paths.AbsolutePathInProject(rel)))
		if cleanTarget == cand {
			return true
		}
	}
	return false
}

func ReadInputsPayload() map[string]any {
	p := state.ResolveInputsPath()
	raw, err := paths.ReadFileText(p)
	if err != nil {
		return map[string]any{"ok": false, "path": p, "raw": "", "data": map[string]any{}, "message": err.Error()}
	}
	data := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return map[string]any{"ok": false, "path": p, "raw": raw, "data": map[string]any{}, "message": err.Error()}
		}
	}
	return map[string]any{"ok": true, "path": p, "raw": raw, "data": data}
}

func WriteInputsPayload(text string) map[string]any {
	p := state.ResolveInputsPath()
	var data map[string]any
	if err := json.Unmarshal([]byte(text), &data); err != nil || data == nil {
		return map[string]any{"ok": false, "message": fmt.Sprintf("JSON 解析失败: %v", err)}
	}
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return map[string]any{"ok": false, "message": err.Error()}
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
		return map[string]any{"ok": false, "message": fmt.Sprintf("写入失败: %v", err)}
	}
	return map[string]any{"ok": true, "path": p, "data": data}
}

var detailLogContextKeys = []string{
	"phase", "node", "major_id", "sub_id", "status", "runtime_status",
	"pending_action", "llm_attempt", "llm_max_retries", "model", "interaction_mode",
}

func compactLogText(v any, maxLen int) string {
	var text string
	switch x := v.(type) {
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		text = string(b)
	default:
		text = fmt.Sprintf("%v", v)
	}
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > maxLen {
		return string(runes[:maxLen-1]) + "..."
	}
	return text
}

func buildLogDetailLine(item map[string]any) string {
	msg := strings.TrimSpace(asStr(item["message"]))
	var parts []string
	used := map[string]bool{}
	for _, k := range detailLogContextKeys {
		v, exists := item[k]
		if !exists || v == nil {
			continue
		}
		if t := compactLogText(v, 140); t != "" {
			parts = append(parts, k+"="+t)
			used[k] = true
		}
	}
	var extraKeys []string
	for k := range item {
		if k != "time" && k != "level" && k != "message" && k != "detail_line" && !used[k] {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		v := item[k]
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		if t := compactLogText(v, 140); t != "" {
			parts = append(parts, k+"="+t)
		}
	}
	if len(parts) > 0 {
		if msg != "" {
			return msg + " | " + strings.Join(parts, " | ")
		}
		return strings.Join(parts, " | ")
	}
	return msg
}

func ReadWorkflowLogs(mode string, limit int) []map[string]any {
	raw, err := paths.ReadFileText(workflow.EventsFile())
	if err != nil {
		return []map[string]any{}
	}
	if limit < 1 {
		limit = 80
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) > limit*2 {
		lines = lines[len(lines)-limit*2:]
	}
	rows := []map[string]any{}
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var item map[string]any
		if json.Unmarshal([]byte(ln), &item) != nil || item == nil {
			continue
		}
		lvl := firstStr(asStr(item["level"]), "detail")
		if mode == "key" && lvl != "key" {
			continue
		}
		item["time"] = asStr(item["time"])
		item["level"] = lvl
		item["message"] = asStr(item["message"])
		if mode == "detail" {
			item["detail_line"] = buildLogDetailLine(item)
		}
		rows = append(rows, item)
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return rows
}

func ReadRuntimeSnapshot() map[string]any {
	out := map[string]any{
		"runtime_status":                 "unknown",
		"runtime_message":                "未检测到 workflow 运行态文件",
		"runtime_time":                   "-",
		"runtime_interaction_mode":       "-",
		"runtime_pending_action":         "",
		"runtime_pending_action_message": "",
	}
	raw, err := paths.ReadFileText(workflow.RuntimeFile())
	if err != nil {
		return out
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		out["runtime_message"] = fmt.Sprintf("读取 runtime 失败: %v", err)
		return out
	}
	out["runtime_status"] = firstStr(asStr(obj["status"]), "unknown")
	out["runtime_message"] = asStr(obj["message"])
	out["runtime_time"] = firstStr(asStr(obj["time"]), "-")
	out["runtime_interaction_mode"] = firstStr(asStr(obj["interaction_mode"]), "-")
	out["runtime_pending_action"] = asStr(obj["pending_action"])
	out["runtime_pending_action_message"] = asStr(obj["pending_action_message"])
	return out
}

func readMetricsSnapshot() map[string]any {
	def := map[string]any{
		"steps":     map[string]any{},
		"totals":    map[string]any{"step_calls": 0, "total_step_seconds": 0.0},
		"top_steps": []any{},
	}
	raw, err := paths.ReadFileText(workflow.MetricsFile())
	if err != nil {
		return def
	}
	var data map[string]any
	if json.Unmarshal([]byte(raw), &data) != nil || data == nil {
		return def
	}
	steps, _ := data["steps"].(map[string]any)
	totals, _ := data["totals"].(map[string]any)
	if steps == nil {
		steps = map[string]any{}
	}
	var items []map[string]any
	for name, rv := range steps {
		if m, ok := rv.(map[string]any); ok {
			items = append(items, map[string]any{
				"step":         firstStr(asStr(m["step"]), name),
				"count":        toInt(m["count"]),
				"avg_seconds":  asFloat(m["avg_seconds"], 0),
				"last_seconds": asFloat(m["last_seconds"], 0),
				"failed":       toInt(m["failed"]),
			})
		}
	}
	sort.Slice(items, func(i, j int) bool { return asFloat(items[i]["avg_seconds"], 0) > asFloat(items[j]["avg_seconds"], 0) })
	if len(items) > 8 {
		items = items[:8]
	}
	return map[string]any{
		"steps": steps,
		"totals": map[string]any{
			"step_calls":         toInt(totals["step_calls"]),
			"total_step_seconds": asFloat(totals["total_step_seconds"], 0),
		},
		"top_steps": items,
	}
}

func readTokenUsageSnapshot() map[string]any {
	data := llm.ReadTokenUsage()
	return map[string]any{
		"total_input_tokens":    toInt(data["total_input_tokens"]),
		"total_output_tokens":   toInt(data["total_output_tokens"]),
		"total_input_cost_usd":  asFloat(data["total_input_cost_usd"], 0),
		"total_output_cost_usd": asFloat(data["total_output_cost_usd"], 0),
		"total_cost_usd":        asFloat(data["total_cost_usd"], 0),
		"call_count":            toInt(data["call_count"]),
		"updated_at":            asStr(data["updated_at"]),
		"pricing_source":        asStr(data["pricing_source"]),
		"pricing_currency":      firstStr(asStr(data["pricing_currency"]), "USD"),
	}
}

var (
	snapRewriteRe   = regexp.MustCompile(`^rewrite_round_(\d+)$`)
	snapFinalRe     = regexp.MustCompile(`^final_round_(\d+)$`)
	snapNoRewriteRe = regexp.MustCompile(`^review_round_(\d+)_no_rewrite$`)
)

func snapshotKeyLabel(tag string) string {
	low := strings.ToLower(strings.TrimSpace(tag))
	if low == "draft_initial" {
		return "初稿完成"
	}
	if m := snapRewriteRe.FindStringSubmatch(low); m != nil {
		return fmt.Sprintf("第 %s 轮审稿重写完成", m[1])
	}
	if m := snapFinalRe.FindStringSubmatch(low); m != nil {
		return fmt.Sprintf("第 %s 轮审稿通过（终稿）", m[1])
	}
	if m := snapNoRewriteRe.FindStringSubmatch(low); m != nil {
		return fmt.Sprintf("第 %s 轮审稿结束（无重写）", m[1])
	}
	return ""
}

func listVersionSnapshots(outputPath string) ([]map[string]any, []map[string]any) {
	snapsDir := paths.ProjectPath("completed_history", "snapshots")
	if outputPath == "" {
		return []map[string]any{}, []map[string]any{}
	}
	base := filepath.Base(outputPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return []map[string]any{}, []map[string]any{}
	}
	matches, _ := filepath.Glob(filepath.Join(snapsDir, stem+"__*.md"))
	type row struct {
		tag, mdPath, statePath, savedAt, keyLabel string
		ts                                        time.Time
	}
	var rows []row
	for _, mdP := range matches {
		fn := filepath.Base(mdP)
		prefix := stem + "__"
		if !strings.HasPrefix(fn, prefix) || !strings.HasSuffix(fn, ".md") {
			continue
		}
		tag := fn[len(prefix) : len(fn)-3]
		if tag == "" {
			continue
		}
		stPath := filepath.Join(snapsDir, stem+"__"+tag+"__state.json")
		var ts time.Time
		if info, err := os.Stat(mdP); err == nil {
			ts = info.ModTime()
		}
		if info2, err := os.Stat(stPath); err == nil {
			if info2.ModTime().After(ts) {
				ts = info2.ModTime()
			}
		} else {
			stPath = ""
		}
		rows = append(rows, row{
			tag: tag, mdPath: mdP, statePath: stPath, ts: ts,
			savedAt: ts.Format("2006-01-02 15:04:05"), keyLabel: snapshotKeyLabel(tag),
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ts.After(rows[j].ts) })
	snaps := []map[string]any{}
	var milestones []map[string]any
	for _, r := range rows {
		stRel := ""
		if r.statePath != "" {
			stRel = paths.RelativeToProject(r.statePath)
		}
		snaps = append(snaps, map[string]any{
			"tag": r.tag, "label": firstStr(r.keyLabel, strings.ReplaceAll(r.tag, "_", " ")),
			"saved_at": r.savedAt, "markdown_path": paths.RelativeToProject(r.mdPath),
			"state_path": stRel, "is_key_node": r.keyLabel != "", "key_label": r.keyLabel,
		})
		if r.keyLabel != "" {
			milestones = append(milestones, map[string]any{
				"tag": r.tag, "label": r.keyLabel, "time": r.savedAt, "state_path": stRel,
			})
		}
	}
	for i, j := 0, len(milestones)-1; i < j; i, j = i+1, j-1 {
		milestones[i], milestones[j] = milestones[j], milestones[i]
	}
	if milestones == nil {
		milestones = []map[string]any{}
	}
	return snaps, milestones
}

func latestCheckpointPath() string {
	files, _ := filepath.Glob(paths.ProjectPath("completed_history", "*_checkpoint.json"))
	if len(files) == 0 {
		return ""
	}
	sort.Slice(files, func(i, j int) bool {
		si, _ := os.Stat(files[i])
		sj, _ := os.Stat(files[j])
		if si == nil || sj == nil {
			return files[i] > files[j]
		}
		return si.ModTime().After(sj.ModTime())
	})
	return files[0]
}

func RollbackToSnapshotState(statePath string) map[string]any {
	rtStatus := strings.ToLower(strings.TrimSpace(asStr(ReadRuntimeSnapshot()["runtime_status"])))
	if rtStatus == "running" || rtStatus == "starting" {
		return map[string]any{"ok": false, "message": "workflow 正在运行，请先暂停或等待当前节点结束后再回退。"}
	}
	rel := strings.TrimSpace(statePath)
	if !paths.IsSafeRelPath(rel) {
		return map[string]any{"ok": false, "message": "state_path 非法，必须是项目内相对路径。"}
	}
	absState := paths.AbsolutePathInProject(rel)
	snapsRoot := paths.ProjectPath("completed_history", "snapshots")
	if !paths.IsSubpath(absState, snapsRoot) || !strings.HasSuffix(absState, "__state.json") {
		return map[string]any{"ok": false, "message": "仅允许回退到 completed_history/snapshots 下的状态快照。"}
	}
	raw, err := paths.ReadFileText(absState)
	if err != nil {
		return map[string]any{"ok": false, "message": "指定的状态快照不存在。"}
	}
	var snapData map[string]any
	if err := json.Unmarshal([]byte(raw), &snapData); err != nil || snapData == nil {
		return map[string]any{"ok": false, "message": fmt.Sprintf("状态快照解析失败: %v", err)}
	}
	ckptPath := strings.TrimSpace(asStr(snapData["runtime_checkpoint_path"]))
	if ckptPath != "" && paths.IsSafeRelPath(ckptPath) {
		ckptPath = paths.AbsolutePathInProject(ckptPath)
	} else if ckptPath != "" && filepath.IsAbs(ckptPath) {
		if !paths.IsSubpath(ckptPath, paths.GetActiveProjectRoot()) {
			return map[string]any{"ok": false, "message": "快照中的 checkpoint 路径不在当前项目内。"}
		}
	} else {
		ckptPath = ""
	}
	if ckptPath == "" {
		ckptPath = latestCheckpointPath()
	}
	if ckptPath == "" {
		inMeta := ReadInputsPayload()
		inData, _ := inMeta["data"].(map[string]any)
		_, ckptPath = state.BuildOutputPaths(asStr(inData["model"]), asStr(inData["topic"]), "en")
	}
	_ = os.MkdirAll(filepath.Dir(ckptPath), 0o755)
	if b, err := json.MarshalIndent(snapData, "", "  "); err == nil {
		if err2 := os.WriteFile(ckptPath, b, 0o644); err2 != nil {
			return map[string]any{"ok": false, "message": fmt.Sprintf("写入 checkpoint 失败: %v", err2)}
		}
	}
	mdSnap := absState[:len(absState)-len("__state.json")] + ".md"
	outPath := state.OutputPathFromCheckpoint(ckptPath)
	mdRestored := false
	if outPath != "" {
		if mdB, err := os.ReadFile(mdSnap); err == nil {
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			if os.WriteFile(outPath, mdB, 0o644) == nil {
				mdRestored = true
			}
		}
	}
	_ = os.Remove(workflow.ActionFile())
	snapName := filepath.Base(mdSnap)
	workflow.WriteRuntimeStatus("paused", "已回退到快照: "+snapName, map[string]any{
		"pending_action": "", "pending_action_message": "", "interaction_mode": "web",
	})
	return map[string]any{
		"ok": true, "message": "已回退到快照: " + snapName,
		"checkpoint_path": ckptPath, "output_path": outPath, "markdown_restored": mdRestored,
	}
}

func ReadStateSnapshot() map[string]any {
	rt := ReadRuntimeSnapshot()
	rtStatus := strings.ToLower(strings.TrimSpace(asStr(rt["runtime_status"])))
	rtPendingAct := strings.TrimSpace(asStr(rt["runtime_pending_action"]))
	rtPendingMsg := strings.TrimSpace(asStr(rt["runtime_pending_action_message"]))
	metrics := readMetricsSnapshot()
	tokUsage := readTokenUsageSnapshot()
	projName := paths.GetActiveProjectName()
	projRoot := paths.GetActiveProjectRoot()
	inMeta := ReadInputsPayload()
	inPath := firstStr(asStr(inMeta["path"]), state.ResolveInputsPath())
	inData, _ := inMeta["data"].(map[string]any)
	fbTopic := strings.TrimSpace(asStr(inData["topic"]))
	fbModel := strings.TrimSpace(asStr(inData["model"]))
	fbLang := firstStr(strings.TrimSpace(asStr(inData["language"])), "English")

	ckpt := latestCheckpointPath()
	if ckpt == "" {
		fbOut, _ := state.BuildOutputPaths(fbModel, fbTopic, "en")
		res := map[string]any{
			"ok": true, "has_checkpoint": false, "message": "尚未检测到 checkpoint 文件。",
			"server_time": time.Now().Format("2006-01-02 15:04:05"),
			"topic": fbTopic, "model": fbModel, "language": fbLang,
			"inputs_path": inPath, "inputs_topic": fbTopic, "inputs_model": fbModel, "inputs_language": fbLang,
			"workflow_phase": "idle", "pending_action": rtPendingAct, "pending_action_message": rtPendingMsg,
			"output_path": fbOut, "version_snapshots": []any{}, "key_milestones": []any{},
			"next_steps_plan": []any{}, "next_steps_updated_at": "", "paper_outputs": []any{},
			"user_image_descriptions": []any{}, "planned_image_descriptions": []any{},
			"image_planning_done": false, "image_planning_summary": "",
			"workflow_metrics": metrics, "token_usage": tokUsage,
			"project_name": projName, "project_root": projRoot,
		}
		for k, v := range rt {
			res[k] = v
		}
		return res
	}
	raw, err := paths.ReadFileText(ckpt)
	if err != nil {
		res := map[string]any{
			"ok": false, "has_checkpoint": true, "checkpoint_path": ckpt,
			"message": fmt.Sprintf("读取 checkpoint 失败: %v", err),
			"server_time": time.Now().Format("2006-01-02 15:04:05"),
			"version_snapshots": []any{}, "key_milestones": []any{},
			"project_name": projName, "project_root": projRoot,
		}
		for k, v := range rt {
			res[k] = v
		}
		return res
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return map[string]any{"ok": false, "has_checkpoint": true, "checkpoint_path": ckpt, "message": err.Error()}
	}
	return assembleCheckpointSnapshot(ckpt, data, rt, rtStatus, rtPendingAct, rtPendingMsg, metrics, tokUsage, projName, projRoot, inPath, fbTopic, fbModel, fbLang)
}

func assembleCheckpointSnapshot(
	ckpt string,
	data, rt map[string]any,
	rtStatus, rtPendingAct, rtPendingMsg string,
	metrics, tokUsage map[string]any,
	projName, projRoot, inPath, fbTopic, fbModel, fbLang string,
) map[string]any {
	outPath := state.OutputPathFromCheckpoint(ckpt)
	if outPath == "" {
		outPath, _ = state.BuildOutputPaths(firstStr(asStr(data["model"]), fbModel), firstStr(asStr(data["topic"]), fbTopic), "en")
	}
	snaps, milestones := listVersionSnapshots(outPath)
	compSecs := toMapList(data["completed_sections"])
	revSecs := toMapList(data["reviewed_sections"])
	rwDone := toStrList(data["rewrite_done_sub_ids"])
	rwSet := make(map[string]bool, len(rwDone))
	for _, s := range rwDone {
		rwSet[s] = true
	}
	pendingRW := 0
	for _, it := range revSecs {
		if !rwSet[strings.TrimSpace(asStr(it["sub_chapter_id"]))] {
			pendingRW++
		}
	}
	outline := state.CoerceOutlineList(data["outline"])
	queries := toStrList(data["search_queries"])
	totalChars, totalWords := 0, 0
	paperOutputs := make([]map[string]any, 0, len(compSecs))
	for _, sec := range compSecs {
		c := asStr(sec["content"])
		totalChars += len([]rune(c))
		totalWords += countMixedWords(c)
		paperOutputs = append(paperOutputs, map[string]any{
			"sub_chapter_id":     asStr(sec["sub_chapter_id"]),
			"title":              asStr(sec["title"]),
			"major_title":        asStr(sec["major_title"]),
			"actual_order_index": toInt(sec["actual_order_index"]),
			"content":            c,
		})
	}
	sort.SliceStable(paperOutputs, func(i, j int) bool {
		return compareSubIDs(asStr(paperOutputs[i]["sub_chapter_id"]), asStr(paperOutputs[j]["sub_chapter_id"])) < 0
	})
	pendingAction := asStr(data["pending_action"])
	pendingMsg := asStr(data["pending_action_message"])
	if rtStatus == "waiting_action" {
		if rtPendingAct != "" {
			pendingAction = rtPendingAct
			if rtPendingMsg != "" {
				pendingMsg = rtPendingMsg
			}
		}
	} else {
		pendingAction = ""
		pendingMsg = ""
	}
	plannerOuts := buildPlannerOutputs(outline)
	ckptMtime := ""
	if info, err := os.Stat(ckpt); err == nil {
		ckptMtime = info.ModTime().Format("2006-01-02 15:04:05")
	}
	userImgs := toSlice(data["user_image_descriptions"])
	plannedImgs := toSlice(data["planned_image_descriptions"])
	if len(plannedImgs) == 0 {
		plannedImgs = toSlice(data["image_descriptions"])
	}
	actionHist := toSlice(data["action_history"])
	if len(actionHist) > 40 {
		actionHist = actionHist[len(actionHist)-40:]
	}
	res := map[string]any{
		"ok": true, "has_checkpoint": true, "server_time": time.Now().Format("2006-01-02 15:04:05"),
		"checkpoint_path": ckpt, "checkpoint_mtime": ckptMtime, "output_path": outPath,
		"topic": asStr(data["topic"]), "model": asStr(data["model"]), "language": asStr(data["language"]),
		"inputs_path": inPath, "inputs_topic": fbTopic, "inputs_model": fbModel, "inputs_language": fbLang,
		"workflow_phase": firstStr(asStr(data["workflow_phase"]), "unknown"),
		"review_round": toInt(data["review_round"]), "max_review_rounds": toInt(data["max_review_rounds"]),
		"passed": asBool(data["passed"]), "architecture_passed": asBool(data["architecture_passed"]),
		"architecture_force_continue": asBool(data["architecture_force_continue"]),
		"architecture_review_round": toInt(data["architecture_review_round"]),
		"completed_section_count": len(compSecs), "pending_rewrite_count": pendingRW,
		"paper_search_limit": toInt(data["paper_search_limit"]),
		"search_query_count": len(queries), "search_queries": queries,
		"current_node": asStr(data["current_node"]), "current_major_chapter_id": asStr(data["current_major_chapter_id"]),
		"current_sub_chapter_id": asStr(data["current_sub_chapter_id"]),
		"last_checkpoint_reason": asStr(data["last_checkpoint_reason"]), "last_checkpoint_time": asStr(data["last_checkpoint_time"]),
		"manual_revision_path": firstStr(asStr(data["manual_revision_path"]), "inputs/revision_requests.md"),
		"pending_action": pendingAction, "pending_action_message": pendingMsg,
		"version_snapshots": snaps, "key_milestones": milestones,
		"next_steps_plan": toSlice(data["next_steps_plan"]), "next_steps_updated_at": asStr(data["next_steps_updated_at"]),
		"action_preferences": data["action_preferences"], "action_history": actionHist,
		"total_chars": totalChars, "total_words": totalWords, "paper_outputs": paperOutputs,
		"architect_outline": outline, "planner_outputs": plannerOuts,
		"user_image_descriptions": userImgs, "planned_image_descriptions": plannedImgs,
		"image_planning_done": asBool(data["image_planning_done"]) || len(plannedImgs) > 0,
		"image_planning_summary": strings.TrimSpace(asStr(data["image_planning_summary"])),
		"overall_review_summary": asStr(data["review_summary"]), "overall_review_plans": toSlice(data["major_review_plans"]),
		"major_review_items": revSecs, "rewrite_done_sub_ids": rwDone,
		"related_works_path": firstStr(asStr(data["related_works_path"]), "inputs/related_works.md"),
		"research_gap_output_path": firstStr(asStr(data["research_gap_output_path"]), "inputs/research_gaps.md"),
		"workflow_metrics": metrics, "token_usage": tokUsage,
		"trace_id": asStr(data["trace_id"]), "rag_doc_count": toInt(data["rag_doc_count"]),
		"stale_sub_ids": toStrList(data["stale_sub_ids"]), "citation_summary": BuildCitationsPayload(data),
		"agent_run_reports": toSlice(data["agent_run_reports"]),
		"project_name": projName, "project_root": projRoot,
	}
	for k, v := range rt {
		res[k] = v
	}
	return res
}
