package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/attach"
	"thesisloom/internal/standards"
	"thesisloom/internal/swarm"
)

// v4_handlers.go —— v4 功能：附件库 / 全局超参数 / 写作规范库 / 文档树画布。

func handleV4GET(w http.ResponseWriter, r *http.Request, p string) bool {
	if handleV45GET(w, r, p) {
		return true
	}
	q := r.URL.Query()
	slug := resolveProjectForRequest(r, q.Get("project"))
	switch p {
	case "/api/v4/settings":
		writeJSON(w, 200, map[string]any{"ok": true, "settings": appcfg.Load(), "path": appcfg.Path()})
		return true

	case "/api/v4/attachments":
		items := swarm.DefaultManager.SyncAttachments(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "attachments": items})
		return true

	case "/api/v4/attachments/text":
		// 给前端/外部工具按 id 取正文片段（默认 6000 字，最多 20000 字）
		id := strings.TrimSpace(q.Get("attachment_id"))
		if id == "" {
			id = strings.TrimSpace(q.Get("id"))
		}
		store := attach.NewStore(slug)
		text, ok := store.TextByID(id)
		if !ok {
			writeJSON(w, 200, map[string]any{"ok": false, "message": "附件不存在或没有可抽取正文", "attachment_id": id})
			return true
		}
		maxChars := toInt(q.Get("max_chars"))
		if maxChars <= 0 || maxChars > 20000 {
			maxChars = 6000
		}
		body := attach.Excerpt(text, strings.TrimSpace(q.Get("query")), maxChars)
		if body == "" {
			body = firstRunesAPI(text, maxChars)
		}
		writeJSON(w, 200, map[string]any{
			"ok": true, "attachment_id": id, "chars": len([]rune(text)),
			"content": body, "truncated": len([]rune(text)) > len([]rune(body)),
		})
		return true

	case "/api/v4/standards":
		items := standards.NewStore().List()
		writeJSON(w, 200, map[string]any{"ok": true, "standards": items, "count": len(items)})
		return true

	case "/api/v4/document":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{
			"ok": true, "project": slug, "title": doc.Title,
			"blocks": doc.Blocks, "stats": doc.Stats(),
			"markdown": doc.Markdown(),
		})
		return true
	}
	return false
}

func handleV4POST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if handleV45POST(w, r, p, payload) {
		return true
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	switch p {
	case "/api/v4/settings":
		cur := appcfg.Load()
		raw, _ := payload["settings"]
		if raw != nil {
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &cur); err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "message": "设置 JSON 无效: " + err.Error()})
				return true
			}
		}
		if err := appcfg.Save(cur); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		// 温度等运行时参数立即生效，无需重启
		writeJSON(w, 200, map[string]any{"ok": true, "settings": appcfg.Load()})
		return true

	case "/api/v4/attachments/upload":
		name := strings.TrimSpace(asStr(payload["name"]))
		raw := strings.TrimSpace(asStr(payload["data_base64"]))
		if name == "" || raw == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "缺少文件名或内容"})
			return true
		}
		if i := strings.Index(raw, ","); i >= 0 && strings.HasPrefix(raw, "data:") {
			raw = raw[i+1:]
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "文件内容不是合法 base64"})
			return true
		}
		store := attach.NewStore(slug)
		att, err := store.Add(name, data)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error(), "attachment": att})
			return true
		}
		// 若上传的是 .bib 文件，自动解析并保留原始 cite_key 导入 PaperCards，彻底打通引用核验与导出
		bibImported := 0
		if att.Kind == "bib" {
			if bibText, ok := store.TextByID(att.ID); ok {
				bibImported = swarm.DefaultManager.ImportBibTeXIntoBlackboard(slug, bibText)
			}
		}
		swarm.DefaultManager.SyncAttachments(slug)
		// 异步生成定位描述（不阻塞上传 HTTP 返回，完成后通过 SSE attachment_described 通知前端刷新）
		if att.HasText() && att.Positioning == nil {
			go func(projSlug, attID string, ov swarm.RuntimeOverrides) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				_, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(projSlug, ov)
				_, _ = swarm.DefaultManager.DescribeAttachment(bgCtx, projSlug, attID, baseReq, workerModel)
			}(slug, att.ID, extractRuntimeOverrides(payload))
		}
		if fresh, ok := store.Get(att.ID); ok {
			att = fresh
		}
		if att.Status == "failed" {
			writeJSON(w, 200, map[string]any{"ok": false, "message": att.Error, "attachment": att})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "attachment": att, "bib_imported": bibImported})
		return true

	case "/api/v4/attachments/import-dir":
		dirPath := strings.TrimSpace(asStr(payload["path"]))
		if dirPath == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "请提供本地代码或实验目录路径"})
			return true
		}
		absDir, err := filepath.Abs(dirPath)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "路径无效: " + err.Error()})
			return true
		}
		st, err := os.Stat(absDir)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "无法访问路径: " + err.Error()})
			return true
		}
		store := attach.NewStore(slug)
		imported := make([]attach.Attachment, 0, 16)
		skipped := 0
		importOne := func(fp, rel string) {
			ext := attach.NormalizeExt(fp)
			kind := attach.KindOf(ext)
			if kind == "other" {
				skipped++
				return
			}
			data, err := os.ReadFile(fp)
			if err != nil || len(data) == 0 || len(data) > 5*1024*1024 {
				skipped++
				return
			}
			att, err := store.Add(filepath.ToSlash(rel), data)
			if err == nil && att.Status != "failed" {
				imported = append(imported, att)
				if att.Kind == "bib" {
					if bibText, ok := store.TextByID(att.ID); ok {
						swarm.DefaultManager.ImportBibTeXIntoBlackboard(slug, bibText)
					}
				}
			} else {
				skipped++
			}
		}
		if !st.IsDir() {
			importOne(absDir, filepath.Base(absDir))
		} else {
			skipDirs := map[string]bool{".git": true, "node_modules": true, "__pycache__": true, ".venv": true, "venv": true, "dist": true, "build": true}
			_ = filepath.WalkDir(absDir, func(cur string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return nil
				}
				if d.IsDir() {
					if cur != absDir && skipDirs[strings.ToLower(d.Name())] {
						return filepath.SkipDir
					}
					return nil
				}
				if len(imported) >= 40 {
					return filepath.SkipAll
				}
				rel, _ := filepath.Rel(absDir, cur)
				importOne(cur, rel)
				return nil
			})
		}
		swarm.DefaultManager.SyncAttachments(slug)
		writeJSON(w, 200, map[string]any{
			"ok":       true,
			"root":     absDir,
			"imported": len(imported),
			"skipped":  skipped,
			"items":    imported,
		})
		return true

	case "/api/v4/attachments/describe":
		id := strings.TrimSpace(asStr(payload["attachment_id"]))
		_, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, swarm.RuntimeOverrides{})
		att, err := swarm.DefaultManager.DescribeAttachment(r.Context(), slug, id, baseReq, workerModel)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error(), "attachment": att})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "attachment": att})
		return true

	case "/api/v4/attachments/delete":
		id := strings.TrimSpace(asStr(payload["attachment_id"]))
		ok := attach.NewStore(slug).Delete(id)
		swarm.DefaultManager.SyncAttachments(slug)
		writeJSON(w, 200, map[string]any{"ok": ok, "deleted": ok, "attachment_id": id})
		return true

	case "/api/v4/attachments/update":
		// 人工编辑附件的 summary / tags / 定位点 / 用途（模型生成后可以手改）
		id := strings.TrimSpace(asStr(payload["attachment_id"]))
		store := attach.NewStore(slug)
		a, ok := store.Get(id)
		if !ok {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "附件不存在: " + id})
			return true
		}
		if v, has := payload["summary"]; has {
			a.Summary = strings.TrimSpace(asStr(v))
		}
		if v, has := payload["tags"]; has {
			a.Tags = toStrList(v)
		}
		// 定位描述：locators / use_for 改的是 Positioning 的子字段
		pos := a.Positioning
		if pos == nil {
			pos = &attach.Positioning{Kind: "other", Confidence: 0.5}
		}
		if v, has := payload["locator_summary"]; has {
			pos.Summary = strings.TrimSpace(asStr(v))
		}
		if v, has := payload["use_for"]; has {
			pos.UseFor = toStrList(v)
		}
		if v, has := payload["locators"]; has {
			pos.Locators = parseLocators(v)
		}
		a.Positioning = pos
		if err := store.Update(a); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		swarm.DefaultManager.SyncAttachments(slug)
		if fresh, ok2 := store.Get(id); ok2 {
			a = fresh
		}
		writeJSON(w, 200, map[string]any{"ok": true, "attachment": a})
		return true

	case "/api/v4/attachments/active":
		var ids []string
		if raw, ok := payload["attachment_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 {
					ids = append(ids, s)
				}
			}
		}
		active := swarm.DefaultManager.SetActiveAttachments(slug, ids)
		writeJSON(w, 200, map[string]any{"ok": true, "active": active})
		return true

	case "/api/v4/standards/save":
		st := standards.Standard{
			ID:       strings.TrimSpace(asStr(payload["id"])),
			Name:     asStr(payload["name"]),
			Category: strings.TrimSpace(asStr(payload["category"])),
			Content:  asStr(payload["content"]),
			Enabled:  true,
			Source:   "manual",
		}
		if v, ok := payload["enabled"].(bool); ok {
			st.Enabled = v
		}
		saved, err := standards.NewStore().Upsert(st)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "standard": saved, "standards": standards.NewStore().List()})
		return true

	case "/api/v4/standards/toggle":
		id := strings.TrimSpace(asStr(payload["id"]))
		enabled, _ := payload["enabled"].(bool)
		ok := standards.NewStore().Toggle(id, enabled)
		writeJSON(w, 200, map[string]any{"ok": ok, "standards": standards.NewStore().List()})
		return true

	case "/api/v4/standards/delete":
		id := strings.TrimSpace(asStr(payload["id"]))
		ok, msg := standards.NewStore().Delete(id)
		writeJSON(w, 200, map[string]any{"ok": ok, "message": msg, "standards": standards.NewStore().List()})
		return true

	case "/api/v4/standards/import":
		name := strings.TrimSpace(asStr(payload["name"]))
		content := asStr(payload["content"])
		// 支持 {"url":"https://..."}：由后端拉取纯文本/HTML 后导入
		if urlStr := strings.TrimSpace(asStr(payload["url"])); urlStr != "" && strings.TrimSpace(content) == "" {
			saved, err := standards.NewStore().ImportFromURL(r.Context(), name, strings.TrimSpace(asStr(payload["category"])), urlStr)
			if err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			writeJSON(w, 200, map[string]any{"ok": true, "standard": saved, "standards": standards.NewStore().List()})
			return true
		}
		if name == "" || strings.TrimSpace(content) == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "需要名称与内容"})
			return true
		}
		saved, err := standards.NewStore().Upsert(standards.Standard{
			Name: name, Category: firstStr(strings.TrimSpace(asStr(payload["category"])), "writing"),
			Content: content, Source: "import", Enabled: true,
		})
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "standard": saved, "standards": standards.NewStore().List()})
		return true

	case "/api/v4/document/block":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		blockID := strings.TrimSpace(asStr(payload["block_id"]))
		if !doc.ApplyBlock(blockID, asStr(payload["content"])) {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "block 不存在: " + blockID})
			return true
		}
		if err := swarm.DefaultManager.SaveDocument(slug, doc, true); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "blocks": doc.Blocks, "stats": doc.Stats()})
		return true

	case "/api/v4/document/insert":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		after := strings.TrimSpace(asStr(payload["after_block_id"]))
		level := toInt(payload["level"])
		if level < 2 {
			level = 2
		}
		newID, ok := doc.InsertHeading(after, asStr(payload["title"]), level)
		if !ok {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "after_block_id 不存在"})
			return true
		}
		if err := swarm.DefaultManager.SaveDocument(slug, doc, true); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "block_id": newID, "blocks": doc.Blocks, "stats": doc.Stats()})
		return true

	case "/api/v4/document/section":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		secID := strings.TrimSpace(asStr(payload["section_id"]))
		content := asStr(payload["content"])
		title := strings.TrimSpace(asStr(payload["title"]))
		found := false
		for i := range doc.Blocks {
			if doc.Blocks[i].Level == 1 && doc.Blocks[i].SectionID == secID {
				if title != "" {
					doc.Blocks[i].Title = title
				}
				found = true
				break
			}
		}
		if !found {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "章节不存在: " + secID})
			return true
		}
		// 用新正文替换该章节下的全部非标题块
		rebuilt := doc.WithSectionContent(secID, content)
		if rebuilt == nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": "重建章节失败"})
			return true
		}
		if err := swarm.DefaultManager.SaveDocument(slug, rebuilt, true); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "blocks": rebuilt.Blocks, "stats": rebuilt.Stats()})
		return true

	case "/api/v4/document/section/add":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		id := doc.AddSection(firstStr(strings.TrimSpace(asStr(payload["title"])), "新章节"))
		if err := swarm.DefaultManager.SaveDocument(slug, doc, true); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "section_id": id, "blocks": doc.Blocks, "stats": doc.Stats()})
		return true

	case "/api/v4/document/delete":
		doc, err := swarm.DefaultManager.LoadDocument(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		blockID := strings.TrimSpace(asStr(payload["block_id"]))
		if !doc.RemoveBlock(blockID) {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "块不存在或不允许删除章节标题"})
			return true
		}
		if err := swarm.DefaultManager.SaveDocument(slug, doc, true); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "blocks": doc.Blocks, "stats": doc.Stats()})
		return true

	case "/api/v4/document/structure":
		_, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, swarm.RuntimeOverrides{})
		specs, err := swarm.DefaultManager.ProposeStructure(r.Context(), slug, baseReq, workerModel)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		apply, _ := payload["apply"].(bool)
		if apply {
			swarm.DefaultManager.ApplyStructure(slug, specs)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "sections": specs, "applied": apply})
		return true

	case "/api/v4/document/write":
		goal := strings.TrimSpace(asStr(payload["goal"]))
		if goal == "" {
			goal = "根据当前材料把还没写的部分补成完整初稿"
		}
		var targets, ids []string
		if raw, ok := payload["targets"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 {
					targets = append(targets, s)
				}
			}
		}
		if raw, ok := payload["attachment_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 {
					ids = append(ids, s)
				}
			}
		}
		_, workerModel, baseReq, effProf := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
		swarm.DefaultManager.StartAsyncAction(slug, "write_document", map[string]any{
			"goal": goal, "targets": targets, "attachment_ids": ids,
		}, extractRuntimeOverrides(payload))
		_ = workerModel
		_ = baseReq
		_ = effProf
		writeJSON(w, 200, map[string]any{"ok": true, "started": true})
		return true
	}
	return false
}

// documentPayload 供 workspace 一次性返回画布需要的结构。
func documentPayload(slug string) map[string]any {
	doc, err := swarm.DefaultManager.LoadDocument(slug)
	if err != nil || doc == nil {
		return map[string]any{"blocks": []any{}, "stats": map[string]any{}}
	}
	return map[string]any{
		"title": doc.Title, "blocks": doc.Blocks, "stats": doc.Stats(),
	}
}

func fmtAttachmentCount(n int) string { return fmt.Sprintf("%d 个附件", n) }

// standardsMetaRows 只返回规范元信息（不含正文），避免 workspace 负载过大。
func standardsMetaRows() []map[string]any {
	items := standards.NewStore().List()
	rows := make([]map[string]any, 0, len(items))
	for _, it := range items {
		rows = append(rows, map[string]any{
			"id": it.ID, "name": it.Name, "category": it.Category,
			"enabled": it.Enabled, "builtin": it.Builtin, "chars": it.Chars,
			"summary": it.Summary, "source": it.Source, "updated_at": it.UpdatedAt,
		})
	}
	return rows
}

// firstRunesAPI 截断字符串到 n 个字符（用于附件正文预览）。
func firstRunesAPI(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// parseLocators 解析前端传来的定位点数组：
// 既支持 [{"kind","label","range","quote"}]，也支持 ["Table 3", "§4.2"] 这种简写。
func parseLocators(v any) []attach.Locator {
	out := []attach.Locator{}
	raw, ok := v.([]any)
	if !ok {
		return out
	}
	for _, it := range raw {
		switch item := it.(type) {
		case string:
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, attach.Locator{Kind: "custom", Label: s})
			}
		case map[string]any:
			loc := attach.Locator{
				Kind:  strings.TrimSpace(asStr(item["kind"])),
				Label: strings.TrimSpace(asStr(item["label"])),
				Range: strings.TrimSpace(asStr(item["range"])),
				Quote: strings.TrimSpace(asStr(item["quote"])),
			}
			if loc.Kind == "" {
				loc.Kind = "custom"
			}
			if loc.Label == "" && loc.Quote == "" {
				continue
			}
			out = append(out, loc)
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}
