package api

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"thesisloom"
	"thesisloom/internal/auth"
	"thesisloom/internal/httpclient"
	"thesisloom/internal/paths"
	"thesisloom/internal/swarm"
)

func NewHandler() http.Handler {
	if auth.IsPublicMode() {
		scrubPublicModeSecrets()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleAll)
	return corsMiddleware(gzipMiddleware(mux))
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.gz.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	_ = g.gz.Flush()
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/stream" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Del("Content-Length")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		defer gz.Close()
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, gz: gz}, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		b = []byte(`{"ok":false,"message":"json encode error"}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if w.Header().Get("Content-Encoding") == "" {
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func decodeJSONBody(r *http.Request) (map[string]any, error) {
	// 附件以 base64 上传，上限放宽到 48MB（附件本身限制 20MB）
	body, err := io.ReadAll(io.LimitReader(r.Body, 48*1024*1024))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return map[string]any{}, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload == nil {
		payload = map[string]any{}
	}
	return payload, nil
}

func handleAll(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if _, ok := requirePublicAuth(w, r); !ok {
		return
	}
	if rejectPublicModeLocalOnly(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		if handleGET(w, r, p) {
			return
		}
		serveFrontendStatic(w, p)
		return
	}
	if r.Method == http.MethodPost {
		handlePOST(w, r, p)
		return
	}
	http.NotFound(w, r)
}

func handleGET(w http.ResponseWriter, r *http.Request, p string) bool {
	if handleAuthGET(w, r, p) {
		return true
	}
	if handleAdminGET(w, r, p) {
		return true
	}
	if handleFeedbackAdminGET(w, r, p) {
		return true
	}
	if handleV4GET(w, r, p) {
		return true
	}
	if handleV3GET(w, r, p) {
		return true
	}
	q := r.URL.Query()
	switch {
	case strings.HasPrefix(p, "/api/state"):
		writeJSON(w, 200, ReadStateSnapshot())
		return true
	case strings.HasPrefix(p, "/api/inputs"):
		writeJSON(w, 200, ReadInputsPayload())
		return true
	case strings.HasPrefix(p, "/api/logs"):
		mode := strings.ToLower(strings.TrimSpace(q.Get("mode")))
		if mode != "key" && mode != "detail" {
			mode = "key"
		}
		lim := toInt(q.Get("limit"))
		if lim == 0 {
			lim = 80
		}
		if lim < 10 {
			lim = 10
		}
		if lim > 300 {
			lim = 300
		}
		writeJSON(w, 200, map[string]any{"ok": true, "mode": mode, "items": ReadWorkflowLogs(mode, lim)})
		return true
	case strings.HasPrefix(p, "/api/file"):
		rel := q.Get("path")
		if !paths.IsSafeRelPath(rel) {
			writeJSON(w, 200, map[string]any{"ok": false, "message": "非法路径"})
			return true
		}
		absP := paths.AbsolutePathInProject(rel)
		txt, err := paths.ReadFileText(absP)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": "文件不存在"})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "content": txt})
		return true
	case strings.HasPrefix(p, "/api/editable-files"):
		writeJSON(w, 200, map[string]any{"ok": true, "items": GetEditableInputDisplayFiles()})
		return true
	case strings.HasPrefix(p, "/api/input-file"):
		rel := q.Get("path")
		absP := paths.AbsolutePathInProject(rel)
		if !paths.IsSafeRelPath(rel) || !IsAllowedEditableInputFile(absP) {
			writeJSON(w, 200, map[string]any{"ok": false, "message": "非法或不允许编辑的路径"})
			return true
		}
		txt, err := paths.ReadFileText(absP)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": true, "path": rel, "content": ""})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": rel, "content": txt})
		return true
	case strings.HasPrefix(p, "/api/traces"):
		tid := strings.TrimSpace(q.Get("trace_id"))
		lim := toInt(q.Get("limit"))
		if lim == 0 {
			lim = 250
		}
		writeJSON(w, 200, BuildTracesPayload(tid, lim))
		return true
	case strings.HasPrefix(p, "/api/citations") || strings.HasPrefix(p, "/api/context"):
		ckpt := latestCheckpointPath()
		ckptData := map[string]any{}
		if ckpt != "" {
			if raw, err := paths.ReadFileText(ckpt); err == nil {
				_ = json.Unmarshal([]byte(raw), &ckptData)
			}
		}
		if strings.HasPrefix(p, "/api/citations") {
			writeJSON(w, 200, BuildCitationsPayload(ckptData))
		} else {
			writeJSON(w, 200, BuildContextPayload(ckptData))
		}
		return true
	case strings.HasPrefix(p, "/api/projects"):
		writeJSON(w, 200, map[string]any{"ok": true, "items": paths.ListProjects(), "current": paths.GetActiveProjectName()})
		return true
	}
	return false
}

func handlePOST(w http.ResponseWriter, r *http.Request, p string) {
	payload, err := decodeJSONBody(r)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "message": fmt.Sprintf("请求体解析失败: %v", err)})
		return
	}
	if handleAuthPOST(w, r, p, payload) {
		return
	}
	if handleFeedbackPOST(w, r, p, payload) {
		return
	}
	if rejectDemoReadOnly(w, r, p, payload) {
		return
	}
	if handleV4POST(w, r, p, payload) {
		return
	}
	if handleV3POST(w, r, p, payload) {
		return
	}
	switch p {
	case "/api/project/copy":
		handleCopyDemoProject(w, r, payload)
	case "/api/project/open":
		pn := strings.TrimSpace(asStr(payload["project_name"]))
		if pn == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "project_name 不能为空"})
			return
		}
		if auth.IsPublicMode() {
			user := auth.UsernameFromRequest(r)
			scoped := resolveProjectForRequest(r, pn)
			projRoot := filepath.Join(paths.ProjectsDir(), scoped)
			if err := os.MkdirAll(filepath.Join(projRoot, "inputs"), 0o755); err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
				return
			}
			writeProjectPreset(scoped, asStr(payload["preset"]))
			writeJSON(w, 200, map[string]any{
				"ok":           true,
				"project_name": auth.DisplaySlug(user, scoped),
			})
			return
		}
		name, err := paths.SetActiveProject(pn, "")
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return
		}
		writeProjectPreset(name, asStr(payload["preset"]))
		writeJSON(w, 200, map[string]any{"ok": true, "project_name": name, "project_root": paths.GetActiveProjectRoot()})
	case "/api/project/trash":
		pn := strings.TrimSpace(asStr(payload["project_name"]))
		if pn == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "project_name 不能为空"})
			return
		}
		scoped := resolveProjectForRequest(r, pn)
		// 彻底删除项目目录（避免 Windows 回收站 COM/Shell 权限失败导致删不掉项目）
		root := paths.GetProjectRootByName(scoped)
		if root == "" {
			writeJSON(w, 404, map[string]any{"ok": false, "message": "项目不存在: " + pn})
			return
		}
		if err := os.RemoveAll(root); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": "删除失败: " + err.Error()})
			return
		}
		// 如果删的是当前激活项目，自动切到剩余第一个项目（或空）
		if !auth.IsPublicMode() && paths.GetActiveProjectName() == scoped {
			if rest := paths.ListProjects(); len(rest) > 0 {
				_, _ = paths.SetActiveProject(rest[0], "")
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "deleted": pn, "message": "已彻底删除项目 " + pn})
	case "/api/project/rename":
		oldName := strings.TrimSpace(asStr(payload["old_name"]))
		newRaw := strings.TrimSpace(asStr(payload["new_name"]))
		newSafe := paths.SafeProjectName(newRaw)
		if oldName == "" || newSafe == "" || oldName == newSafe {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "请提供有效的新项目名称"})
			return
		}
		oldScoped := resolveProjectForRequest(r, oldName)
		newScoped := resolveProjectForRequest(r, newSafe)
		oldRoot := paths.GetProjectRootByName(oldScoped)
		if oldRoot == "" {
			writeJSON(w, 404, map[string]any{"ok": false, "message": "原项目不存在: " + oldName})
			return
		}
		newRoot := filepath.Join(paths.ProjectsDir(), newScoped)
		if _, err := os.Stat(newRoot); err == nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "目标项目名已存在: " + newSafe})
			return
		}
		if err := os.Rename(oldRoot, newRoot); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": "重命名失败: " + err.Error()})
			return
		}
		rewriteDemoProjectSlug(filepath.Join(newRoot, "v3_blackboard.json"), newScoped)
		if !auth.IsPublicMode() && paths.GetActiveProjectName() == oldScoped {
			_, _ = paths.SetActiveProject(newScoped, "")
		}
		user := auth.UsernameFromRequest(r)
		writeJSON(w, 200, map[string]any{
			"ok":       true,
			"old_name": auth.DisplaySlug(user, oldScoped),
			"new_name": auth.DisplaySlug(user, newScoped),
		})
	case "/api/project/open-folder":
		pn := strings.TrimSpace(asStr(payload["project_name"]))
		var root, resolved string
		if pn != "" {
			root = paths.GetProjectRootByName(pn)
			if root == "" {
				writeJSON(w, 400, map[string]any{"ok": false, "message": "项目不存在: " + pn})
				return
			}
			resolved = pn
		} else {
			resolved = paths.GetActiveProjectName()
			root = paths.GetActiveProjectRoot()
		}
		if err := paths.OpenFolderInOS(root); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": fmt.Sprintf("打开项目文件夹失败: %v", err), "project_name": resolved, "project_root": root})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "project_name": resolved, "project_root": root, "message": "已打开项目文件夹"})
	case "/api/snapshot/rollback":
		res := RollbackToSnapshotState(strings.TrimSpace(asStr(payload["state_path"])))
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/inputs":
		res := WriteInputsPayload(stripPublicModeInputSecrets(asStr(payload["content"])))
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/input-file":
		rel := strings.TrimSpace(asStr(payload["path"]))
		absP := paths.AbsolutePathInProject(rel)
		if !paths.IsSafeRelPath(rel) || !IsAllowedEditableInputFile(absP) {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "非法或不允许编辑的路径"})
			return
		}
		_ = os.MkdirAll(filepath.Dir(absP), 0o755)
		if err := os.WriteFile(absP, []byte(asStr(payload["content"])), 0o644); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": rel})
	case "/api/rag/query":
		topK := toInt(payload["top_k"])
		if topK == 0 {
			topK = 5
		}
		res := RunRAGQueryPayload(asStr(payload["query"]), topK, strings.TrimSpace(asStr(payload["source_type"])))
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/memory/rule":
		res := SaveConfirmedMemoryRule(payload, paths.GetActiveProjectName())
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/models/list":
		baseU := asStr(payload["base_url"])
		apiK := resolveTestAPIKey(baseU, firstStr(asStr(payload["api_key"]), asStr(payload["model_api_key"])))
		res := httpclient.FetchOpenAIModels(r.Context(), baseU, apiK)
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/models/test":
		baseU := asStr(payload["base_url"])
		apiK := resolveTestAPIKey(baseU, firstStr(asStr(payload["api_key"]), asStr(payload["model_api_key"])))
		res := httpclient.TestLLMConnection(r.Context(), baseU, apiK, asStr(payload["model"]), firstStr(asStr(payload["provider"]), "base_url"))
		code := 200
		if !asBool(res["ok"]) {
			code = 400
		}
		writeJSON(w, code, res)
	case "/api/action":
		code, res := HandleWorkflowAction(payload)
		writeJSON(w, code, res)
	default:
		http.NotFound(w, r)
	}
}

func resolveTestAPIKey(baseURL, explicitKey string) string {
	if k := strings.TrimSpace(explicitKey); k != "" {
		return k
	}
	// 公网模式下严格不兜底宿主机环境变量或共享配置文件，避免泄露宿主密钥
	if auth.IsPublicMode() {
		return ""
	}
	norm := strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	activeID, profiles := swarm.DefaultManager.ListModelProfiles()
	for _, p := range profiles {
		if norm != "" && strings.TrimRight(strings.ToLower(strings.TrimSpace(p.BaseURL)), "/") == norm && strings.TrimSpace(p.APIKey) != "" {
			return strings.TrimSpace(p.APIKey)
		}
	}
	for _, p := range profiles {
		if p.ID == activeID && strings.TrimSpace(p.APIKey) != "" {
			return strings.TrimSpace(p.APIKey)
		}
	}
	for _, envName := range []string{"TONGJI_API_KEY", "OPENAI_API_KEY", "DEEPSEEK_API_KEY", "MODEL_API_KEY"} {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			return v
		}
	}
	return ""
}

func serveFrontendStatic(w http.ResponseWriter, reqPath string) {
	if strings.HasPrefix(reqPath, "/api/") {
		http.NotFound(w, &http.Request{})
		return
	}
	diskDist := filepath.Join(paths.WorkspaceRoot(), "desktop_ui", "dist")
	if st, err := os.Stat(filepath.Join(diskDist, "index.html")); err == nil && !st.IsDir() {
		if serveFSFile(w, os.DirFS(diskDist), reqPath) {
			return
		}
	}
	if sub, err := fs.Sub(thesisloom.EmbeddedDist, "desktop_ui/dist"); err == nil {
		if serveFSFile(w, sub, reqPath) {
			return
		}
	}
	http.Error(w, "Frontend dist not found", http.StatusNotFound)
}

func serveFSFile(w http.ResponseWriter, fsys fs.FS, reqPath string) bool {
	rel := strings.TrimLeft(reqPath, "/\\")
	if rel == "" {
		rel = "index.html"
	}
	tryRead := func(name string) ([]byte, string, bool) {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, "", false
		}
		return b, name, true
	}
	body, servedName, ok := tryRead(rel)
	if !ok && !strings.Contains(filepath.Base(reqPath), ".") {
		body, servedName, ok = tryRead("index.html")
	}
	if !ok {
		return false
	}
	ext := strings.ToLower(filepath.Ext(servedName))
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".js", ".mjs":
		ctype = "application/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	case ".html":
		ctype = "text/html; charset=utf-8"
	case ".svg":
		ctype = "image/svg+xml"
	case ".png":
		ctype = "image/png"
	case ".ico":
		ctype = "image/x-icon"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	if w.Header().Get("Content-Encoding") == "" {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return true
}
