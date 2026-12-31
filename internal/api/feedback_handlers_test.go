package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testFeedbackPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 20, G: 120, B: 240, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func feedbackRequest(t *testing.T, h http.Handler, cookies []*http.Cookie, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestFeedbackSubmissionAndAdminRead(t *testing.T) {
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	h := NewHandler()
	alice := registerAdminTestUser(t, h, "alice", "pass1234")
	admin := registerAdminTestUser(t, h, "admin", "pass1234")
	pngData := testFeedbackPNG(t)

	rec := feedbackRequest(t, h, alice, http.MethodPost, "/api/feedback", map[string]any{
		"text":    "论文画布里的公式偶尔被截断",
		"project": "u_alice__paper",
		"page":    "canvas",
		"images": []map[string]any{{
			"name":        "shot.png",
			"data_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData),
		}},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("submit feedback failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "feedback", "feedback.jsonl")); err != nil {
		t.Fatalf("feedback log missing: %v", err)
	}

	rec = feedbackRequest(t, h, alice, http.MethodGet, "/api/admin/feedback", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"ADMIN_REQUIRED"`) {
		t.Fatalf("non-admin must not read feedback: %d %s", rec.Code, rec.Body.String())
	}

	rec = feedbackRequest(t, h, admin, http.MethodGet, "/api/admin/feedback", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin feedback list failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK    bool `json:"ok"`
		Items []struct {
			ID     string `json:"id"`
			Text   string `json:"text"`
			Images []struct {
				URL string `json:"url"`
			} `json:"images"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || len(payload.Items) != 1 || payload.Items[0].Text != "论文画布里的公式偶尔被截断" {
		t.Fatalf("unexpected admin feedback payload: %s", rec.Body.String())
	}
	if len(payload.Items[0].Images) != 1 || payload.Items[0].Images[0].URL == "" {
		t.Fatalf("feedback image URL missing: %s", rec.Body.String())
	}

	rec = feedbackRequest(t, h, admin, http.MethodGet, payload.Items[0].Images[0].URL, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("admin image fetch failed: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	rec = feedbackRequest(t, h, alice, http.MethodGet, payload.Items[0].Images[0].URL, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin image fetch must be forbidden, got %d", rec.Code)
	}

	// Non-admin cannot adopt feedback; admin can mark adopted and revert.
	fbID := payload.Items[0].ID
	rec = feedbackRequest(t, h, alice, http.MethodPost, "/api/admin/feedback/status", map[string]any{"id": fbID, "status": "adopted"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin status update must be forbidden, got %d", rec.Code)
	}
	rec = feedbackRequest(t, h, admin, http.MethodPost, "/api/admin/feedback/status", map[string]any{
		"id": fbID, "status": "adopted", "admin_note": "已在 v4.8.4 实现",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"adopted"`) {
		t.Fatalf("admin adopt failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestFeedbackValidation(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	t.Setenv("THESISLOOM_PUBLIC_MODE", "1")

	h := NewHandler()
	alice := registerAdminTestUser(t, h, "alice", "pass1234")
	rec := feedbackRequest(t, h, alice, http.MethodPost, "/api/feedback", map[string]any{"text": "   "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty feedback must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
	rec = feedbackRequest(t, h, alice, http.MethodPost, "/api/feedback", map[string]any{
		"text":   "x",
		"images": []map[string]any{{"name": "fake.png", "data_base64": base64.StdEncoding.EncodeToString([]byte("not an image"))}},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "仅支持") {
		t.Fatalf("invalid image must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestFeedbackLocalMode(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	t.Setenv("THESISLOOM_PUBLIC_MODE", "")

	h := NewHandler()
	rec := feedbackRequest(t, h, nil, http.MethodPost, "/api/feedback", map[string]any{"text": "local feedback"})
	if rec.Code != http.StatusOK {
		t.Fatalf("local feedback submit failed: %d %s", rec.Code, rec.Body.String())
	}
}
