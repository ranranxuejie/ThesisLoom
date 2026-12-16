package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"thesisloom/internal/paths"
	"thesisloom/internal/workflow"
)

var allowedWorkflowActions = map[string]bool{
	"confirm_inputs_ready":            true,
	"set_enable_auto_title":           true,
	"set_enable_search":               true,
	"confirm_related_works":           true,
	"enter_reviewing":                 true,
	"set_architecture_force_continue": true,
	"retry_after_llm_failure":         true,
	"confirm_next_review_round":       true,
	"pause_workflow":                  true,
	"resume_workflow":                 true,
}

func collectTargets(kind string, filterFn func(status, pendingAction string) bool) []string {
	seen := map[string]bool{}
	add := func(p string) {
		if abs, err := filepath.Abs(p); err == nil {
			seen[abs] = true
		} else {
			seen[p] = true
		}
	}
	add(paths.ProjectPath("completed_history", kind))
	for _, pname := range paths.ListProjects() {
		root := paths.GetProjectRootByName(pname)
		if root == "" {
			continue
		}
		rtFile := filepath.Join(root, "completed_history", "workflow_runtime.json")
		raw, err := paths.ReadFileText(rtFile)
		if err != nil {
			continue
		}
		var rt map[string]any
		if json.Unmarshal([]byte(raw), &rt) != nil || rt == nil {
			continue
		}
		st := strings.ToLower(strings.TrimSpace(asStr(rt["status"])))
		pa := strings.TrimSpace(asStr(rt["pending_action"]))
		if filterFn(st, pa) {
			add(filepath.Join(root, "completed_history", kind))
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func writeActionPayload(payload map[string]any) error {
	actionName := strings.TrimSpace(asStr(payload["action"]))
	targets := collectTargets("workflow_actions.json", func(st, pa string) bool {
		return st == "waiting_action" && pa == actionName
	})
	b, _ := json.MarshalIndent(payload, "", "  ")
	text := append(b, '\n')
	var lastErr error
	success := 0
	for _, t := range targets {
		_ = os.MkdirAll(filepath.Dir(t), 0o755)
		if err := os.WriteFile(t, text, 0o644); err != nil {
			lastErr = err
		} else {
			success++
		}
	}
	if success == 0 && lastErr != nil {
		return fmt.Errorf("动作写入失败: %w", lastErr)
	}
	return nil
}

func writeControlPayload(payload map[string]any) error {
	actionName := strings.TrimSpace(asStr(payload["action"]))
	targets := collectTargets("workflow_control.json", func(st, _ string) bool {
		if actionName == "pause_workflow" {
			return st == "running"
		}
		if actionName == "resume_workflow" {
			return st == "paused"
		}
		return st == "running" || st == "starting" || st == "paused"
	})
	b, _ := json.MarshalIndent(payload, "", "  ")
	text := append(b, '\n')
	var lastErr error
	success := 0
	for _, t := range targets {
		_ = os.MkdirAll(filepath.Dir(t), 0o755)
		if err := os.WriteFile(t, text, 0o644); err != nil {
			lastErr = err
		} else {
			success++
		}
	}
	if success == 0 && lastErr != nil {
		return fmt.Errorf("控制指令写入失败: %w", lastErr)
	}
	return nil
}

func HandleWorkflowAction(payload map[string]any) (int, map[string]any) {
	action := strings.TrimSpace(asStr(payload["action"]))
	if !allowedWorkflowActions[action] {
		return 400, map[string]any{"ok": false, "message": "不支持的动作: " + action}
	}
	if action == "pause_workflow" || action == "resume_workflow" {
		rt := ReadRuntimeSnapshot()
		rtStatus := strings.ToLower(strings.TrimSpace(asStr(rt["runtime_status"])))
		rtPending := strings.TrimSpace(asStr(rt["runtime_pending_action"]))
		if action == "pause_workflow" && rtStatus != "running" {
			return 400, map[string]any{"ok": false, "message": "当前流程不在运行中，无法暂停。"}
		}
		if action == "pause_workflow" && rtPending != "" {
			return 400, map[string]any{"ok": false, "message": "当前存在待审批动作，请先处理审批后再暂停。"}
		}
		if action == "resume_workflow" && rtStatus != "paused" {
			return 400, map[string]any{"ok": false, "message": "当前流程未处于暂停状态，无需继续。"}
		}
		if err := writeControlPayload(payload); err != nil {
			return 500, map[string]any{"ok": false, "message": err.Error()}
		}
		if action == "pause_workflow" {
			workflow.WriteRuntimeStatus("paused", "已接收暂停指令，流程将于当前节点完成后暂停。", map[string]any{
				"interaction_mode": firstStr(asStr(rt["runtime_interaction_mode"]), "web"),
				"pending_action": "", "pending_action_message": "",
			})
			return 200, map[string]any{"ok": true, "message": "暂停指令已写入"}
		}
		workflow.WriteRuntimeStatus("running", "已接收继续指令，流程将恢复执行。", map[string]any{
			"interaction_mode": firstStr(asStr(rt["runtime_interaction_mode"]), "web"),
		})
		return 200, map[string]any{"ok": true, "message": "继续指令已写入"}
	}
	if action == "enter_reviewing" {
		reqP := firstStr(strings.TrimSpace(asStr(payload["requirements_path"])), "inputs/write_requests.md")
		manP := strings.TrimSpace(asStr(payload["manual_revision_path"]))
		if !paths.IsSafeRelPath(reqP) || (manP != "" && !paths.IsSafeRelPath(manP)) {
			return 400, map[string]any{"ok": false, "message": "路径必须是相对路径且不能包含 .."}
		}
	}
	if err := writeActionPayload(payload); err != nil {
		return 500, map[string]any{"ok": false, "message": err.Error()}
	}
	return 200, map[string]any{"ok": true, "message": "动作已写入"}
}
