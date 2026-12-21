package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelsTestAcceptsModelAPIKeyField(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if gotAuth != "Bearer sk-test-model-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"missing key"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK test-model"}}],"usage":{}}`))
	}))
	defer srv.Close()

	h := NewHandler()
	body := fmt.Sprintf(`{"base_url":%q,"model_api_key":"sk-test-model-key","model":"test-model","provider":"base_url"}`, srv.URL)
	rec := postJSON(t, h, "/api/models/test", body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("test connection with model_api_key failed: %d %s", rec.Code, rec.Body.String())
	}
	if gotAuth != "Bearer sk-test-model-key" {
		t.Fatalf("stub did not receive the key: %q", gotAuth)
	}
	if !strings.Contains(rec.Body.String(), `"reply":"OK test-model"`) {
		t.Fatalf("unexpected test reply: %s", rec.Body.String())
	}
}
