package swarm

import (
	"os"
	"strings"
	"testing"
)

func TestPublicModeModelProfilesNeverStoreOrCopyKeys(t *testing.T) {
	mgr, slug := newTestManager(t)
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	saved, err := mgr.UpsertModelProfile(ModelProfile{
		Provider: "openai_compat", BaseURL: "https://agi.tongji.edu.cn/v1",
		APIKey: "sk-public-must-not-persist", LeadModel: "lead", WorkerModel: "worker",
	})
	if err != nil {
		t.Fatalf("UpsertModelProfile failed: %v", err)
	}
	if saved.APIKey != "" {
		t.Fatalf("public mode must not return or store a key, got %q", saved.APIKey)
	}
	raw, err := os.ReadFile(ModelProfilesPath())
	if err != nil {
		t.Fatalf("read profiles: %v", err)
	}
	if strings.Contains(string(raw), "sk-public-must-not-persist") {
		t.Fatalf("public mode persisted a profile key: %s", raw)
	}

	if _, err := mgr.ActivateModelProfile(slug, saved.ID); err != nil {
		t.Fatalf("ActivateModelProfile failed: %v", err)
	}
	inputs := readProjectInputsConfig(slug)
	if _, ok := inputs["model_api_key"]; ok {
		t.Fatalf("public mode must not copy a key into project inputs: %#v", inputs["model_api_key"])
	}
}

func TestClearModelProfileSecretsRemovesLegacyKeys(t *testing.T) {
	_, _ = newTestManager(t)
	legacy := `{"active_id":"prof_legacy","profiles":[{"id":"prof_legacy","name":"legacy","provider":"openai_compat","base_url":"https://agi.tongji.edu.cn/v1","api_key":"sk-legacy-profile-key","lead_model":"lead","worker_model":"worker","updated_at":"2026-12-21T12:00:00+08:00"}]}`
	if err := os.WriteFile(ModelProfilesPath(), []byte(legacy), 0o600); err != nil {
		t.Fatalf("seed legacy profiles: %v", err)
	}
	if err := ClearModelProfileSecrets(); err != nil {
		t.Fatalf("ClearModelProfileSecrets failed: %v", err)
	}
	raw, err := os.ReadFile(ModelProfilesPath())
	if err != nil {
		t.Fatalf("read cleared profiles: %v", err)
	}
	if strings.Contains(string(raw), "sk-legacy-profile-key") {
		t.Fatalf("legacy key survived clearing: %s", raw)
	}
	if !strings.Contains(string(raw), `"id": "prof_legacy"`) {
		t.Fatalf("clearing must keep non-secret profile metadata: %s", raw)
	}
}
