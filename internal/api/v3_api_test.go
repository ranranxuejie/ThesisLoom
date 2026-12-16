package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestV3APIEndpointsAndPatchLifecycle(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()

	// 1. Workspace bootstrap
	req := httptest.NewRequest(http.MethodGet, "/api/v3/workspace?project=demo_v3", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"project":"demo_v3"`) {
		t.Fatalf("workspace failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Save global writing profile
	profBody := `{"project":"demo_v3","scope":"global","profile":{"language":"Chinese","target_venue":"ACL","custom_rules":["No fabricated metrics"]}}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/profile", bytes.NewBufferString(profBody)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ACL"`) {
		t.Fatalf("profile save failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Switch mode & save raw materials
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/mode", bytes.NewBufferString(`{"project":"demo_v3","mode":"revision"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"revision"`) {
		t.Fatalf("mode failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/materials", bytes.NewBufferString(`{"project":"demo_v3","title":"Test Paper","raw_materials":"F1 = 88.5%"}`)))
	if rec.Code != 200 {
		t.Fatalf("materials failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Save section edit + download docx
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/section/save", bytes.NewBufferString(`{"project":"demo_v3","section_id":"experiments","title":"4. Experiments","content":"Achieved F1 = 88.5%."}`)))
	if rec.Code != 200 {
		t.Fatalf("section save failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/export/download?project=demo_v3&format=docx", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "demo_v3.docx") || len(rec.Body.Bytes()) < 200 {
		t.Fatalf("docx download failed: %d headers=%v len=%d", rec.Code, rec.Header(), len(rec.Body.Bytes()))
	}

	// 5. Add manual paper card
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/paper/add", bytes.NewBufferString(`{"project":"demo_v3","title":"Neural Retrieval","authors":"Li Ming","year":2025,"abstract":"Strong results."}`)))
	if rec.Code != 200 {
		t.Fatalf("paper add failed: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if json.Unmarshal(rec.Body.Bytes(), &out) != nil || out["ok"] != true {
		t.Fatalf("unexpected paper/add response: %s", rec.Body.String())
	}
}

func TestV31MemoryContextTracesEndpoints(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()
	proj := "v31_api"

	// 0. 先建项目，保证 inputs.json 存在
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/workspace?project="+proj, nil))
	if rec.Code != 200 {
		t.Fatalf("workspace bootstrap failed: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"long_term_memory"`) {
		t.Fatalf("workspace payload missing long_term_memory: %s", rec.Body.String())
	}

	// 1. 写入长期记忆
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/memory/rule",
		bytes.NewBufferString(`{"project":"`+proj+`","rule_text":"以后都用中文写作并保留英文术语对照","category":"semantic_preference","topic_key":"language","confirmed":true}`)))
	if rec.Code != 200 {
		t.Fatalf("memory/rule failed: %d %s", rec.Code, rec.Body.String())
	}
	var ruleOut map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ruleOut); err != nil || ruleOut["ok"] != true {
		t.Fatalf("unexpected memory/rule response: %s", rec.Body.String())
	}
	rule, _ := ruleOut["rule"].(map[string]any)
	ruleID, _ := rule["rule_id"].(string)
	if ruleID == "" {
		t.Fatalf("memory/rule missing rule_id: %s", rec.Body.String())
	}

	// 2. 读取记忆
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/memory?project="+proj, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "保留英文术语对照") {
		t.Fatalf("memory get failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. 拒绝含猜测词的规则
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/memory/rule",
		bytes.NewBufferString(`{"project":"`+proj+`","rule_text":"以后可能用英文写","category":"semantic_preference","topic_key":"language","confirmed":true}`)))
	if rec.Code != 400 {
		t.Fatalf("speculative rule should be rejected with 400, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. 上下文快照
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/context?project="+proj, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"context"`) || !strings.Contains(rec.Body.String(), `"ledger"`) {
		t.Fatalf("context endpoint failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. trace 瀑布流（此时为空也必须是合法结构）
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/traces?project="+proj+"&limit=50", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"spans"`) {
		t.Fatalf("traces endpoint failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. 无历史时轮级重试应返回 retried=false
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/chat/retry", bytes.NewBufferString(`{"project":"`+proj+`"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"retried":false`) {
		t.Fatalf("chat/retry without history failed: %d %s", rec.Code, rec.Body.String())
	}

	// 7. 删除记忆
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v3/memory/delete",
		bytes.NewBufferString(`{"project":"`+proj+`","rule_id":"`+ruleID+`"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"removed":true`) {
		t.Fatalf("memory/delete failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/memory?project="+proj, nil))
	if strings.Contains(rec.Body.String(), "保留英文术语对照") {
		t.Fatalf("rule not deleted: %s", rec.Body.String())
	}
}
