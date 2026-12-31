package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
)

const projectMetaFileName = ".thesisloom-project.json"

type projectMeta struct {
	Origin string `json:"origin,omitempty"`
}

func isDemoProjectSlug(slug string) bool {
	s := strings.ToLower(strings.TrimSpace(slug))
	candidates := append([]string{demoProjectBaseSlug}, legacyDemoProjectBaseSlugs...)
	for _, base := range candidates {
		b := strings.ToLower(base)
		if s == b || strings.HasSuffix(s, "__"+b) {
			return true
		}
	}
	return false
}

func projectOrigin(slug string) string {
	safe := paths.SafeProjectName(slug)
	metaPath := filepath.Join(paths.ProjectsDir(), safe, projectMetaFileName)
	if raw, err := os.ReadFile(metaPath); err == nil {
		var meta projectMeta
		if json.Unmarshal(raw, &meta) == nil && strings.TrimSpace(meta.Origin) != "" {
			return strings.TrimSpace(meta.Origin)
		}
	}
	if isDemoProjectSlug(safe) {
		return "demo"
	}
	return ""
}

func writeProjectOrigin(dir, origin string) {
	raw, err := json.MarshalIndent(projectMeta{Origin: origin}, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, projectMetaFileName), append(raw, '\n'), 0o644)
}

// rejectDemoReadOnly blocks mutations of the sample project in public mode.
// The sample is meant to be explored and exported, never edited in place.
func rejectDemoReadOnly(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if !auth.IsPublicMode() || !demoReadOnlyProtectedPOST(p) {
		return false
	}
	raw := strings.TrimSpace(asStr(payload["project"]))
	if raw == "" {
		raw = strings.TrimSpace(asStr(payload["project_name"]))
	}
	if raw == "" {
		raw = strings.TrimSpace(asStr(payload["old_name"]))
	}
	if raw == "" {
		raw = strings.TrimSpace(asStr(payload["source_project"]))
	}
	slug := resolveProjectForRequest(r, raw)
	if projectOrigin(slug) != "demo" {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"ok":      false,
		"code":    "DEMO_READ_ONLY",
		"message": "示例项目为只读，请先点击顶部「复制为我的项目」后再编辑。",
	})
	return true
}

func demoReadOnlyProtectedPOST(p string) bool {
	switch p {
	case "/api/project/rename", "/api/project/trash":
		return true
	case "/api/v3/models":
		return false
	}
	if strings.HasPrefix(p, "/api/v3/") {
		return true
	}
	return strings.HasPrefix(p, "/api/v4/attachments/") ||
		strings.HasPrefix(p, "/api/v4/document/") ||
		p == "/api/v4/figures" ||
		strings.HasPrefix(p, "/api/v4/figures/") ||
		p == "/api/v4/metadata"
}

// handleCopyDemoProject makes a normal, editable copy of the read-only sample.
func handleCopyDemoProject(w http.ResponseWriter, r *http.Request, payload map[string]any) {
	newName := strings.TrimSpace(asStr(payload["new_name"]))
	sourceName := strings.TrimSpace(asStr(payload["source_project"]))
	if newName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "请填写新项目名称"})
		return
	}
	sourceSlug := resolveProjectForRequest(r, sourceName)
	if projectOrigin(sourceSlug) != "demo" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "只能复制示例项目"})
		return
	}
	user := auth.UsernameFromRequest(r)
	targetSafe := paths.SafeProjectName(newName)
	targetSlug := targetSafe
	if auth.IsPublicMode() {
		targetSlug = auth.ScopedSlug(user, targetSafe)
	}
	if targetSlug == sourceSlug {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "新项目名称不能与示例项目相同"})
		return
	}
	srcDir := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(sourceSlug))
	dstDir := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(targetSlug))
	if _, err := os.Stat(dstDir); err == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "同名项目已存在，请换一个名称"})
		return
	}
	if err := copyDirRecursive(srcDir, dstDir); err != nil {
		_ = os.RemoveAll(dstDir)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "复制示例项目失败: " + err.Error()})
		return
	}
	writeProjectOrigin(dstDir, "user")
	bbPath := filepath.Join(dstDir, "v3_blackboard.json")
	rewriteDemoProjectSlug(bbPath, targetSlug)
	srcDisplay := auth.DisplaySlug(user, sourceSlug)
	dstDisplay := auth.DisplaySlug(user, targetSlug)
	if srcDisplay != "" && dstDisplay != "" && srcDisplay != dstDisplay {
		if raw, err := os.ReadFile(bbPath); err == nil {
			s := string(raw)
			s = strings.ReplaceAll(s, "project="+srcDisplay+"&", "project="+dstDisplay+"&")
			s = strings.ReplaceAll(s, "project="+srcDisplay+`\u0026`, "project="+dstDisplay+"&")
			if s != string(raw) {
				_ = os.WriteFile(bbPath, []byte(s), 0o644)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"project_name": dstDisplay,
		"message":      "已复制为可编辑项目",
	})
}
