package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/swarm"
)

func TestPublicModeAuthIsolationAndStrictBYOK(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")
	t.Setenv("OPENAI_API_KEY", "sk-host-secret-must-not-leak")
	appcfg.Invalidate()
	t.Cleanup(appcfg.Invalidate)

	h := NewHandler()

	// 1. Unauthenticated API request must be rejected with 401
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/workspace", nil))
	if rec.Code != 401 {
		t.Fatalf("expected 401 in public mode without cookie, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Register Alice & Bob and verify separate project isolation
	regAndCookie := func(user, pw string) []*http.Cookie {
		raw, _ := json.Marshal(map[string]string{"username": user, "password": pw})
		r := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("register %s failed: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()
	}

	aliceCookies := regAndCookie("alice", "pass1234")
	bobCookies := regAndCookie("bob", "pass1234")

	// Alice writes a title in project "paper1"
	saveMat := func(cookies []*http.Cookie, proj, title string) {
		raw, _ := json.Marshal(map[string]string{"project": proj, "title": title, "raw_materials": "x"})
		r := httptest.NewRequest(http.MethodPost, "/api/v3/materials", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("save materials failed: %d %s", w.Code, w.Body.String())
		}
	}

	saveMat(aliceCookies, "paper1", "Alice Secret Paper")
	saveMat(bobCookies, "paper1", "Bob Own Paper")

	// Bob loads his "paper1" and must only see Bob's title, never Alice's
	reqBob := httptest.NewRequest(http.MethodGet, "/api/v3/workspace?project=paper1", nil)
	for _, c := range bobCookies {
		reqBob.AddCookie(c)
	}
	wBob := httptest.NewRecorder()
	h.ServeHTTP(wBob, reqBob)
	if wBob.Code != 200 || !strings.Contains(wBob.Body.String(), "Bob Own Paper") || strings.Contains(wBob.Body.String(), "Alice Secret Paper") {
		t.Fatalf("isolation failed: %s", wBob.Body.String())
	}

	// 3. Strict BYOK: ResolveModelRoles must NOT fall back to host env/profile API key
	_, _, baseReq, _ := swarm.DefaultManager.ResolveModelRoles("u_alice__paper1", swarm.RuntimeOverrides{})
	if baseReq.APIKey != "" {
		t.Fatalf("expected empty APIKey without visitor override in public mode, got %q", baseReq.APIKey)
	}
	_, _, byokReq, _ := swarm.DefaultManager.ResolveModelRoles("u_alice__paper1", swarm.RuntimeOverrides{APIKey: "sk-visitor-own"})
	if byokReq.APIKey != "sk-visitor-own" {
		t.Fatalf("expected visitor APIKey, got %q", byokReq.APIKey)
	}
}
