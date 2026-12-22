package api

import (
	"net/http"
	"strings"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
)

func handleAuthGET(w http.ResponseWriter, r *http.Request, p string) bool {
	if p != "/api/auth/me" {
		return false
	}
	pub := auth.IsPublicMode()
	user := auth.UsernameFromRequest(r)
	if pub && user != "" {
		EnsureDemoProjectForUser(user)
	}
	writeJSON(w, 200, map[string]any{
		"ok":            true,
		"public_mode":   pub,
		"authenticated": !pub || user != "",
		"username":      user,
		"is_admin":      user != "" && auth.IsAdminUsername(user),
	})
	return true
}

func handleAuthPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	switch p {
	case "/api/auth/register":
		u := asStr(payload["username"])
		pw := asStr(payload["password"])
		if err := auth.Register(u, pw); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		tok, err := auth.Login(u, pw)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		auth.SetSessionCookie(w, tok)
		uname := strings.ToLower(strings.TrimSpace(u))
		EnsureDemoProjectForUser(uname)
		writeJSON(w, 200, map[string]any{"ok": true, "username": uname, "is_admin": auth.IsAdminUsername(uname)})
		return true

	case "/api/auth/login":
		u := asStr(payload["username"])
		pw := asStr(payload["password"])
		tok, err := auth.Login(u, pw)
		if err != nil {
			writeJSON(w, 401, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		auth.SetSessionCookie(w, tok)
		uname := strings.ToLower(strings.TrimSpace(u))
		EnsureDemoProjectForUser(uname)
		writeJSON(w, 200, map[string]any{"ok": true, "username": uname, "is_admin": auth.IsAdminUsername(uname)})
		return true

	case "/api/auth/logout":
		auth.ClearSessionCookie(w)
		writeJSON(w, 200, map[string]any{"ok": true})
		return true
	}
	return false
}

// requirePublicAuth blocks unauthenticated /api/* requests when THESISLOOM_PUBLIC_MODE=1.
func requirePublicAuth(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !auth.IsPublicMode() {
		return "", true
	}
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/api/auth/") {
		return "", true
	}
	u := auth.UsernameFromRequest(r)
	if u == "" {
		writeJSON(w, 401, map[string]any{"ok": false, "code": "AUTH_REQUIRED", "message": "请先登录后再使用"})
		return "", false
	}
	return u, true
}

func resolveProjectForRequest(r *http.Request, raw string) string {
	s := strings.TrimSpace(raw)
	if auth.IsPublicMode() {
		u := auth.UsernameFromRequest(r)
		if s == "" && u != "" {
			prefix := "u_" + strings.ToLower(strings.TrimSpace(u)) + "__"
			for _, name := range paths.ListProjects() {
				if strings.HasPrefix(name, prefix) {
					return name
				}
			}
			s = "default"
		}
		if u != "" {
			return auth.ScopedSlug(u, s)
		}
	}
	if s == "" {
		s = paths.GetActiveProjectName()
	}
	return paths.SafeProjectName(s)
}
