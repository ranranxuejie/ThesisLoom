package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/paths"
)

const SessionCookieName = "tl_session"

var reValidUser = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,24}$`)

type UserRecord struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	Salt         string `json:"salt"`
	CreatedAt    string `json:"created_at"`
	// Role is optional: "admin" grants access to the read-only admin console.
	// The username "admin" is also treated as an administrator for backward
	// compatibility with existing deployments.
	Role string `json:"role,omitempty"`
}

// UserSummary is the safe, public part of a user record for the admin console.
type UserSummary struct {
	Username  string `json:"username"`
	CreatedAt string `json:"created_at"`
	IsAdmin   bool   `json:"is_admin"`
}

var (
	authMu     sync.Mutex
	secretOnce sync.Once
	hmacSecret []byte
)

// IsPublicMode returns true when THESISLOOM_PUBLIC_MODE=1/true, enabling mandatory
// per-user login, workspace isolation, and strict BYOK (no host API key fallback).
func IsPublicMode() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("THESISLOOM_PUBLIC_MODE")))
	return v == "1" || v == "true" || v == "yes"
}

func getSecret() []byte {
	secretOnce.Do(func() {
		if env := strings.TrimSpace(os.Getenv("THESISLOOM_AUTH_SECRET")); env != "" {
			hmacSecret = []byte(env)
			return
		}
		p := filepath.Join(paths.WorkspaceRoot(), ".auth_secret")
		if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
			hmacSecret = b
			return
		}
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		hmacSecret = []byte(hex.EncodeToString(buf))
		_ = os.WriteFile(p, hmacSecret, 0o600)
	})
	return hmacSecret
}

func usersPath() string {
	return filepath.Join(paths.WorkspaceRoot(), "users.json")
}

func hashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

func loadUsersUnlocked() map[string]UserRecord {
	raw, err := os.ReadFile(usersPath())
	if err != nil {
		return map[string]UserRecord{}
	}
	var m map[string]UserRecord
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]UserRecord{}
	}
	return m
}

func saveUsersUnlocked(m map[string]UserRecord) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(usersPath(), append(raw, '\n'), 0o600)
}

// IsAdminUsername reports whether the account may use the admin console.
// Administrators can be configured in three ways:
//   - THESISLOOM_ADMIN_USERS=alice,bob (comma-separated usernames)
//   - a "role": "admin" field in users.json
//   - the built-in username "admin"
func IsAdminUsername(username string) bool {
	u := strings.ToLower(strings.TrimSpace(username))
	if u == "" {
		return false
	}
	if raw := strings.TrimSpace(os.Getenv("THESISLOOM_ADMIN_USERS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if strings.ToLower(strings.TrimSpace(part)) == u {
				return true
			}
		}
	}
	if u == "admin" {
		return true
	}
	authMu.Lock()
	rec, ok := loadUsersUnlocked()[u]
	authMu.Unlock()
	return ok && strings.EqualFold(strings.TrimSpace(rec.Role), "admin")
}

// ListUsers returns safe user metadata (never password hashes or salts).
func ListUsers() []UserSummary {
	authMu.Lock()
	users := loadUsersUnlocked()
	authMu.Unlock()
	out := make([]UserSummary, 0, len(users))
	for name, rec := range users {
		out = append(out, UserSummary{
			Username:  name,
			CreatedAt: rec.CreatedAt,
			IsAdmin:   strings.EqualFold(strings.TrimSpace(rec.Role), "admin") || strings.EqualFold(name, "admin"),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsAdmin != out[j].IsAdmin {
			return out[i].IsAdmin
		}
		return out[i].Username < out[j].Username
	})
	return out
}

func Register(username, password string) error {
	u := strings.ToLower(strings.TrimSpace(username))
	if !reValidUser.MatchString(u) {
		return fmt.Errorf("用户名需为 2-24 位字母、数字、下划线或连字符")
	}
	if len(password) < 4 {
		return fmt.Errorf("密码至少 4 位")
	}
	authMu.Lock()
	defer authMu.Unlock()
	users := loadUsersUnlocked()
	if _, exists := users[u]; exists {
		return fmt.Errorf("用户名 %q 已存在", u)
	}
	saltBuf := make([]byte, 8)
	_, _ = rand.Read(saltBuf)
	salt := hex.EncodeToString(saltBuf)
	users[u] = UserRecord{
		Username:     u,
		PasswordHash: hashPassword(password, salt),
		Salt:         salt,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	return saveUsersUnlocked(users)
}

func Login(username, password string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(username))
	authMu.Lock()
	users := loadUsersUnlocked()
	rec, ok := users[u]
	authMu.Unlock()
	if !ok || rec.PasswordHash != hashPassword(password, rec.Salt) {
		return "", fmt.Errorf("用户名或密码错误")
	}
	return IssueToken(u), nil
}

func IssueToken(username string) string {
	exp := time.Now().Add(7 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf("%s|%d", username, exp)
	mac := hmac.New(sha256.New, getSecret())
	_, _ = mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "|" + sig
}

func VerifyToken(tok string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(tok), "|")
	if len(parts) != 3 {
		return "", false
	}
	username, expStr, sigHex := parts[0], parts[1], parts[2]
	if !reValidUser.MatchString(username) {
		return "", false
	}
	var exp int64
	if _, err := fmt.Sscanf(expStr, "%d", &exp); err != nil || time.Now().Unix() > exp {
		return "", false
	}
	mac := hmac.New(sha256.New, getSecret())
	_, _ = mac.Write([]byte(username + "|" + expStr))
	expected := mac.Sum(nil)
	got, err := hex.DecodeString(sigHex)
	if err != nil || !hmac.Equal(expected, got) {
		return "", false
	}
	return username, true
}

func UsernameFromRequest(r *http.Request) string {
	if c, err := r.Cookie(SessionCookieName); err == nil {
		if u, ok := VerifyToken(c.Value); ok {
			return u
		}
	}
	return ""
}

func SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ScopedSlug isolates a user's projects under `u_<username>__<project>` in public mode.
func ScopedSlug(username, rawProject string) string {
	p := paths.SafeProjectName(rawProject)
	if username == "" {
		return p
	}
	prefix := "u_" + username + "__"
	if strings.HasPrefix(p, prefix) {
		return p
	}
	return prefix + p
}

// DisplaySlug strips the internal user prefix so each user sees clean project names.
func DisplaySlug(username, scoped string) string {
	if username == "" {
		return scoped
	}
	prefix := "u_" + username + "__"
	return strings.TrimPrefix(scoped, prefix)
}
