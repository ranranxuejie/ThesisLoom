package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceOmitsInternalPromptArtifacts(t *testing.T) {
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	projectDir := filepath.Join(root, "projects", "payload_test")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bb := map[string]any{
		"project_slug":  "payload_test",
		"title":         "Payload Test",
		"sections":      []any{},
		"prompt_log":    []map[string]any{{"role": "system", "content": "INTERNAL_PROMPT_SHOULD_NOT_SHIP"}},
		"prompt_commit": map[string]any{},
	}
	raw, _ := json.Marshal(bb)
	if err := os.WriteFile(filepath.Join(projectDir, "v3_blackboard.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler()
	rec := getJSON(t, h, "/api/v3/workspace?project=payload_test")
	if rec.Code != 200 {
		t.Fatalf("workspace failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, forbidden := range []string{"prompt_log", "prompt_commit", "INTERNAL_PROMPT_SHOULD_NOT_SHIP"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("workspace response leaked internal artifact %q", forbidden)
		}
	}
	if !strings.Contains(body, `"title":"Payload Test"`) {
		t.Fatalf("workspace response lost normal content: %s", body)
	}
}
