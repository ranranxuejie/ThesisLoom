package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"thesisloom/internal/appcfg"
)

func newV4TestHandler(t *testing.T) http.Handler {
	t.Helper()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	appcfg.Invalidate()
	t.Cleanup(appcfg.Invalidate)
	h := NewHandler()
	// 先建项目，保证 inputs/ 与 settings.json 落在临时工作区里
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v3/workspace?project=demo_v4", nil))
	if rec.Code != 200 {
		t.Fatalf("workspace bootstrap 失败: %d %s", rec.Code, rec.Body.String())
	}
	return h
}

func decodeRecJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v body=%s", err, rec.Body.String())
	}
	return out
}

func TestV4SettingsExposeV33Fields(t *testing.T) {
	h := newV4TestHandler(t)

	rec := getJSON(t, h, "/api/v4/settings")
	if rec.Code != 200 {
		t.Fatalf("GET settings 失败: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeRecJSON(t, rec)
	settings, _ := out["settings"].(map[string]any)
	if settings == nil {
		t.Fatalf("缺少 settings 字段: %s", rec.Body.String())
	}
	if got := toInt(settings["context_window_tokens"]); got != 1_000_000 {
		t.Fatalf("默认上下文窗口应为 1M，实际 %v", settings["context_window_tokens"])
	}
	if got := toInt(settings["tool_timeout_seconds"]); got != appcfg.Default().ToolTimeout {
		t.Fatalf("默认工具超时应为 %d，实际 %v", appcfg.Default().ToolTimeout, settings["tool_timeout_seconds"])
	}
	if got := asFloat(settings["retain_ratio"], -1); got != appcfg.Default().RetainRatio {
		t.Fatalf("默认保留比例应为 %v，实际 %v", appcfg.Default().RetainRatio, settings["retain_ratio"])
	}

	// 部分更新：只改出现的字段
	rec = postJSON(t, h, "/api/v4/settings", `{"settings":{"tool_timeout_seconds":45,"retain_ratio":0.25,"max_llm_retries":1,"max_tool_retries":4}}`)
	if rec.Code != 200 {
		t.Fatalf("POST settings 失败: %d %s", rec.Code, rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v4/settings")
	out = decodeRecJSON(t, rec)
	settings, _ = out["settings"].(map[string]any)
	if toInt(settings["tool_timeout_seconds"]) != 45 || asFloat(settings["retain_ratio"], -1) != 0.25 {
		t.Fatalf("新字段未生效: %v", settings)
	}
	if toInt(settings["max_llm_retries"]) != 1 || toInt(settings["max_tool_retries"]) != 4 {
		t.Fatalf("重试字段未生效: %v", settings)
	}
	// 未传的字段保持原值
	if toInt(settings["context_window_tokens"]) != 1_000_000 {
		t.Fatalf("未传字段不应被重置: %v", settings["context_window_tokens"])
	}
}

func TestV4AttachmentLifecycle(t *testing.T) {
	h := newV4TestHandler(t)

	content := "# 数据说明\n\nCWRU 数据集按 6:2:2 划分，基线准确率 91.4%。表 3 给出完整数字。\n"
	body := `{"project":"demo_v4","name":"data_notes.md","data_base64":"` +
		base64.StdEncoding.EncodeToString([]byte(content)) + `"}`
	rec := postJSON(t, h, "/api/v4/attachments/upload", body)
	if rec.Code != 200 {
		t.Fatalf("上传失败: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeRecJSON(t, rec)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("上传未成功: %s", rec.Body.String())
	}
	att, _ := out["attachment"].(map[string]any)
	id, _ := att["id"].(string)
	if id == "" {
		t.Fatalf("上传未返回附件 id: %s", rec.Body.String())
	}
	if got := toInt(att["chars"]); got == 0 {
		t.Fatalf("附件应抽取到正文: %v", att)
	}

	// describe：没有模型配置时应降级为确定性定位描述，而不是报错
	rec = postJSON(t, h, "/api/v4/attachments/describe", `{"project":"demo_v4","attachment_id":"`+id+`"}`)
	if rec.Code != 200 {
		t.Fatalf("describe 失败: %d %s", rec.Code, rec.Body.String())
	}
	out = decodeRecJSON(t, rec)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("describe 应降级成功: %s", rec.Body.String())
	}
	described, _ := out["attachment"].(map[string]any)
	pos, _ := described["positioning"].(map[string]any)
	if pos == nil || strings.TrimSpace(asStr(pos["summary"])) == "" {
		t.Fatalf("降级定位描述为空: %s", rec.Body.String())
	}
	if tags, _ := described["tags"].([]any); len(tags) == 0 {
		t.Fatalf("附件应有标签: %s", rec.Body.String())
	}

	// 列表：tags / used_by 字段存在
	rec = getJSON(t, h, "/api/v4/attachments?project=demo_v4")
	out = decodeRecJSON(t, rec)
	items, _ := out["attachments"].([]any)
	if len(items) != 1 {
		t.Fatalf("附件列表应有 1 条，实际 %d", len(items))
	}
	row, _ := items[0].(map[string]any)
	if _, has := row["tags"]; !has {
		t.Fatalf("附件列表缺少 tags 字段: %v", row)
	}
	if _, has := row["used_by"]; !has {
		t.Fatalf("附件列表缺少 used_by 字段: %v", row)
	}

	// 按 id 取正文（给 writer / 外部工具用）
	rec = getJSON(t, h, "/api/v4/attachments/text?project=demo_v4&attachment_id="+id)
	out = decodeRecJSON(t, rec)
	if ok, _ := out["ok"].(bool); !ok || !strings.Contains(asStr(out["content"]), "91.4%") {
		t.Fatalf("附件正文读取失败: %s", rec.Body.String())
	}

	// 人工编辑 summary / tags / 定位点
	rec = postJSON(t, h, "/api/v4/attachments/update", `{"project":"demo_v4","attachment_id":"`+id+`","summary":"人工摘要：CWRU 数据划分","tags":["数据集","划分"],"use_for":["实验设置"],"locators":["Table 3"]}`)
	if rec.Code != 200 {
		t.Fatalf("人工编辑失败: %d %s", rec.Code, rec.Body.String())
	}
	out = decodeRecJSON(t, rec)
	updated, _ := out["attachment"].(map[string]any)
	if asStr(updated["summary"]) != "人工摘要：CWRU 数据划分" {
		t.Fatalf("summary 未保存: %s", rec.Body.String())
	}
	if tags, _ := updated["tags"].([]any); len(tags) != 2 {
		t.Fatalf("tags 未保存: %s", rec.Body.String())
	}

	// 删除
	rec = postJSON(t, h, "/api/v4/attachments/delete", `{"project":"demo_v4","attachment_id":"`+id+`"}`)
	out = decodeRecJSON(t, rec)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("删除失败: %s", rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v4/attachments?project=demo_v4")
	out = decodeRecJSON(t, rec)
	if items, _ := out["attachments"].([]any); len(items) != 0 {
		t.Fatalf("删除后列表应为空，实际 %d", len(items))
	}
}

func TestV4StandardsImportFromURL(t *testing.T) {
	h := newV4TestHandler(t)

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><body><h1>改稿套路</h1><p>先给结论，再给证据；数字必须可追溯。</p></body></html>`))
	}))
	defer page.Close()

	rec := postJSON(t, h, "/api/v4/standards/import", `{"name":"导入的改稿套路","category":"revision","url":"`+page.URL+`"}`)
	if rec.Code != 200 {
		t.Fatalf("URL 导入失败: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeRecJSON(t, rec)
	std, _ := out["standard"].(map[string]any)
	if asStr(std["name"]) != "导入的改稿套路" {
		t.Fatalf("导入条目名称异常: %s", rec.Body.String())
	}
	if !strings.Contains(asStr(std["content"]), "先给结论") {
		t.Fatalf("HTML 未转成纯文本: %s", rec.Body.String())
	}

	// 失败链接必须 400，而不是写入半成品
	rec = postJSON(t, h, "/api/v4/standards/import", `{"name":"坏链接","url":"not-a-url"}`)
	if rec.Code != 400 {
		t.Fatalf("非法 url 应返回 400，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestV33CompatSettingsAndPatterns(t *testing.T) {
	h := newV4TestHandler(t)

	// 默认值视图
	rec := getJSON(t, h, "/api/v3/settings")
	if rec.Code != 200 {
		t.Fatalf("GET /api/v3/settings 失败: %d %s", rec.Code, rec.Body.String())
	}
	out := decodeRecJSON(t, rec)
	settings, _ := out["settings"].(map[string]any)
	defaults, _ := out["defaults"].(map[string]any)
	if toInt(settings["context_window"]) != 1_000_000 {
		t.Fatalf("v3.3 默认窗口应为 1M: %s", rec.Body.String())
	}
	if toInt(defaults["context_window"]) != 1_000_000 || toInt(defaults["tool_timeout_seconds"]) != appcfg.Default().ToolTimeout {
		t.Fatalf("defaults 视图异常: %s", rec.Body.String())
	}

	// 越界 → 400 + 中文 message
	rec = postJSON(t, h, "/api/v3/settings", `{"context_window":4000}`)
	if rec.Code != 400 {
		t.Fatalf("越界窗口应 400，实际 %d %s", rec.Code, rec.Body.String())
	}
	msg := asStr(decodeRecJSON(t, rec)["message"])
	if !strings.Contains(msg, "上下文窗口") {
		t.Fatalf("越界提示应为中文范围错误: %s", rec.Body.String())
	}

	// 合法部分更新
	rec = postJSON(t, h, "/api/v3/settings", `{"context_window":200000,"compaction_watermark":0.8}`)
	if rec.Code != 200 {
		t.Fatalf("合法更新失败: %d %s", rec.Code, rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v3/settings")
	settings, _ = decodeRecJSON(t, rec)["settings"].(map[string]any)
	if toInt(settings["context_window"]) != 200_000 || asFloat(settings["compaction_watermark"], -1) != 0.8 {
		t.Fatalf("v3.3 设置未生效: %s", rec.Body.String())
	}

	// 写作套路 = v4 的写作规范库（内置王教授框架必须存在）
	rec = getJSON(t, h, "/api/v3/patterns?project=demo_v4")
	if rec.Code != 200 {
		t.Fatalf("GET patterns 失败: %d %s", rec.Code, rec.Body.String())
	}
	out = decodeRecJSON(t, rec)
	patterns, _ := out["patterns"].([]any)
	if len(patterns) == 0 {
		t.Fatalf("应至少有一条内置套路: %s", rec.Body.String())
	}
	foundBuiltin := false
	for _, it := range patterns {
		row, _ := it.(map[string]any)
		if strings.Contains(asStr(row["name"]), "王教授") {
			foundBuiltin = true
			if toInt(row["chars"]) == 0 || strings.TrimSpace(asStr(row["text"])) == "" {
				t.Fatalf("内置套路正文为空: %v", row["name"])
			}
		}
	}
	if !foundBuiltin {
		t.Fatalf("缺少内置王教授改稿套路: %s", rec.Body.String())
	}

	// 导入 → 删除
	rec = postJSON(t, h, "/api/v3/patterns/import", `{"project":"demo_v4","name":"导入套路","category":"structure","text":"先给结论，再给证据，最后给边界。"}`)
	if rec.Code != 200 {
		t.Fatalf("patterns import 失败: %d %s", rec.Code, rec.Body.String())
	}
	out = decodeRecJSON(t, rec)
	pat, _ := out["pattern"].(map[string]any)
	pid := asStr(pat["id"])
	if pid == "" {
		t.Fatalf("导入套路未返回 id: %s", rec.Body.String())
	}
	rec = postJSON(t, h, "/api/v3/patterns/delete", `{"project":"demo_v4","id":"`+pid+`"}`)
	if rec.Code != 200 {
		t.Fatalf("patterns delete 失败: %d %s", rec.Code, rec.Body.String())
	}
}
