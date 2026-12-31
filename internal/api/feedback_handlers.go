package api

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"thesisloom/internal/auth"
	"thesisloom/internal/feedback"
)

// handleFeedbackPOST accepts feedback from any signed-in user (or the local
// single-user workspace), and lets administrators update feedback status.
func handleFeedbackPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if p == "/api/admin/feedback/status" {
		if !feedbackAdminGuard(w, r) {
			return true
		}
		entry, err := feedback.UpdateStatus(
			asStr(payload["id"]),
			asStr(payload["status"]),
			asStr(payload["admin_note"]),
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": entry})
		return true
	}
	if p != "/api/feedback" {
		return false
	}

	images := make([]feedback.ImageInput, 0, feedback.MaxImages)
	for _, rawItem := range toSlice(payload["images"]) {
		item, ok := rawItem.(map[string]any)
		if !ok || item == nil {
			continue
		}
		raw := strings.TrimSpace(asStr(item["data_base64"]))
		if i := strings.Index(raw, ","); i >= 0 && strings.HasPrefix(raw, "data:") {
			raw = raw[i+1:]
		}
		if raw == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "图片内容不是合法 base64"})
			return true
		}
		images = append(images, feedback.ImageInput{Name: asStr(item["name"]), Data: data})
	}

	user := auth.UsernameFromRequest(r)
	entry, err := feedback.Submit(feedback.Input{
		Text:    asStr(payload["text"]),
		Project: asStr(payload["project"]),
		Page:    asStr(payload["page"]),
		Images:  images,
	}, user, user != "" && auth.IsAdminUsername(user))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": err.Error()})
		return true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"id":         entry.ID,
		"created_at": entry.CreatedAt,
	})
	return true
}

func feedbackAdminGuard(w http.ResponseWriter, r *http.Request) bool {
	if !auth.IsPublicMode() {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "code": "ADMIN_PUBLIC_MODE_ONLY",
			"message": "管理后台仅在公网多用户模式可用。",
		})
		return false
	}
	user := auth.UsernameFromRequest(r)
	if user == "" || !auth.IsAdminUsername(user) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "code": "ADMIN_REQUIRED",
			"message": "需要管理员账号才能查看此页面。",
		})
		return false
	}
	return true
}

// handleFeedbackAdminGET exposes submissions to the read-only admin console.
func handleFeedbackAdminGET(w http.ResponseWriter, r *http.Request, p string) bool {
	if p != "/api/admin/feedback" && p != "/api/admin/feedback/image" {
		return false
	}
	if !feedbackAdminGuard(w, r) {
		return true
	}

	if p == "/api/admin/feedback/image" {
		file, err := feedback.ImagePath(r.URL.Query().Get("name"))
		if err != nil {
			http.NotFound(w, r)
			return true
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Type", http.DetectContentType(raw))
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return true
	}

	items, err := feedback.List(300)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": err.Error()})
		return true
	}
	for i := range items {
		for j := range items[i].Images {
			items[i].Images[j].URL = "/api/admin/feedback/image?name=" + url.QueryEscape(items[i].Images[j].File)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
	return true
}
