package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thesisloom/internal/llm"
)

// ================= v3.3 多套 API 配置（model-profiles）=================

func TestV3ModelProfilesLifecycle(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()
	proj := "profiles_demo"

	// 1. 新增一套 OpenAI 兼容配置（尾部斜杠会被规范化，名字缺省取 host）
	rec := postJSON(t, h, "/api/v3/model-profiles", `{"name":"","provider":"openai_compat",`+
		`"base_url":"https://agi.tongji.edu.cn/v1/","api_key":"`+testAPIKey+`",`+
		`"lead_model":"DeepSeek-V4.1-Flash","worker_model":"Qwen3.8-Flash-Next","fast_model":"Qwen3.8-Flash-Next"}`)
	if rec.Code != 200 {
		t.Fatalf("POST model-profiles failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), testAPIKey) {
		t.Fatalf("响应泄露了完整 api_key: %s", rec.Body.String())
	}
	var created struct {
		OK      bool `json:"ok"`
		Profile struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Provider     string `json:"provider"`
			BaseURL      string `json:"base_url"`
			APIKeyMasked string `json:"api_key_masked"`
			LeadModel    string `json:"lead_model"`
			WorkerModel  string `json:"worker_model"`
			FastModel    string `json:"fast_model"`
		} `json:"profile"`
		Profiles []map[string]any `json:"profiles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode POST model-profiles: %v (%s)", err, rec.Body.String())
	}
	if !created.OK || !strings.HasPrefix(created.Profile.ID, "prof_") {
		t.Fatalf("unexpected create response: %s", rec.Body.String())
	}
	if created.Profile.BaseURL != "https://agi.tongji.edu.cn/v1" {
		t.Fatalf("base_url 未规范化: %q", created.Profile.BaseURL)
	}
	if created.Profile.Name != "agi.tongji.edu.cn" {
		t.Fatalf("默认名字应为 host: %q", created.Profile.Name)
	}
	if created.Profile.APIKeyMasked != "sk-...1234" {
		t.Fatalf("api_key 掩码错误: %q", created.Profile.APIKeyMasked)
	}
	if len(created.Profiles) != 1 {
		t.Fatalf("profiles 应有 1 条: %s", rec.Body.String())
	}

	// 2. 列表：只回显掩码
	rec = getJSON(t, h, "/api/v3/model-profiles")
	if rec.Code != 200 || strings.Contains(rec.Body.String(), testAPIKey) {
		t.Fatalf("GET model-profiles failed or leaked key: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"api_key_masked":"sk-...1234"`) {
		t.Fatalf("GET model-profiles 缺少掩码: %s", rec.Body.String())
	}

	// 3. acai 测试代理必须被 400 拒绝，且给出中文提示
	rec = postJSON(t, h, "/api/v3/model-profiles", `{"provider":"openai_compat",`+
		`"base_url":"https://acai-proxy-api.onrender.com/v1","lead_model":"x"}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "已移除内置测试代理") {
		t.Fatalf("acai 配置应 400 拒绝: %d %s", rec.Code, rec.Body.String())
	}

	// 4. 激活：写入项目 inputs.json，返回生效路由
	rec = postJSON(t, h, "/api/v3/model-profiles/activate", `{"project":"`+proj+`","id":"`+created.Profile.ID+`"}`)
	if rec.Code != 200 {
		t.Fatalf("activate failed: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"active_id":"`+created.Profile.ID+`"`) ||
		!strings.Contains(rec.Body.String(), `"worker_model":"Qwen3.8-Flash-Next"`) {
		t.Fatalf("unexpected activate response: %s", rec.Body.String())
	}
	inputsPath := filepath.Join(os.Getenv("THESISLOOM_WORKSPACE_ROOT"), "projects", proj, "inputs", "inputs.json")
	raw, err := os.ReadFile(inputsPath)
	if err != nil {
		t.Fatalf("read inputs.json: %v", err)
	}
	var inputs map[string]any
	if err := json.Unmarshal(raw, &inputs); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	if asStr(inputs["model_api_key"]) != testAPIKey {
		t.Fatalf("inputs.json 的 model_api_key 错误: %s", string(raw))
	}
	if asStr(inputs["base_url"]) != "https://agi.tongji.edu.cn/v1" || asStr(inputs["model_provider"]) != "base_url" {
		t.Fatalf("inputs.json 连接配置错误: %s", string(raw))
	}

	// 5. 旧接口 POST /api/v3/model-routing 也走同一套校验：deepseek 固定官方端点
	rec = postJSON(t, h, "/api/v3/model-routing", `{"project":"`+proj+`","model_provider":"deepseek",`+
		`"lead_model":"deepseek-chat","worker_model":"deepseek-chat"}`)
	if rec.Code != 200 {
		t.Fatalf("POST model-routing(deepseek) failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ = os.ReadFile(inputsPath)
	inputs = map[string]any{}
	if err := json.Unmarshal(raw, &inputs); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	if asStr(inputs["base_url"]) != llm.DeepSeekBaseURL {
		t.Fatalf("deepseek 应写入官方端点: %s", string(raw))
	}
	// acai 通过旧接口写入同样被拒
	rec = postJSON(t, h, "/api/v3/model-routing", `{"project":"`+proj+`","model_provider":"base_url",`+
		`"base_url":"https://acai-proxy-api.onrender.com/v1"}`)
	if rec.Code != 400 {
		t.Fatalf("acai base_url 应 400 拒绝: %d %s", rec.Code, rec.Body.String())
	}

	// 只回传 provider（不传 base_url）时沿用项目已保存的端点，只改模型名
	rec = postJSON(t, h, "/api/v3/model-routing", `{"project":"`+proj+`","model_provider":"base_url",`+
		`"lead_model":"deepseek-reasoner","worker_model":"deepseek-chat"}`)
	if rec.Code != 200 {
		t.Fatalf("仅回传 provider 应沿用已保存 base_url: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ = os.ReadFile(inputsPath)
	inputs = map[string]any{}
	if err := json.Unmarshal(raw, &inputs); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	if asStr(inputs["base_url"]) != llm.DeepSeekBaseURL || asStr(inputs["lead_model"]) != "deepseek-reasoner" {
		t.Fatalf("沿用 base_url / 更新模型失败: %s", string(raw))
	}

	// 6. 删除
	rec = postJSON(t, h, "/api/v3/model-profiles/delete", `{"id":"`+created.Profile.ID+`"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"deleted":true`) {
		t.Fatalf("delete failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v3/model-profiles")
	if !strings.Contains(rec.Body.String(), `"profiles":[]`) {
		t.Fatalf("删除后列表应为空: %s", rec.Body.String())
	}
}
