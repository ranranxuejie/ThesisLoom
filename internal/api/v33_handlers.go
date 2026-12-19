package api

import (
	"fmt"
	"net/http"
	"strings"

	"thesisloom/internal/attach"
	"thesisloom/internal/standards"
	"thesisloom/internal/swarm"
)

// v33_handlers.go —— v3.3 兼容视图。
//
// v4 已经把「附件库 / 全局超参数 / 写作套路」分别落在 internal/attach、
// internal/appcfg、internal/standards 三个包里；v3.3 不再另存一份数据，
// 这里只提供 v3.3 的 JSON 形状（前端与脚本仍可用旧字段名），
// 所有读写都转调 v4 的唯一事实来源，避免两套数据打架。

func handleV33GET(w http.ResponseWriter, r *http.Request, p string) bool {
	q := r.URL.Query()
	slug := resolveProjectForRequest(r, q.Get("project"))

	switch p {
	case "/api/v3/settings":
		writeJSON(w, 200, map[string]any{
			"ok":       true,
			"settings": swarm.LoadSettings(),
			"defaults": swarm.DefaultSettings(),
			"path":     settingsPathHint(),
		})
		return true

	case "/api/v3/attachments":
		// v3.3 形状：把 attach.Attachment 映射成前端约定的字段
		items := attach.NewStore(slug).List()
		rows := make([]map[string]any, 0, len(items))
		for _, a := range items {
			rows = append(rows, attachmentV33Row(a))
		}
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "attachments": rows})
		return true

	case "/api/v3/patterns":
		// v3.3 的「写作套路」= v4 的写作规范库（standards）
		items := standardsListRows()
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "patterns": items, "count": len(items)})
		return true
	}
	return false
}

func handleV33POST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	slug := resolveProjectForRequest(r, asStr(payload["project"]))

	switch p {
	case "/api/v3/settings":
		cur := swarm.LoadSettings()
		next, err := applyV33SettingsPatch(cur, payload)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		if err := swarm.SaveSettings(next); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{
			"ok":       true,
			"settings": swarm.LoadSettings(),
			"defaults": swarm.DefaultSettings(),
		})
		return true

	case "/api/v3/attachments/analyze":
		id := strings.TrimSpace(asStr(payload["id"]))
		if id == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "id 不能为空"})
			return true
		}
		_, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, swarm.RuntimeOverrides{})
		att, err := swarm.DefaultManager.DescribeAttachment(r.Context(), slug, id, baseReq, workerModel)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "attachment": attachmentV33Row(att)})
		return true

	case "/api/v3/attachments/update":
		id := strings.TrimSpace(asStr(payload["id"]))
		store := attach.NewStore(slug)
		a, ok := store.Get(id)
		if !ok {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "附件不存在: " + id})
			return true
		}
		if v, has := payload["summary"]; has {
			a.Summary = strings.TrimSpace(asStr(v))
		}
		if v, has := payload["locator"]; has {
			pos := a.Positioning
			if pos == nil {
				pos = &attach.Positioning{Kind: "other", Confidence: 0.5}
			}
			pos.Summary = strings.TrimSpace(asStr(v))
			a.Positioning = pos
		}
		if v, has := payload["tags"]; has {
			a.Tags = toStrList(v)
		}
		if err := store.Update(a); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		swarm.DefaultManager.SyncAttachments(slug)
		if fresh, ok2 := store.Get(id); ok2 {
			a = fresh
		}
		writeJSON(w, 200, map[string]any{"ok": true, "attachment": attachmentV33Row(a)})
		return true

	case "/api/v3/attachments/delete":
		id := strings.TrimSpace(asStr(payload["id"]))
		ok := attach.NewStore(slug).Delete(id)
		swarm.DefaultManager.SyncAttachments(slug)
		writeJSON(w, 200, map[string]any{"ok": ok, "deleted": ok, "id": id})
		return true

	case "/api/v3/patterns/delete":
		id := strings.TrimSpace(asStr(payload["id"]))
		ok, msg := standardsDelete(id)
		writeJSON(w, 200, map[string]any{"ok": ok, "message": msg, "patterns": standardsListRows()})
		return true

	case "/api/v3/patterns":
		// 新建/更新写作套路（= v4 的写作规范库条目），enabled 可切换
		st := standards.Standard{
			ID:       strings.TrimSpace(asStr(payload["id"])),
			Name:     strings.TrimSpace(asStr(payload["name"])),
			Category: strings.TrimSpace(asStr(payload["category"])),
			Content:  asStr(payload["text"]),
			Source:   "manual",
			Enabled:  true,
		}
		if v, ok := payload["enabled"].(bool); ok {
			st.Enabled = v
		}
		if st.Category == "" {
			st.Category = "structure"
		}
		saved, err := standards.NewStore().Upsert(st)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "pattern": standardsRow(saved), "patterns": standardsListRows()})
		return true

	case "/api/v3/patterns/import":
		name := strings.TrimSpace(asStr(payload["name"]))
		category := strings.TrimSpace(asStr(payload["category"]))
		text := asStr(payload["text"])
		source := strings.TrimSpace(asStr(payload["source"]))
		if source == "" {
			source = "import"
		}
		if urlStr := strings.TrimSpace(asStr(payload["url"])); urlStr != "" && strings.TrimSpace(text) == "" {
			saved, err := standards.NewStore().ImportFromURL(r.Context(), name, category, urlStr)
			if err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			writeJSON(w, 200, map[string]any{"ok": true, "pattern": standardsRow(saved), "patterns": standardsListRows()})
			return true
		}
		if name == "" || strings.TrimSpace(text) == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "需要名称与正文（或提供 url）"})
			return true
		}
		saved, err := standards.NewStore().Upsert(standards.Standard{
			Name: name, Category: category, Content: text, Source: source, Enabled: true,
		})
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "pattern": standardsRow(saved), "patterns": standardsListRows()})
		return true
	}
	return false
}

// applyV33SettingsPatch 把 JSON 载荷里出现的字段叠加到当前设置上（部分更新）。
func applyV33SettingsPatch(cur swarm.Settings, payload map[string]any) (swarm.Settings, error) {
	next := cur
	seen := false
	setInt := func(key string, dst *int) error {
		v, ok := payload[key]
		if !ok || v == nil {
			return nil
		}
		f, ok2 := numberFromAny(v)
		if !ok2 {
			return fmt.Errorf("字段 %s 必须是数字", key)
		}
		*dst = int(f)
		seen = true
		return nil
	}
	setFloat := func(key string, dst *float64) error {
		v, ok := payload[key]
		if !ok || v == nil {
			return nil
		}
		f, ok2 := numberFromAny(v)
		if !ok2 {
			return fmt.Errorf("字段 %s 必须是数字", key)
		}
		*dst = f
		seen = true
		return nil
	}
	steps := []func() error{
		func() error { return setInt("context_window", &next.ContextWindow) },
		func() error { return setInt("max_output_tokens", &next.MaxOutputTokens) },
		func() error { return setFloat("compaction_watermark", &next.CompactionWatermark) },
		func() error { return setFloat("retain_ratio", &next.RetainRatio) },
		func() error { return setInt("max_llm_retries", &next.MaxLLMRetries) },
		func() error { return setInt("max_tool_retries", &next.MaxToolRetries) },
		func() error { return setInt("max_agent_steps", &next.MaxAgentSteps) },
		func() error { return setInt("llm_timeout_seconds", &next.LLMTimeoutSeconds) },
		func() error { return setInt("tool_timeout_seconds", &next.ToolTimeoutSeconds) },
		func() error { return setInt("max_subagent_concurrency", &next.MaxSubagentConcurrency) },
		func() error { return setInt("max_tokens_per_turn", &next.MaxTokensPerTurn) },
		func() error { return setFloat("max_cost_usd", &next.MaxCostUSD) },
		func() error { return setFloat("temperature", &next.Temperature) },
	}
	for _, fn := range steps {
		if err := fn(); err != nil {
			return cur, err
		}
	}
	if !seen {
		return cur, fmt.Errorf("没有可更新的字段")
	}
	if err := swarm.ValidateSettings(next); err != nil {
		return cur, err
	}
	return next, nil
}

// numberFromAny 把 JSON 数字/数字字符串转成 float64。
func numberFromAny(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(n), "%g", &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

// attachmentV33Row 把 v4 的附件结构映射成 v3.3 约定的 JSON 形状。
func attachmentV33Row(a attach.Attachment) map[string]any {
	format := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(a.Ext), "."))
	if format == "" {
		format = "other"
	}
	switch format {
	case "md", "txt", "pdf", "docx", "csv", "json":
	default:
		format = "other"
	}
	summary := strings.TrimSpace(a.Summary)
	locator := "未分析，可手动填写"
	if a.Positioning != nil {
		if s := strings.TrimSpace(a.Positioning.Summary); s != "" {
			summary = s
		}
		if len(a.Positioning.UseFor) > 0 {
			locator = "适合用于：" + strings.Join(a.Positioning.UseFor, "、")
			if len(a.Positioning.Locators) > 0 {
				labels := make([]string, 0, len(a.Positioning.Locators))
				for _, l := range a.Positioning.Locators {
					if strings.TrimSpace(l.Label) != "" {
						labels = append(labels, l.Label)
					}
				}
				if len(labels) > 0 {
					locator += "（定位点：" + strings.Join(labels, "、") + "）"
				}
			}
		}
	}
	status := a.Status
	switch status {
	case "ready":
	case "partial":
		status = "ready"
	case "failed":
		status = "failed"
	default:
		status = "parsing"
	}
	return map[string]any{
		"id":         a.ID,
		"name":       a.Name,
		"format":     format,
		"size_bytes": a.Size,
		"char_count": a.Chars,
		"summary":    truncRunes(summary, 120),
		"locator":    truncRunes(locator, 160),
		"tags":       a.Tags,
		"used_by":    a.UsedBy,
		"status":     status,
		"created_at": a.AddedAt,
	}
}

func truncRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// settingsPathHint 只暴露文件名，不泄露工作区绝对路径。
func settingsPathHint() string {
	return "settings.json"
}

// standardsListRows 把写作规范库映射成 v3.3 的 patterns 形状。
func standardsListRows() []map[string]any {
	items := standards.NewStore().List()
	rows := make([]map[string]any, 0, len(items))
	for _, it := range items {
		rows = append(rows, standardsRow(it))
	}
	return rows
}

func standardsRow(it standards.Standard) map[string]any {
	return map[string]any{
		"id":         it.ID,
		"name":       it.Name,
		"category":   it.Category,
		"source":     it.Source,
		"summary":    truncRunes(it.Summary, 100),
		"text":       it.Content,
		"enabled":    it.Enabled,
		"builtin":    it.Builtin,
		"chars":      it.Chars,
		"created_at": it.UpdatedAt,
	}
}

func standardsDelete(id string) (bool, string) {
	return standards.NewStore().Delete(id)
}
