package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
)

var (
	ErrStopRequested        = errors.New("workflow stop requested")
	ErrResumeFromCheckpoint = errors.New("workflow resume from checkpoint requested")
)

const (
	ControlActionPause  = "pause_workflow"
	ControlActionResume = "resume_workflow"
)

func ActionFile() string  { return paths.ProjectPath("completed_history", "workflow_actions.json") }
func ControlFile() string { return paths.ProjectPath("completed_history", "workflow_control.json") }
func RuntimeFile() string { return paths.ProjectPath("completed_history", "workflow_runtime.json") }
func EventsFile() string  { return paths.ProjectPath("completed_history", "workflow_events.jsonl") }
func MetricsFile() string { return paths.ProjectPath("completed_history", "workflow_metrics.json") }

func WriteRuntimeStatus(status, message string, extra map[string]any) {
	payload := map[string]any{
		"status":  status,
		"message": message,
		"time":    time.Now().Format("2006-01-02 15:04:05"),
	}
	for k, v := range extra {
		payload[k] = v
	}
	rf := RuntimeFile()
	_ = os.MkdirAll(filepath.Dir(rf), 0o755)
	if b, err := json.MarshalIndent(payload, "", "  "); err == nil {
		_ = os.WriteFile(rf, b, 0o644)
	}
}

func ReadRuntimePayload() map[string]any {
	raw, err := paths.ReadFileText(RuntimeFile())
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func AppendEvent(level, message string, extra map[string]any) {
	payload := map[string]any{
		"time":    time.Now().Format("2006-01-02 15:04:05"),
		"level":   level,
		"message": message,
	}
	for k, v := range extra {
		payload[k] = v
	}
	rt := ReadRuntimePayload()
	for _, pair := range [][2]string{
		{"status", "runtime_status"},
		{"phase", "phase"},
		{"node", "node"},
		{"interaction_mode", "interaction_mode"},
		{"pending_action", "pending_action"},
	} {
		if rv, _ := rt[pair[0]].(string); strings.TrimSpace(rv) != "" {
			if pv, _ := payload[pair[1]].(string); strings.TrimSpace(pv) == "" {
				payload[pair[1]] = rv
			}
		}
	}
	ef := EventsFile()
	_ = os.MkdirAll(filepath.Dir(ef), 0o755)
	if b, err := json.Marshal(payload); err == nil {
		if f, err2 := os.OpenFile(ef, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err2 == nil {
			_, _ = f.Write(append(b, '\n'))
			_ = f.Close()
		}
	}
}

func readMetrics() map[string]any {
	def := func() map[string]any {
		return map[string]any{
			"updated_at":          "",
			"workflow_started_at": time.Now().Format("2006-01-02 15:04:05"),
			"totals":              map[string]any{"step_calls": 0, "total_step_seconds": 0.0},
			"steps":               map[string]any{},
		}
	}
	raw, err := paths.ReadFileText(MetricsFile())
	if err != nil {
		return def()
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil || data == nil {
		return def()
	}
	if _, ok := data["steps"].(map[string]any); !ok {
		data["steps"] = map[string]any{}
	}
	if _, ok := data["totals"].(map[string]any); !ok {
		data["totals"] = map[string]any{"step_calls": 0, "total_step_seconds": 0.0}
	}
	return data
}

func recordStepMetric(step, node string, durSec float64, status, phase string) {
	data := readMetrics()
	steps, _ := data["steps"].(map[string]any)
	item, _ := steps[step].(map[string]any)
	if item == nil {
		item = map[string]any{
			"step": step, "node": node, "count": 0, "success": 0, "failed": 0,
			"total_seconds": 0.0, "avg_seconds": 0.0, "last_seconds": 0.0,
		}
		steps[step] = item
	}
	item["node"] = node
	cnt := asInt(item["count"]) + 1
	item["count"] = cnt
	if status == "ok" {
		item["success"] = asInt(item["success"]) + 1
	} else {
		item["failed"] = asInt(item["failed"]) + 1
	}
	totSec := round4(asFloat(item["total_seconds"]) + durSec)
	item["total_seconds"] = totSec
	item["last_seconds"] = round4(durSec)
	item["avg_seconds"] = round4(totSec / float64(maxInt(1, cnt)))
	item["last_status"] = status
	item["last_phase"] = phase
	item["last_time"] = time.Now().Format("2006-01-02 15:04:05")

	totals, _ := data["totals"].(map[string]any)
	totals["step_calls"] = asInt(totals["step_calls"]) + 1
	totals["total_step_seconds"] = round4(asFloat(totals["total_step_seconds"]) + durSec)
	data["updated_at"] = time.Now().Format("2006-01-02 15:04:05")

	mf := MetricsFile()
	_ = os.MkdirAll(filepath.Dir(mf), 0o755)
	if b, err := json.MarshalIndent(data, "", "  "); err == nil {
		_ = os.WriteFile(mf, b, 0o644)
	}
}

func timedCall(ctx context.Context, step, metricNode, phase, mode string, fn func(context.Context) error) error {
	if err := checkStop(ctx, mode, metricNode, phase); err != nil {
		return err
	}
	t0 := time.Now()
	status := "ok"
	spanCtx, sp, endSpan := observability.StartSpan(ctx, step, "node", map[string]any{
		"node": metricNode, "phase": phase,
	})
	err := fn(spanCtx)
	if err != nil {
		status = "failed"
	}
	elapsed := time.Since(t0).Seconds()
	sp.Attributes["status"] = status
	endSpan(err)
	recordStepMetric(step, metricNode, elapsed, status, phase)
	AppendEvent("detail", fmt.Sprintf("metric: %s %.3fs", step, elapsed), map[string]any{
		"node": metricNode, "phase": phase, "status": status,
	})
	if err != nil {
		return err
	}
	return checkStop(ctx, mode, metricNode, phase)
}

func consumeControlAction() map[string]any {
	cf := ControlFile()
	raw, err := paths.ReadFileText(cf)
	if err != nil {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil || payload == nil {
		return nil
	}
	if strings.TrimSpace(asString(payload["action"], "")) == "" {
		_ = os.Remove(cf)
		return nil
	}
	_ = os.Remove(cf)
	return payload
}

func consumeAction(expectedAction string) map[string]any {
	af := ActionFile()
	raw, err := paths.ReadFileText(af)
	if err != nil {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil || payload == nil {
		return nil
	}
	if strings.TrimSpace(asString(payload["action"], "")) != expectedAction {
		return nil
	}
	_ = os.Remove(af)
	return payload
}

func checkStop(ctx context.Context, mode, node, phase string) error {
	if ctx != nil && ctx.Err() != nil {
		return ErrStopRequested
	}
	cmd := consumeControlAction()
	if cmd == nil {
		return nil
	}
	cmdAction := strings.TrimSpace(asString(cmd["action"], ""))
	if cmdAction != ControlActionPause {
		AppendEvent("detail", "忽略控制指令: "+cmdAction, map[string]any{
			"interaction_mode": mode, "node": node, "phase": phase,
		})
		return nil
	}
	rtStatus := strings.ToLower(strings.TrimSpace(asString(ReadRuntimePayload()["status"], "")))
	if rtStatus == "waiting_action" || rtStatus == "done" || rtStatus == "stopped" || rtStatus == "failed" {
		return nil
	}
	WriteRuntimeStatus("paused", "流程已暂停，等待继续执行。", map[string]any{
		"interaction_mode": mode, "node": node, "phase": phase,
		"pending_action": "", "pending_action_message": "",
	})
	AppendEvent("key", "收到暂停指令，流程已暂停", map[string]any{
		"interaction_mode": mode, "node": node, "phase": phase,
	})
	for {
		if ctx != nil && ctx.Err() != nil {
			return ErrStopRequested
		}
		if nextCmd := consumeControlAction(); nextCmd != nil {
			na := strings.TrimSpace(asString(nextCmd["action"], ""))
			if na == ControlActionResume {
				WriteRuntimeStatus("running", "收到继续指令，将从 checkpoint 续跑。", map[string]any{
					"interaction_mode": mode, "node": node, "phase": phase,
				})
				AppendEvent("key", "收到继续指令，将从 checkpoint 续跑", map[string]any{
					"interaction_mode": mode, "node": node, "phase": phase,
				})
				return ErrResumeFromCheckpoint
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
}

func waitForManualResumeOnStart(ctx context.Context, mode string, forceResume bool) error {
	if forceResume {
		return nil
	}
	for _, stale := range []string{ActionFile(), ControlFile()} {
		_ = os.Remove(stale)
	}
	WriteRuntimeStatus("paused", "默认暂停启动，请点击“继续流程”后再执行。", map[string]any{
		"interaction_mode": mode, "node": "bootstrap", "phase": "startup",
		"pending_action": "", "pending_action_message": "",
	})
	AppendEvent("key", "workflow 默认暂停，等待继续指令", map[string]any{
		"interaction_mode": mode, "node": "bootstrap", "phase": "startup",
	})
	for {
		if ctx != nil && ctx.Err() != nil {
			return ErrStopRequested
		}
		if cmd := consumeControlAction(); cmd != nil {
			if strings.TrimSpace(asString(cmd["action"], "")) == ControlActionResume {
				WriteRuntimeStatus("starting", "收到继续指令，workflow 即将启动。", map[string]any{
					"interaction_mode": mode, "node": "bootstrap", "phase": "startup",
				})
				AppendEvent("key", "收到继续指令，开始执行 workflow", map[string]any{
					"interaction_mode": mode, "node": "bootstrap", "phase": "startup",
				})
				return nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
}
