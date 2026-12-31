package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"thesisloom/internal/swarm"
)

func handleV45MeetingPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if p != "/api/v4/meeting/run" {
		return false
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	ov := extractRuntimeOverrides(payload)

	raw, _ := json.Marshal(payload)
	var req swarm.MeetingRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "会议参数解析失败: " + err.Error()})
		return true
	}
	req.Topic = strings.TrimSpace(req.Topic)
	if req.Topic == "" {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "请填写会议讨论议题"})
		return true
	}
	valid := make([]swarm.MeetingParticipant, 0, len(req.Participants))
	for _, pt := range req.Participants {
		if strings.TrimSpace(pt.Model) != "" {
			valid = append(valid, pt)
		}
	}
	if len(valid) < 2 {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "多模型会议至少需要选择 2 个可用模型"})
		return true
	}
	req.Participants = valid
	if req.Rounds <= 0 {
		req.Rounds = 2
	}
	if req.Rounds > 2 {
		req.Rounds = 2
	}
	if swarm.DefaultManager.IsRunning(slug) {
		writeJSON(w, 409, map[string]any{"ok": false, "message": "当前项目正在执行任务，请等待完成或先中断后再开会"})
		return true
	}
	swarm.DefaultManager.StartAsyncMeeting(slug, req, ov)
	writeJSON(w, 200, map[string]any{"ok": true, "started": true, "participants": len(valid)})
	return true
}
