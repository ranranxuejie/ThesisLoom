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

	// If alice deletes the demo project, calling EnsureDemoProjectForUser again must not resurrect it
	if err := os.RemoveAll(filepath.Join(tmp, "projects", scoped)); err != nil {
		t.Fatal(err)
	}
	EnsureDemoProjectForUser("alice")
	if _, err := os.Stat(dstBB); !os.IsNotExist(err) {
		t.Fatalf("deleted demo project should not be re-seeded")
	}

	// Verify create / rename / delete via HTTP in public mode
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
