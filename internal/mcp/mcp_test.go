package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/paths"
)

func TestMCPJSONRPCAndSSE(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", tmp)
	inNote := paths.ProjectPath("inputs", "existing_material.md")
	_ = os.MkdirAll(filepath.Dir(inNote), 0o755)
	_ = os.WriteFile(inNote, []byte("# Material\nLine 1"), 0o644)

	srv := NewMCPServer(nil, "mcp", paths.GetActiveProjectRoot())
	initResp := srv.HandleJSONRPC(context.Background(), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	if initResp["error"] != nil {
		t.Fatalf("initialize error: %+v", initResp)
	}
	listResp := srv.HandleJSONRPC(context.Background(), map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	resMap, _ := listResp["result"].(map[string]any)
	toolsSlice, _ := resMap["tools"].([]map[string]any)
	if len(toolsSlice) != 7 {
		t.Fatalf("expected 7 read-only MCP tools for stage=mcp, got %d", len(toolsSlice))
	}

	var out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":10,"method":"ping"}` + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	srv.RunStdio(context.Background(), in, &out)
	var pingOut map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &pingOut); err != nil || pingOut["id"].(float64) != 10 {
		t.Fatalf("unexpected stdio output: %q", out.String())
	}

	ts := httptest.NewServer(srv.NewSSEHandler())
	defer ts.Close()
	hResp, err := http.Get(ts.URL + "/health")
	if err != nil || hResp.StatusCode != 200 {
		t.Fatalf("health check failed: %v", err)
	}
	_ = hResp.Body.Close()
}
