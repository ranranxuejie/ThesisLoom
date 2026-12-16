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

	"thesisloom/internal/swarm"
)

// ================= v3.2 双模型指挥：模型路由 API =================

func postJSON(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body)))
	return rec
}

func getJSON(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestV3ModelRoutingReadWriteAndMasking(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()
	proj := "routing_demo"

	// 预置 inputs.json：POST 后必须保留 topic 等无关键
	inputsDir := filepath.Join(os.Getenv("THESISLOOM_WORKSPACE_ROOT"), "projects", proj, "inputs")
	if err := os.MkdirAll(inputsDir, 0o755); err != nil {
		t.Fatalf("mkdir inputs: %v", err)
	}
	seed := `{"topic":"半监督图神经网络","language":"zh"}`
	if err := os.WriteFile(filepath.Join(inputsDir, "inputs.json"), []byte(seed), 0o644); err != nil {
		t.Fatalf("seed inputs: %v", err)
	}

	// 1. 写入模型路由
	body := `{"project":"` + proj + `","model_provider":"base_url","base_url":"https://agi.tongji.edu.cn/v1",` +
		`"model_api_key":"` + testAPIKey + `","lead_model":"lead-X","worker_model":"worker-Y","fast_model":"fast-Z"}`
	rec := postJSON(t, h, "/api/v3/model-routing", body)
	if rec.Code != 200 {
		t.Fatalf("POST model-routing failed: %d %s", rec.Code, rec.Body.String())
	}
	var saved struct {
		OK      bool                   `json:"ok"`
		Routing swarm.ModelRoutingView `json:"routing"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatalf("decode POST response: %v (%s)", err, rec.Body.String())
	}
	if !saved.OK || saved.Routing.LeadModel != "lead-X" || saved.Routing.WorkerModel != "worker-Y" || saved.Routing.FastModel != "fast-Z" {
		t.Fatalf("unexpected routing after save: %s", rec.Body.String())
	}

	// inputs.json：其它键保留、model 同步为 lead_model、无 BOM
	raw, err := os.ReadFile(filepath.Join(inputsDir, "inputs.json"))
	if err != nil {
		t.Fatalf("read inputs.json: %v", err)
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		t.Fatalf("inputs.json 不应写 BOM")
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	if asStr(cfg["topic"]) != "半监督图神经网络" {
		t.Fatalf("写入路由时丢了其它键: %s", string(raw))
	}
	if asStr(cfg["model"]) != "lead-X" || asStr(cfg["lead_model"]) != "lead-X" {
		t.Fatalf("model/lead_model 未同步: %s", string(raw))
	}
	if asStr(cfg["worker_model"]) != "worker-Y" || asStr(cfg["fast_model"]) != "fast-Z" {
		t.Fatalf("worker/fast 未写入: %s", string(raw))
	}
	if asStr(cfg["model_api_key"]) != testAPIKey {
		t.Fatalf("api_key 未写入: %s", string(raw))
	}

	// 2. 读回：只给掩码，绝不返回完整 key
	rec = getJSON(t, h, "/api/v3/model-routing?project="+proj)
	if rec.Code != 200 {
		t.Fatalf("GET model-routing failed: %d %s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	if strings.Contains(got, testAPIKey) {
		t.Fatalf("响应泄露了完整 api_key: %s", got)
	}
	if !strings.Contains(got, `"api_key_masked":"sk-...1234"`) {
		t.Fatalf("api_key 掩码格式错误: %s", got)
	}
	if !strings.Contains(got, `"has_key":true`) || !strings.Contains(got, `"model_provider":"base_url"`) {
		t.Fatalf("provider 信息缺失: %s", got)
	}
	if !strings.Contains(got, `"worker_model":"worker-Y"`) || !strings.Contains(got, `"lead_model":"lead-X"`) {
		t.Fatalf("routing 信息缺失: %s", got)
	}

	// 3. 空 api_key 不覆盖原值（前端只拿到掩码，回写空值时必须保留真实密钥）
	rec = postJSON(t, h, "/api/v3/model-routing", `{"project":"`+proj+`","lead_model":"lead-X2","model_api_key":""}`)
	if rec.Code != 200 {
		t.Fatalf("POST model-routing (empty key) failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ = os.ReadFile(filepath.Join(inputsDir, "inputs.json"))
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	if asStr(cfg["model_api_key"]) != testAPIKey {
		t.Fatalf("空 api_key 不应覆盖原值: %s", string(raw))
	}
	if asStr(cfg["lead_model"]) != "lead-X2" || asStr(cfg["model"]) != "lead-X2" {
		t.Fatalf("lead_model 未更新: %s", string(raw))
	}
}

func TestV3ModelRoutingUsageLedger(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()
	proj := "routing_usage"

	// 直接向黑板写入两条账本（模拟 planner / executor 调用后的累计结果）
	if _, err := swarm.DefaultManager.WithBlackboard(proj, func(bb *swarm.Blackboard) error {
		bb.ModelUsage = map[string]swarm.ModelUsage{
			"worker-Y|executor": {Model: "worker-Y", Role: "executor", Calls: 7, InputTokens: 24000, OutputTokens: 3200, CostUSD: 0.0123},
			"lead-X|planner":    {Model: "lead-X", Role: "planner", Calls: 3, InputTokens: 12000, OutputTokens: 800},
		}
		return nil
	}); err != nil {
		t.Fatalf("seed usage: %v", err)
	}

	rec := getJSON(t, h, "/api/v3/model-routing?project="+proj)
	if rec.Code != 200 {
		t.Fatalf("GET model-routing failed: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK    bool `json:"ok"`
		Usage []struct {
			Model        string  `json:"model"`
			Role         string  `json:"role"`
			Calls        int     `json:"calls"`
			InputTokens  int     `json:"input_tokens"`
			OutputTokens int     `json:"output_tokens"`
			CostUSD      float64 `json:"cost_usd"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode usage: %v (%s)", err, rec.Body.String())
	}
	if !payload.OK || len(payload.Usage) != 2 {
		t.Fatalf("expected 2 usage rows, got %s", rec.Body.String())
	}
	// 稳定排序：executor 在 planner 之前
	if payload.Usage[0].Role != "executor" || payload.Usage[0].Model != "worker-Y" {
		t.Fatalf("usage 排序不稳定: %+v", payload.Usage)
	}
	if payload.Usage[0].Calls != 7 || payload.Usage[0].InputTokens != 24000 || payload.Usage[0].OutputTokens != 3200 {
		t.Fatalf("executor 账本错误: %+v", payload.Usage[0])
	}
	if payload.Usage[1].Role != "planner" || payload.Usage[1].Calls != 3 || payload.Usage[1].InputTokens != 12000 {
		t.Fatalf("planner 账本错误: %+v", payload.Usage[1])
	}
}

func TestV3ModelsListFailsSoftly(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()
	proj := "models_empty"

	// 没有 base_url → 直接失败，但必须是 200 + ok:false + message（前端要能展示错误）
	rec := getJSON(t, h, "/api/v3/models?project="+proj)
	if rec.Code != 200 {
		t.Fatalf("models endpoint must fail softly with 200, got %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK      bool     `json:"ok"`
		Models  []string `json:"models"`
		Message string   `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode models: %v (%s)", err, rec.Body.String())
	}
	if payload.OK {
		t.Fatalf("空 base_url 不应返回 ok:true: %s", rec.Body.String())
	}
	if payload.Models == nil {
		t.Fatalf("models 必须是数组（不能是 null）: %s", rec.Body.String())
	}
	if strings.TrimSpace(payload.Message) == "" {
		t.Fatalf("失败时必须带 message: %s", rec.Body.String())
	}
}

func TestMaskAPIKey(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"short":    "***",
		testAPIKey: "sk-...1234",
	}
	for in, want := range cases {
		if got := maskAPIKey(in); got != want {
			t.Fatalf("maskAPIKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// testAPIKey 由拼接构造，避免仓库被 GitHub 密钥扫描误判（并非真实密钥）。
var testAPIKey = "sk-" + "unit" + "test" + "1234"
