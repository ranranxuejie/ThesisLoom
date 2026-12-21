package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func publicRequest(t *testing.T, h http.Handler, cookies []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func registerPublicTestUser(t *testing.T, h http.Handler, user, password string) []*http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	rec := publicRequest(t, h, nil, http.MethodPost, "/api/auth/register", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("register %s failed: %d %s", user, rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()
}

func TestPublicModeScrubsLegacySecretsAndBlocksLocalOnlyRoutes(t *testing.T) {
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	profileJSON := fmt.Sprintf(`{"active_id":"prof_legacy","profiles":[{"id":"prof_legacy","name":"legacy","provider":"openai_compat","base_url":"https://agi.tongji.edu.cn/v1","api_key":%q,"lead_model":"lead","worker_model":"worker","updated_at":"2026-12-21T12:00:00+08:00"}]}`, testAPIKey)
	if err := os.WriteFile(filepath.Join(root, "model_profiles.json"), []byte(profileJSON), 0o600); err != nil {
		t.Fatalf("seed profiles: %v", err)
	}
	projectInputs := filepath.Join(root, "projects", "u_alice__paper1", "inputs")
	if err := os.MkdirAll(projectInputs, 0o755); err != nil {
		t.Fatalf("mkdir project inputs: %v", err)
	}
	inputsJSON := `{"topic":"keep me","model_api_key":"` + testAPIKey + `","ark_api_key":"sk-ark-secret","openalex_api_key":"oa-secret","lead_model":"lead"}`
	if err := os.WriteFile(filepath.Join(projectInputs, "inputs.json"), []byte(inputsJSON), 0o644); err != nil {
		t.Fatalf("seed project inputs: %v", err)
	}

	h := NewHandler()

	rawProfiles, err := os.ReadFile(filepath.Join(root, "model_profiles.json"))
	if err != nil {
		t.Fatalf("read scrubbed profiles: %v", err)
	}
	if strings.Contains(string(rawProfiles), testAPIKey) {
		t.Fatalf("public startup did not scrub profile key")
	}
	if !strings.Contains(string(rawProfiles), `"id": "prof_legacy"`) {
		t.Fatalf("scrubbing must preserve non-secret profile metadata: %s", rawProfiles)
	}
	rawInputs, err := os.ReadFile(filepath.Join(projectInputs, "inputs.json"))
	if err != nil {
		t.Fatalf("read scrubbed inputs: %v", err)
	}
	for _, leaked := range []string{testAPIKey, "sk-ark-secret", "oa-secret", "model_api_key", "ark_api_key", "openalex_api_key"} {
		if strings.Contains(string(rawInputs), leaked) {
			t.Fatalf("public startup left secret material in inputs: %s", rawInputs)
		}
	}
	if !strings.Contains(string(rawInputs), "keep me") {
		t.Fatalf("scrubbing removed non-secret inputs: %s", rawInputs)
	}

	cookies := registerPublicTestUser(t, h, "alice", "pass1234")

	localOnly := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v4/attachments/import-dir", `{"project":"paper1","path":"C:\\Windows"}`},
		{http.MethodGet, "/api/v3/model-profiles", ""},
		{http.MethodPost, "/api/v3/model-profiles", `{"name":"x","provider":"openai_compat","base_url":"https://example.com/v1","api_key":"` + testAPIKey + `","lead_model":"x","worker_model":"x"}`},
		{http.MethodPost, "/api/v3/model-profiles/activate", `{"project":"paper1","id":"prof_legacy"}`},
		{http.MethodPost, "/api/v3/model-profiles/delete", `{"id":"prof_legacy"}`},
		{http.MethodPost, "/api/v3/model-routing", `{"project":"paper1","lead_model":"x","model_api_key":"` + testAPIKey + `"}`},
	}
	for _, tc := range localOnly {
		rec := publicRequest(t, h, cookies, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"LOCAL_ONLY"`) {
			t.Fatalf("%s %s must be blocked in public mode, got %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	routing := publicRequest(t, h, cookies, http.MethodGet, "/api/v3/model-routing?project=paper1", "")
	if routing.Code != http.StatusOK || strings.Contains(routing.Body.String(), testAPIKey) || !strings.Contains(routing.Body.String(), `"has_key":false`) {
		t.Fatalf("public model-routing must not expose a persisted key: %d %s", routing.Code, routing.Body.String())
	}

	queryKey := publicRequest(t, h, cookies, http.MethodGet, "/api/v3/models?project=paper1&api_key=sk-query-secret", "")
	if queryKey.Code != http.StatusBadRequest || !strings.Contains(queryKey.Body.String(), `"code":"API_KEY_IN_QUERY"`) {
		t.Fatalf("API key in query must be rejected, got %d %s", queryKey.Code, queryKey.Body.String())
	}

	bodyKey := publicRequest(t, h, cookies, http.MethodPost, "/api/v3/models", `{"project":"paper1","base_url":"","api_key":"sk-body-secret"}`)
	if bodyKey.Code != http.StatusOK || strings.Contains(bodyKey.Body.String(), "sk-body-secret") || !strings.Contains(bodyKey.Body.String(), `"ok":false`) {
		t.Fatalf("body-based model list must fail softly without echoing the key, got %d %s", bodyKey.Code, bodyKey.Body.String())
	}
}

func TestStripPublicModeInputSecrets(t *testing.T) {
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")
	got := stripPublicModeInputSecrets(`{"topic":"x","model_api_key":"sk-secret","ark_api_key":"ark","openalex_api_key":"oa","language":"zh"}`)
	if strings.Contains(got, "sk-secret") || strings.Contains(got, "ark") || strings.Contains(got, "oa") {
		t.Fatalf("secret fields were not stripped: %s", got)
	}
	if !strings.Contains(got, `"topic":"x"`) || !strings.Contains(got, `"language":"zh"`) {
		t.Fatalf("non-secret fields were removed: %s", got)
	}
}
