package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
	"thesisloom/internal/swarm"
)

// publicModeLocalOnlyMessage returns a user-facing explanation for endpoints
// that must never be reachable in the multi-tenant public deployment. Keeping
// this check at the HTTP boundary makes the guarantee independent of whether
// an individual handler remembers to check the deployment mode.
func publicModeLocalOnlyMessage(method, path string) (string, bool) {
	switch path {
	case "/api/v4/attachments/import-dir":
		if method == http.MethodPost {
			return "公网模式不支持读取服务器目录，请使用「选择文件」上传材料。", true
		}
	case "/api/v3/model-profiles", "/api/v3/model-profiles/activate", "/api/v3/model-profiles/delete":
		return "公网模式的模型配置仅保存在当前浏览器，不提供服务端配置档。", true
	case "/api/v3/model-routing":
		if method == http.MethodPost {
			return "公网模式不保存模型配置，请在当前浏览器中配置并携带 API Key。", true
		}
	}
	return "", false
}

// rejectPublicModeLocalOnly is the central route-level guard for public mode.
func rejectPublicModeLocalOnly(w http.ResponseWriter, r *http.Request) bool {
	if !auth.IsPublicMode() {
		return false
	}
	message, blocked := publicModeLocalOnlyMessage(r.Method, r.URL.Path)
	if !blocked {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"ok":      false,
		"code":    "LOCAL_ONLY",
		"message": message,
	})
	return true
}

var publicModeSecretInputKeys = []string{
	"model_api_key",
	"ark_api_key",
	"openalex_api_key",
}

// scrubPublicModeSecrets removes legacy persisted credentials before the
// public server starts accepting requests. It is deliberately a startup pass:
// the write paths are also blocked, so it does not need to run per request.
func scrubPublicModeSecrets() {
	if !auth.IsPublicMode() {
		return
	}
	_ = swarm.ClearModelProfileSecrets()

	candidates := []string{filepath.Join(paths.WorkspaceRoot(), "inputs", "inputs.json")}
	for _, name := range paths.ListProjects() {
		projectDir := filepath.Join(paths.ProjectsDir(), name)
		candidates = append(candidates,
			filepath.Join(projectDir, "inputs", "inputs.json"),
			filepath.Join(projectDir, "inputs.json"),
		)
	}
	for _, p := range candidates {
		scrubPublicModeInputFile(p)
	}
}

func scrubPublicModeInputFile(path string) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	raw, err := paths.ReadFileText(path)
	if err != nil {
		return
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil || data == nil {
		return
	}
	changed := false
	for _, key := range publicModeSecretInputKeys {
		if _, ok := data[key]; ok {
			delete(data, key)
			changed = true
		}
	}
	if !changed {
		return
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".scrub.tmp"
	if err := os.WriteFile(tmp, append(encoded, '\n'), 0o600); err != nil {
		return
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

// stripPublicModeInputSecrets is used by the legacy /api/inputs writer so an
// authenticated visitor cannot persist credentials through that endpoint.
func stripPublicModeInputSecrets(content string) string {
	if !auth.IsPublicMode() {
		return content
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(content), &data); err != nil || data == nil {
		return content
	}
	changed := false
	for _, key := range publicModeSecretInputKeys {
		if _, ok := data[key]; ok {
			delete(data, key)
			changed = true
		}
	}
	if !changed {
		return content
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return content
	}
	return string(encoded)
}
