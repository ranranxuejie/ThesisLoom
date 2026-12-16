package swarm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"thesisloom/internal/llm"
)

// ================= v3.3 base_url 准入 + 多套 API 配置 =================

// readProjectInputsJSON 读取隔离工作区里项目的 inputs.json。
func readProjectInputsJSON(t *testing.T, slug string) map[string]any {
	t.Helper()
	root := os.Getenv("THESISLOOM_WORKSPACE_ROOT")
	p := filepath.Join(root, "projects", slug, "inputs", "inputs.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read inputs.json: %v", err)
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		t.Fatalf("inputs.json 不应写 BOM")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("inputs.json 非法 JSON: %v", err)
	}
	return m
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

func TestNormalizeBaseURL(t *testing.T) {
	// deepseek：忽略传入值，固定官方端点
	if got, err := llm.NormalizeBaseURL("deepseek", "https://whatever.example/v1"); err != nil || got != llm.DeepSeekBaseURL {
		t.Fatalf("deepseek 应固定为官方端点，实际 %q err=%v", got, err)
	}
	if got, err := llm.NormalizeBaseURL("deepseek", ""); err != nil || got != llm.DeepSeekBaseURL {
		t.Fatalf("deepseek 空 base_url 也应固定官方端点，实际 %q err=%v", got, err)
	}

	// openai_compat：去掉尾部斜杠
	got, err := llm.NormalizeBaseURL("openai_compat", "https://agi.tongji.edu.cn/v1/")
	if err != nil || got != "https://agi.tongji.edu.cn/v1" {
		t.Fatalf("尾部斜杠未被去掉：%q err=%v", got, err)
	}

	// 历史 provider 值 base_url 按 openai_compat 处理
	got, err = llm.NormalizeBaseURL("base_url", "https://agi.tongji.edu.cn/v1")
	if err != nil || got != "https://agi.tongji.edu.cn/v1" {
		t.Fatalf("历史 provider 别名未按 openai_compat 处理：%q err=%v", got, err)
	}

	// acai 测试代理被拒
	if _, err := llm.NormalizeBaseURL("openai_compat", "https://acai-proxy-api.onrender.com/v1"); err == nil {
		t.Fatalf("acai 测试代理必须被拒绝")
	} else if !strings.Contains(err.Error(), "已移除内置测试代理") {
		t.Fatalf("acai 拒绝提示不明确：%v", err)
	}

	// 空值报错
	if _, err := llm.NormalizeBaseURL("openai_compat", "   "); err == nil {
		t.Fatalf("空 base_url 必须报错")
	}

	// 缺协议 / 非法 URL
	if _, err := llm.NormalizeBaseURL("openai_compat", "agi.tongji.edu.cn/v1"); err == nil {
		t.Fatalf("缺少 http(s):// 必须报错")
	}
	if _, err := llm.NormalizeBaseURL("openai_compat", "https://"); err == nil {
		t.Fatalf("无 host 的 URL 必须报错")
	}

	// 其它 provider 报错
	if _, err := llm.NormalizeBaseURL("doubao", "https://agi.tongji.edu.cn/v1"); err == nil {
		t.Fatalf("非 deepseek/openai_compat 的 provider 必须报错")
	}
}

func TestForbiddenBaseURL(t *testing.T) {
	yes := []string{
		"https://acai-proxy-api.onrender.com/v1",
		"ACAI-proxy",
		"https://foo.onrender.com/v1",
	}
	for _, s := range yes {
		if !llm.IsForbiddenBaseURL(s) {
			t.Fatalf("应判定为已移除的测试代理: %q", s)
		}
	}
	no := []string{
		"",
		"https://api.deepseek.com",
		"https://agi.tongji.edu.cn/v1",
	}
	for _, s := range no {
		if llm.IsForbiddenBaseURL(s) {
			t.Fatalf("不应判定为测试代理: %q", s)
		}
	}
}

func TestModelProfileCRUD(t *testing.T) {
	mgr, slug := newTestManager(t)

	// 1. 新增：id 自动生成、base_url 规范化、名字缺省取 host
	saved, err := mgr.UpsertModelProfile(ModelProfile{
		Provider: "openai_compat", BaseURL: "https://agi.tongji.edu.cn/v1/",
		APIKey: "sk-first-key", LeadModel: "DeepSeek-V4.1-Flash", WorkerModel: "Qwen3.8-Flash-Next",
	})
	if err != nil {
		t.Fatalf("新增配置失败: %v", err)
	}
	if !strings.HasPrefix(saved.ID, "prof_") {
		t.Fatalf("id 应以 prof_ 开头，实际 %q", saved.ID)
	}
	if saved.BaseURL != "https://agi.tongji.edu.cn/v1" {
		t.Fatalf("base_url 未规范化: %q", saved.BaseURL)
	}
	if saved.Name != "agi.tongji.edu.cn" {
		t.Fatalf("默认名字应取 host，实际 %q", saved.Name)
	}
	if saved.UpdatedAt == "" {
		t.Fatalf("updated_at 未写入")
	}

	activeID, list := mgr.ListModelProfiles()
	if len(list) != 1 {
		t.Fatalf("列表应有 1 条，实际 %d", len(list))
	}
	if activeID != "" {
		t.Fatalf("新增配置不应自动激活，active_id=%q", activeID)
	}

	// 2. 同 id 更新：key 留空保留旧 key，历史 provider 归一化
	updated, err := mgr.UpsertModelProfile(ModelProfile{
		ID: saved.ID, Name: "同济平台", Provider: "base_url", BaseURL: "https://agi.tongji.edu.cn/v1",
		APIKey: "", LeadModel: "DeepSeek-V4.1-Flash", WorkerModel: "Qwen3.8-Flash-Next", FastModel: "Qwen3.8-Flash-Next",
	})
	if err != nil {
		t.Fatalf("更新配置失败: %v", err)
	}
	if updated.APIKey != "sk-first-key" {
		t.Fatalf("空 api_key 应保留旧密钥，实际 %q", updated.APIKey)
	}
	if updated.Provider != llm.ProviderOpenAICompat {
		t.Fatalf("provider 应归一化为 openai_compat，实际 %q", updated.Provider)
	}
	if updated.Name != "同济平台" {
		t.Fatalf("名字未更新: %q", updated.Name)
	}
	if _, list = mgr.ListModelProfiles(); len(list) != 1 {
		t.Fatalf("同 id 更新不应新增条目，实际 %d", len(list))
	}

	// 3. 激活：写入 inputs.json + 同步全局路由 + 写回 active_id
	routing, err := mgr.ActivateModelProfile(slug, saved.ID)
	if err != nil {
		t.Fatalf("激活配置失败: %v", err)
	}
	if routing.LeadModel != "DeepSeek-V4.1-Flash" || routing.WorkerModel != "Qwen3.8-Flash-Next" || routing.FastModel != "Qwen3.8-Flash-Next" {
		t.Fatalf("激活后的路由不符: %+v", routing)
	}
	inputs := readProjectInputsJSON(t, slug)
	if got := strOf(inputs["model_api_key"]); got != "sk-first-key" {
		t.Fatalf("inputs.json 的 model_api_key 错误: %q", got)
	}
	if got := strOf(inputs["base_url"]); got != "https://agi.tongji.edu.cn/v1" {
		t.Fatalf("inputs.json 的 base_url 错误: %q", got)
	}
	if got := strOf(inputs["model_provider"]); got != "base_url" {
		t.Fatalf("inputs.json 的 model_provider 应为运行时值 base_url，实际 %q", got)
	}
	if got := strOf(inputs["model"]); got != "DeepSeek-V4.1-Flash" {
		t.Fatalf("inputs.json 的 model 应等于 lead_model，实际 %q", got)
	}
	if got := strOf(inputs["lead_model"]); got != "DeepSeek-V4.1-Flash" {
		t.Fatalf("inputs.json 的 lead_model 错误: %q", got)
	}
	if got := strOf(inputs["worker_model"]); got != "Qwen3.8-Flash-Next" {
		t.Fatalf("inputs.json 的 worker_model 错误: %q", got)
	}
	if got := strOf(inputs["fast_model"]); got != "Qwen3.8-Flash-Next" {
		t.Fatalf("inputs.json 的 fast_model 错误: %q", got)
	}
	if activeID, _ = mgr.ListModelProfiles(); activeID != saved.ID {
		t.Fatalf("active_id 未写回，实际 %q", activeID)
	}

	// 4. 配置档文件：0600 + 无 BOM
	raw, err := os.ReadFile(ModelProfilesPath())
	if err != nil {
		t.Fatalf("读取 model_profiles.json 失败: %v", err)
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		t.Fatalf("model_profiles.json 不应写 BOM")
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(ModelProfilesPath())
		if err != nil {
			t.Fatalf("stat model_profiles.json: %v", err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("model_profiles.json 权限应为 0600，实际 %o", st.Mode().Perm())
		}
	}

	// 5. DeepSeek 官方配置：base_url 固定、名字取 host
	ds, err := mgr.UpsertModelProfile(ModelProfile{
		Provider: "deepseek", LeadModel: "deepseek-chat", WorkerModel: "deepseek-chat",
	})
	if err != nil {
		t.Fatalf("新增 DeepSeek 配置失败: %v", err)
	}
	if ds.BaseURL != llm.DeepSeekBaseURL || ds.Name != "api.deepseek.com" {
		t.Fatalf("DeepSeek 配置规范化错误: %+v", ds)
	}
	if _, err := mgr.ActivateModelProfile(slug, ds.ID); err != nil {
		t.Fatalf("激活 DeepSeek 配置失败: %v", err)
	}
	inputs = readProjectInputsJSON(t, slug)
	if got := strOf(inputs["base_url"]); got != llm.DeepSeekBaseURL {
		t.Fatalf("DeepSeek 激活后 base_url 应为官方端点，实际 %q", got)
	}

	// 6. 非法配置被拒绝（acai 测试代理）
	if _, err := mgr.UpsertModelProfile(ModelProfile{
		Provider: "openai_compat", BaseURL: "https://acai-proxy-api.onrender.com/v1", LeadModel: "x",
	}); err == nil {
		t.Fatalf("acai 测试代理必须被拒绝")
	}

	// 7. 删除：列表清空、active_id 清空、重复删除返回 false
	if !mgr.DeleteModelProfile(saved.ID) {
		t.Fatalf("删除已有配置应返回 true")
	}
	// 当前激活的是 DeepSeek 配置，删掉另一条不应影响 active_id
	if activeID, list = mgr.ListModelProfiles(); len(list) != 1 || activeID != ds.ID {
		t.Fatalf("删除未激活配置后应剩 1 条且 active_id 不变，实际 list=%d active=%q", len(list), activeID)
	}
	if !mgr.DeleteModelProfile(ds.ID) {
		t.Fatalf("删除 DeepSeek 配置应返回 true")
	}
	if activeID, list = mgr.ListModelProfiles(); len(list) != 0 || activeID != "" {
		t.Fatalf("删除激活配置后列表应为空且 active_id 清空，实际 list=%d active=%q", len(list), activeID)
	}
	if mgr.DeleteModelProfile("prof_missing") {
		t.Fatalf("删除不存在的配置应返回 false")
	}
	if _, err := mgr.ActivateModelProfile(slug, "prof_missing"); err == nil {
		t.Fatalf("激活不存在的配置必须报错")
	}
	_ = fmt.Sprintf("%v", slug)
}
