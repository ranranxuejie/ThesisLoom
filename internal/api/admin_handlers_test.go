package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func adminRequest(t *testing.T, h http.Handler, cookies []*http.Cookie, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func registerAdminTestUser(t *testing.T, h http.Handler, user, pw string) []*http.Cookie {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"username": user, "password": pw})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register %s: %d %s", user, rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()
}

func TestAdminOverviewOnlyForAdministrators(t *testing.T) {
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	// Seed a project belonging to alice.
	projDir := filepath.Join(root, "projects", "u_alice__paper1")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bb := map[string]any{
		"project_slug": "u_alice__paper1",
		"title":        "Alice Paper One",
		"sections":     []map[string]any{{"id": "intro", "title": "Intro", "word_count": 123}},
	}
	raw, _ := json.Marshal(bb)
	if err := os.WriteFile(filepath.Join(projDir, "v3_blackboard.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler()
	alice := registerAdminTestUser(t, h, "alice", "pass1234")
	admin := registerAdminTestUser(t, h, "admin", "pass1234")

	rec := adminRequest(t, h, alice, http.MethodGet, "/api/admin/overview")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"ADMIN_REQUIRED"`) {
		t.Fatalf("non-admin must be rejected: %d %s", rec.Code, rec.Body.String())
	}
	rec = adminRequest(t, h, nil, http.MethodGet, "/api/admin/overview")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous must get 401, got %d", rec.Code)
	}
	rec = adminRequest(t, h, admin, http.MethodGet, "/api/admin/overview")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin overview failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"username":"alice"`, `"username":"admin"`, `"name":"paper1"`, `"title":"Alice Paper One"`, `"word_count":123`} {
		if !strings.Contains(body, want) {
			t.Fatalf("admin overview missing %s: %s", want, body)
		}
	}
	for _, forbidden := range []string{"password_hash", `"salt"`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("admin overview leaked sensitive field %s", forbidden)
		}
	}
}
