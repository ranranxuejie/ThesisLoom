package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"thesisloom/internal/paths"
)

func TestHTTPAPIEndpointsAndSPA(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)
	_ = os.MkdirAll(filepath.Join(tmp, "inputs", "guidance"), 0o755)
	_ = os.MkdirAll(filepath.Join(tmp, "inputs", "review"), 0o755)

	h := NewHandler()
	ts := httptest.NewServer(h)
	defer ts.Close()

	for _, ep := range []string{"/api/state", "/api/inputs", "/api/projects", "/api/editable-files", "/api/traces", "/api/citations", "/api/context"} {
		resp, err := http.Get(ts.URL + ep)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("GET %s failed: status=%v err=%v", ep, resp, err)
		}
		var m map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil || m["ok"] != true {
			t.Fatalf("GET %s invalid json: %+v err=%v", ep, m, err)
		}
		_ = resp.Body.Close()
	}

	// SPA embedded fallback should serve index.html
	rootResp, err := http.Get(ts.URL + "/")
	if err != nil || rootResp.StatusCode != 200 {
		t.Fatalf("GET / failed: err=%v resp=%v", err, rootResp)
	}
	_ = rootResp.Body.Close()

	// POST /api/memory/rule and /api/project/open
	body, _ := json.Marshal(map[string]any{"project_name": "demo_go"})
	pResp, err := http.Post(ts.URL+"/api/project/open", "application/json", bytes.NewReader(body))
	if err != nil || pResp.StatusCode != 200 {
		t.Fatalf("POST /api/project/open failed: %v", err)
	}
	_ = pResp.Body.Close()
	if paths.GetActiveProjectName() != "demo_go" {
		t.Fatalf("expected active project demo_go")
	}
}
