package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
)

func TestEnsureDemoProjectForNewUser(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	// Seed a minimal template under tmp/demo_template/demo_omniphys_moe
	tpl := filepath.Join(tmp, "demo_template", demoProjectBaseSlug)
	if err := os.MkdirAll(filepath.Join(tpl, "inputs"), 0o755); err != nil {
		t.Fatal(err)
	}
	bbSample := map[string]any{
		"project_slug": demoProjectBaseSlug,
		"title":        "[示例 · 虚构数据] OmniPhys-MoE",
		"sections": []map[string]any{
			{"id": "abstract", "title": "摘要", "content": "> 示例声明：虚构数据", "word_count": 100},
		},
	}
	raw, _ := json.Marshal(bbSample)
	if err := os.WriteFile(filepath.Join(tpl, "v3_blackboard.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// Register alice via HTTP handler
	body := strings.NewReader(`{"username":"alice","password":"secret"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", body)
	rec := httptest.NewRecorder()
	handleAll(rec, req)
	if rec.Code != 200 {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}

	scoped := auth.ScopedSlug("alice", demoProjectBaseSlug)
	dstBB := filepath.Join(tmp, "projects", scoped, "v3_blackboard.json")
	data, err := os.ReadFile(dstBB)
	if err != nil {
		t.Fatalf("expected seeded demo blackboard at %s: %v", dstBB, err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["project_slug"] != scoped {
		t.Fatalf("project_slug=%v, want %s", got["project_slug"], scoped)
	}
	if projectOrigin(scoped) != "demo" {
		t.Fatalf("seeded demo project must carry origin=demo, got %q", projectOrigin(scoped))
	}
	if _, err := os.Stat(filepath.Join(tmp, "projects", scoped, projectMetaFileName)); err != nil {
		t.Fatalf("expected demo origin metadata: %v", err)
	}

	cookies := rec.Result().Cookies()
	doPost := func(path, payload string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handleAll(w, r)
		return w
	}
	wsReq := httptest.NewRequest(http.MethodGet, "/api/v3/workspace?project=demo_omniphys_moe", nil)
	for _, c := range cookies {
		wsReq.AddCookie(c)
	}
	wsRec := httptest.NewRecorder()
	handleAll(wsRec, wsReq)
	if wsRec.Code != http.StatusOK ||
		!strings.Contains(wsRec.Body.String(), `"project_origin":"demo"`) ||
		!strings.Contains(wsRec.Body.String(), `"readonly":true`) {
		t.Fatalf("workspace must expose demo origin/readonly: %d %s", wsRec.Code, wsRec.Body.String())
	}
	if w := doPost("/api/v3/materials", `{"project":"demo_omniphys_moe","title":"tamper","raw_materials":"x"}`); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"code":"DEMO_READ_ONLY"`) {
		t.Fatalf("demo project must be read-only: %d %s", w.Code, w.Body.String())
	}
	if w := doPost("/api/project/copy", `{"source_project":"demo_omniphys_moe","new_name":"my_paper"}`); w.Code != http.StatusOK {
		t.Fatalf("copy demo failed: %d %s", w.Code, w.Body.String())
	}
	targetScoped := auth.ScopedSlug("alice", "my_paper")
	if projectOrigin(targetScoped) != "user" {
		t.Fatalf("copied project must not be read-only demo, origin=%q", projectOrigin(targetScoped))
	}
	if w := doPost("/api/v3/materials", `{"project":"my_paper","title":"My Paper","raw_materials":"x"}`); w.Code != http.StatusOK {
		t.Fatalf("copied project should be editable: %d %s", w.Code, w.Body.String())
	}

	// If alice deletes the demo project, calling EnsureDemoProjectForUser again must not resurrect it
	if err := os.RemoveAll(filepath.Join(tmp, "projects", scoped)); err != nil {
		t.Fatal(err)
	}
	EnsureDemoProjectForUser("alice")
	if _, err := os.Stat(dstBB); !os.IsNotExist(err) {
		t.Fatalf("deleted demo project should not be re-seeded")
	}

	// Verify create / rename / delete via HTTP in public mode
	if w := doPost("/api/project/open", `{"project_name":"paper_a"}`); w.Code != 200 {
		t.Fatalf("open/create failed: %d %s", w.Code, w.Body.String())
	}
	if w := doPost("/api/project/rename", `{"old_name":"paper_a","new_name":"paper_b"}`); w.Code != 200 {
		t.Fatalf("rename failed: %d %s", w.Code, w.Body.String())
	}
	if w := doPost("/api/project/trash", `{"project_name":"paper_b"}`); w.Code != 200 {
		t.Fatalf("trash failed: %d %s", w.Code, w.Body.String())
	}
}

func TestDemoTemplateIntegrity(t *testing.T) {
	tpl := filepath.Join(paths.WorkspaceRoot(), "demo_template", demoProjectBaseSlug, "v3_blackboard.json")
	raw, err := os.ReadFile(tpl)
	if err != nil {
		t.Fatalf("read demo template: %v", err)
	}
	var bb map[string]any
	if err := json.Unmarshal(raw, &bb); err != nil {
		t.Fatalf("parse demo template: %v", err)
	}
	sections, _ := bb["sections"].([]any)
	if len(sections) != 7 {
		t.Fatalf("demo should have 7 sections, got %d", len(sections))
	}
	figures, _ := bb["figures"].([]any)
	if len(figures) != 4 {
		t.Fatalf("demo should embed 4 Python figures, got %d", len(figures))
	}
	all := ""
	for _, s := range sections {
		sm, _ := s.(map[string]any)
		content, _ := sm["content"].(string)
		all += content + "\n"
	}
	for _, want := range []string{"Fig. 1 占位符", "Fig. 5 占位符", "Fig. 7 占位符", "AI 绘图提示词", "示例声明"} {
		if !strings.Contains(all, want) {
			t.Fatalf("demo template missing %q", want)
		}
	}
	if strings.Count(all, "![") < 4 {
		t.Fatalf("demo template should embed at least 4 figures, got %d", strings.Count(all, "!["))
	}
}
