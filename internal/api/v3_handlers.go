package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/auth"
	"thesisloom/internal/httpclient"
	"thesisloom/internal/llm"
	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
	"thesisloom/internal/publish"
	"thesisloom/internal/research"
	"thesisloom/internal/swarm"
)

func resolveStudioProject(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = paths.GetActiveProjectName()
	}
	return paths.SafeProjectName(s)
}

func handleV3GET(w http.ResponseWriter, r *http.Request, p string) bool {
	if handleV33GET(w, r, p) {
		return true
	}
	q := r.URL.Query()
	slug := resolveProjectForRequest(r, q.Get("project"))

	switch p {
	case "/api/v3/stream":
		swarm.DefaultManager.Events.ServeSSE(w, r, slug)
		return true

	case "/api/v3/workspace":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		gp := profile.LoadGlobal()
		eff := profile.Merge(gp, bb.ProfileOverride)
		swarm.RefreshContextDisplay(bb, slug)
		inputsCfg := readProjectRuntimeInputsMap(slug)
		if auth.IsPublicMode() {
			inputsCfg = map[string]any{}
		} else {
			// 本地模式下新建项目自动继承全局激活的 model_profiles.json 配置，避免新项目误显示「模型未就绪」
			if strings.TrimSpace(asStr(inputsCfg["base_url"])) == "" || strings.TrimSpace(asStr(inputsCfg["model_api_key"])) == "" {
				activeID, profs := swarm.DefaultManager.ListModelProfiles()
				var chosen *swarm.ModelProfile
				for i := range profs {
					if profs[i].ID == activeID {
						chosen = &profs[i]
						break
					}
				}
				if chosen == nil && len(profs) > 0 {
					chosen = &profs[0]
				}
				if chosen != nil {
					if strings.TrimSpace(asStr(inputsCfg["base_url"])) == "" {
						inputsCfg["base_url"] = chosen.BaseURL
					}
					if strings.TrimSpace(asStr(inputsCfg["model_api_key"])) == "" {
						inputsCfg["model_api_key"] = chosen.APIKey
					}
					if strings.TrimSpace(asStr(inputsCfg["model_provider"])) == "" {
						inputsCfg["model_provider"] = "base_url"
					}
					if strings.TrimSpace(asStr(inputsCfg["model"])) == "" && chosen.LeadModel != "" {
						inputsCfg["model"] = chosen.LeadModel
					}
					if strings.TrimSpace(asStr(inputsCfg["worker_model"])) == "" && chosen.WorkerModel != "" {
						inputsCfg["worker_model"] = chosen.WorkerModel
					}
					if strings.TrimSpace(asStr(inputsCfg["reviewer_model"])) == "" && chosen.ReviewerModel != "" {
						inputsCfg["reviewer_model"] = chosen.ReviewerModel
					}
				}
			}
		}
		user := auth.UsernameFromRequest(r)
		origin := projectOrigin(slug)
		readonly := auth.IsPublicMode() && origin == "demo"
		// These are internal prompt-assembly artifacts, never rendered by the
		// client. Sending them made every workspace poll much larger and leaked
		// the full system prompt to every browser.
		bb.PromptLog = nil
		bb.PromptCommit = nil
		writeJSON(w, 200, map[string]any{
			"ok":                true,
			"project":           auth.DisplaySlug(user, slug),
			"project_origin":    origin,
			"readonly":          readonly,
			"projects":          listProjectSummariesFor(r),
			"running":           swarm.DefaultManager.IsRunning(slug),
			"blackboard":        bb,
			"global_profile":    gp,
			"effective_profile": eff,
			"inputs_config":     inputsCfg,
			"long_term_memory":  swarm.DefaultManager.ListMemoryRules(),
			"trace_id":          bb.TraceID,
			"attachments":       swarm.DefaultManager.SyncAttachments(slug),
			"document":          documentPayload(slug),
			"settings":          appcfg.Load(),
			"standards_meta":    standardsMetaRows(),
			"pdf_available":     publish.HasHeadlessBrowser(),
		})
		return true

	case "/api/v3/memory":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		episodic := bb.EpisodicMemory
		if episodic == nil {
			episodic = []swarm.EpisodicEntry{}
		}
		writeJSON(w, 200, map[string]any{
			"ok":         true,
			"project":    slug,
			"rules":      swarm.DefaultManager.ListMemoryRules(),
			"episodic":   episodic,
			"categories": []string{"programmatic_preference", "semantic_preference", "pitfall_rule"},
		})
		return true

	case "/api/v3/context":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		ledger := map[string]any{}
		if bb.ConstraintLedger != nil {
			ledger = bb.ConstraintLedger.ToMap()
		}
		handles := bb.SectionHandles
		if handles == nil {
			handles = []map[string]any{}
		}
		writeJSON(w, 200, map[string]any{
			"ok":      true,
			"project": slug,
			"context": bb.ContextState,
			"harness": bb.HarnessStats,
			"ledger":  ledger,
			"handles": handles,
		})
		return true

	case "/api/v3/traces":
		lim := toInt(q.Get("limit"))
		if lim <= 0 {
			lim = 200
		}
		writeJSON(w, 200, buildTracesPayloadV3(slug, strings.TrimSpace(q.Get("trace_id")), lim))
		return true

	case "/api/v3/model-routing":
		// 模型路由面板：路由值 + 连接信息（密钥只给掩码）+ 按模型/角色的用量账本
		inputs := readProjectRuntimeInputsMap(slug)
		routing := swarm.DefaultManager.EffectiveModelRouting(slug, swarm.RuntimeOverrides{})
		apiKey := asStr(inputs["model_api_key"])
		if auth.IsPublicMode() {
			apiKey = ""
		}
		writeJSON(w, 200, map[string]any{
			"ok":      true,
			"project": slug,
			"routing": routing,
			"provider": map[string]any{
				"model_provider": asStr(inputs["model_provider"]),
				"base_url":       asStr(inputs["base_url"]),
				"has_key":        strings.TrimSpace(apiKey) != "",
				"api_key_masked": maskAPIKey(apiKey),
			},
			"usage": modelUsageRows(slug),
		})
		return true

	case "/api/v3/models":
		// 拉取可用模型列表；失败也返回 200 + ok:false + message，方便前端直接展示错误
		if strings.TrimSpace(q.Get("api_key")) != "" {
			writeJSON(w, 400, map[string]any{
				"ok": false, "models": []string{}, "code": "API_KEY_IN_QUERY",
				"message": "请勿在 URL 中传递 API Key，请改用 POST /api/v3/models 的 JSON 请求体",
			})
			return true
		}
		inputs := readProjectRuntimeInputsMap(slug)
		baseURL := firstStr(strings.TrimSpace(q.Get("base_url")), asStr(inputs["base_url"]))
		refresh := strings.TrimSpace(q.Get("refresh")) == "1" || strings.EqualFold(strings.TrimSpace(q.Get("refresh")), "true")
		writeJSON(w, 200, fetchModelListPayload(r, slug, baseURL, "", refresh))
		return true

	case "/api/v3/model-profiles":
		// 多套 API 配置列表：密钥只回显掩码
		activeID, profiles := swarm.DefaultManager.ListModelProfiles()
		writeJSON(w, 200, map[string]any{
			"ok":        true,
			"active_id": activeID,
			"profiles":  modelProfileRows(profiles),
		})
		return true

	case "/api/v3/export/download":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		format := strings.ToLower(strings.TrimSpace(q.Get("format")))
		tmpl := strings.TrimSpace(q.Get("template"))
		secs := make([]publish.ExportSection, 0, len(bb.Sections))
		for _, s := range bb.Sections {
			secs = append(secs, publish.ExportSection{ID: s.ID, Title: s.Title, Order: s.Order, Content: s.Content})
		}
		switch format {
		case "bib":
			sendDownload(w, slug+".bib", "application/x-bibtex; charset=utf-8", []byte(publish.ExportBibTeX(bb.PaperCards)))
		case "tex":
			sendDownload(w, slug+".tex", "application/x-tex; charset=utf-8", []byte(publish.ExportLaTeX(bb.Title, tmpl, secs, bb.PaperCards)))
		case "pdf":
			tplID := strings.TrimSpace(tmpl)
			if tplID == "" {
				tplID = strings.TrimSpace(bb.Metadata.SelectedTemplateID)
			}
			templates := publish.ListVenueTemplates(projectDirAPI(slug))
			chosen := templates[0]
			for _, t := range templates {
				if t.ID == tplID {
					chosen = t
					break
				}
			}
			data, err := publish.ExportTemplatePDF(chosen, bb.Title, bb.Metadata, secs, bb.PaperCards, paths.WorkspaceRoot())
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			sendDownload(w, slug+".pdf", "application/pdf", data)
		case "ieee_html":
			docHTML := publish.ExportIEEEHTML(bb.Title, secs, bb.PaperCards, paths.WorkspaceRoot())
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(docHTML))
		case "docx":
			data, err := publish.ExportDOCX(bb.Title, secs, bb.PaperCards)
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			sendDownload(w, slug+".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data)
		case "rebuttal":
			reb := "# Rebuttal Letter\n\n(No review round generated yet.)\n"
			if n := len(bb.ReviewRounds); n > 0 {
				reb = bb.ReviewRounds[n-1].RebuttalLetter
			}
			sendDownload(w, slug+"_rebuttal.md", "text/markdown; charset=utf-8", []byte(reb))
		default:
			sendDownload(w, slug+".md", "text/markdown; charset=utf-8", []byte(publish.ExportMarkdown(bb.Title, secs, bb.Figures, bb.PaperCards)))
		}
		return true
	}
	return false
}

func sendDownload(w http.ResponseWriter, filename, mimeType string, data []byte) {
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func readProjectRuntimeInputsMap(slug string) map[string]any {
	p := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug), "inputs", "inputs.json")
	// paths.ReadFileText 会剥离 UTF-8 BOM，避免 Windows 编辑器写入 BOM 后解析失败
	txt, err := paths.ReadFileText(p)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(txt), &m)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// fetchModelListPayload is shared by the legacy GET endpoint and the
// body-based POST endpoint. A key in the URL is never accepted; in public
// mode the key must come from the request body (browser localStorage), while
// local/self-hosted mode may still fall back to the project's saved key.
func fetchModelListPayload(r *http.Request, slug, baseURL, apiKey string, refresh bool) map[string]any {
	baseURL = strings.TrimSpace(baseURL)
	if llm.IsForbiddenBaseURL(baseURL) {
		return map[string]any{
			"ok": false, "models": []string{},
			"message": "已移除内置测试代理，请填写真实的 OpenAI 兼容端点（如 " + llm.DefaultOpenAICompatBaseURL + "）",
		}
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || strings.Contains(apiKey, "...") {
		if !auth.IsPublicMode() {
			apiKey = strings.TrimSpace(asStr(readProjectRuntimeInputsMap(slug)["model_api_key"]))
		} else {
			apiKey = ""
		}
	}
	res := httpclient.FetchOpenAIModelsWithCache(r.Context(), baseURL, apiKey, refresh)
	models := []string{}
	if raw, ok := res["models"].([]string); ok && raw != nil {
		models = raw
	}
	okFlag, _ := res["ok"].(bool)
	cachedFlag, _ := res["cached"].(bool)
	return map[string]any{
		"ok":      okFlag,
		"models":  models,
		"cached":  cachedFlag,
		"message": asStr(res["message"]),
	}
}

func extractRuntimeOverrides(payload map[string]any) swarm.RuntimeOverrides {
	raw, _ := payload["runtime"].(map[string]any)
	if raw == nil {
		raw = payload
	}
	ov := swarm.RuntimeOverrides{
		Provider:      asStr(raw["model_provider"]),
		BaseURL:       asStr(raw["base_url"]),
		APIKey:        asStr(raw["model_api_key"]),
		Model:         asStr(raw["model"]),
		WorkerModel:   asStr(raw["worker_model"]),
		ReviewerModel: asStr(raw["reviewer_model"]),
		FastModel:     asStr(raw["fast_model"]),
		EmbedModel:    asStr(raw["embed_model"]),
		RerankModel:   asStr(raw["rerank_model"]),
		ThinkingDepth: firstStr(asStr(raw["thinking_depth"]), asStr(payload["thinking_depth"])),
	}
	if mp := payload["meeting_participants"]; mp != nil {
		if b, err := json.Marshal(mp); err == nil {
			var list []swarm.MeetingParticipant
			if json.Unmarshal(b, &list) == nil {
				ov.MeetingParticipants = list
			}
		}
	}
	return ov
}

func handleV3POST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if handleV33POST(w, r, p, payload) {
		return true
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	ov := extractRuntimeOverrides(payload)

	switch p {
	case "/api/v3/models":
		// Key 只允许走 JSON body，避免进入 URL、代理日志或浏览器历史。
		inputs := readProjectRuntimeInputsMap(slug)
		baseURL := firstStr(strings.TrimSpace(asStr(payload["base_url"])), asStr(inputs["base_url"]))
		refresh := asBool(payload["refresh"]) || strings.TrimSpace(asStr(payload["refresh"])) == "1" ||
			strings.EqualFold(strings.TrimSpace(asStr(payload["refresh"])), "true")
		writeJSON(w, 200, fetchModelListPayload(r, slug, baseURL, asStr(payload["api_key"]), refresh))
		return true

	case "/api/v3/chat":
		msg := strings.TrimSpace(asStr(payload["message"]))
		if msg == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "消息不能为空"})
			return true
		}
		// 运行中：按三档插话语义入队（steer 下一步生效 / queue 下一轮 / interrupt 立即打断）
		if swarm.DefaultManager.IsRunning(slug) {
			mode := strings.TrimSpace(asStr(payload["mode"]))
			if strings.EqualFold(mode, swarm.InboxInterrupt) {
				inboxMsg, err := swarm.DefaultManager.InterruptAndEnqueue(slug, msg)
				if err != nil {
					writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
					return true
				}
				writeJSON(w, 200, map[string]any{
					"ok": true, "project": slug, "started": false, "queued": true,
					"mode": swarm.InboxInterrupt, "inbox_message": inboxMsg,
				})
				return true
			}
			inboxMsg, err := swarm.DefaultManager.EnqueueMessage(slug, msg, mode)
			if err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			writeJSON(w, 200, map[string]any{
				"ok": true, "project": slug, "started": false, "queued": true,
				"mode": inboxMsg.Mode, "inbox_message": inboxMsg,
			})
			return true
		}
		swarm.DefaultManager.StartAsyncChat(slug, msg, ov)
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "started": true})
		return true

	case "/api/v3/chat/clear":
		bb, err := swarm.DefaultManager.ClearChat(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "blackboard": bb})
		return true

	case "/api/v3/chat/retry":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		hasUser := false
		for _, msg := range bb.ChatHistory {
			if msg.Role == "user" {
				hasUser = true
				break
			}
		}
		if !hasUser {
			writeJSON(w, 200, map[string]any{"ok": true, "retried": false, "message": "没有可重试的轮次"})
			return true
		}
		swarm.DefaultManager.StartAsyncRetry(slug, ov)
		writeJSON(w, 200, map[string]any{"ok": true, "retried": true, "project": slug})
		return true

	case "/api/v3/run/cancel":
		cancelled := swarm.DefaultManager.CancelRun(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "cancelled": cancelled})
		return true

	case "/api/v3/mode":
		mode := swarm.NormalizePaperMode(asStr(payload["mode"]))
		bb, err := swarm.DefaultManager.WithBlackboard(slug, func(cur *swarm.Blackboard) error {
			cur.Mode = mode
			return nil
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "mode": mode, "blackboard": bb})
		return true

	case "/api/v3/profile":
		scope := strings.ToLower(strings.TrimSpace(asStr(payload["scope"])))
		rawProf, _ := json.Marshal(payload["profile"])
		var prof profile.WritingProfile
		if err := json.Unmarshal(rawProf, &prof); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "无效的写作配置 JSON"})
			return true
		}
		if scope == "project" {
			_, err := swarm.DefaultManager.WithBlackboard(slug, func(cur *swarm.Blackboard) error {
				cur.ProfileOverride = prof
				return nil
			})
			if err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
		} else {
			if err := profile.SaveGlobal(prof); err != nil {
				writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "global_profile": profile.LoadGlobal()})
		return true
	}
	return handleV3POSTMore(w, r, slug, p, payload, ov)
}

func handleV3POSTMore(w http.ResponseWriter, r *http.Request, slug, p string, payload map[string]any, ov swarm.RuntimeOverrides) bool {
	switch p {
	case "/api/v3/model-routing":
		if auth.IsPublicMode() {
			writeJSON(w, 403, map[string]any{"ok": false, "code": "LOCAL_ONLY", "message": "公网模式不保存模型配置，请在当前浏览器中配置并携带 API Key。"})
			return true
		}
		// 写入项目 inputs.json（保留其它键，密钥为空表示不覆盖）并同步全局写作配置
		inputs := readProjectRuntimeInputsMap(slug)
		provider := strings.TrimSpace(asStr(payload["model_provider"]))
		baseURL := strings.TrimSpace(asStr(payload["base_url"]))
		apiKey := strings.TrimSpace(asStr(payload["model_api_key"]))
		leadModel := strings.TrimSpace(asStr(payload["lead_model"]))
		workerModel := strings.TrimSpace(asStr(payload["worker_model"]))
		reviewerModel := strings.TrimSpace(asStr(payload["reviewer_model"]))
		fastModel := strings.TrimSpace(asStr(payload["fast_model"]))
		// 只允许 DeepSeek 官方或 OpenAI 兼容端点；历史 provider 值 base_url 按 openai_compat 处理
		if provider != "" || baseURL != "" {
			prov := provider
			if prov == "" {
				prov = llm.ProviderOpenAICompat
			}
			// 只回传 provider 时沿用项目里已保存的 base_url，避免「只改模型名」的保存被误判为空值
			targetBase := baseURL
			if targetBase == "" {
				targetBase = strings.TrimSpace(asStr(inputs["base_url"]))
			}
			normalized, err := llm.NormalizeBaseURL(prov, targetBase)
			if err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			inputs["model_provider"] = "base_url"
			inputs["base_url"] = normalized
		}
		// 空密钥不覆盖原值：前端只会拿到掩码，回写空值时必须保留真实密钥
		if apiKey != "" {
			inputs["model_api_key"] = apiKey
		}
		if leadModel != "" {
			inputs["lead_model"] = leadModel
			inputs["model"] = leadModel
		}
		if workerModel != "" {
			inputs["worker_model"] = workerModel
		}
		if _, hasRev := payload["reviewer_model"]; hasRev {
			inputs["reviewer_model"] = reviewerModel
		}
		if fastModel != "" {
			inputs["fast_model"] = fastModel
		}
		if err := swarm.WriteProjectInputsConfig(slug, inputs); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		gp := profile.LoadGlobal()
		if leadModel != "" {
			gp.ModelRouting.LeadModel = leadModel
		}
		if workerModel != "" {
			gp.ModelRouting.WorkerModel = workerModel
		}
		if _, hasRev := payload["reviewer_model"]; hasRev {
			gp.ModelRouting.ReviewerModel = reviewerModel
		}
		if fastModel != "" {
			gp.ModelRouting.FastModel = fastModel
		}
		if err := profile.SaveGlobal(gp); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		routing := swarm.DefaultManager.EffectiveModelRouting(slug, swarm.RuntimeOverrides{})
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "routing": routing})
		return true

	case "/api/v3/model-profiles":
		saved, err := swarm.DefaultManager.UpsertModelProfile(swarm.ModelProfile{
			ID:            strings.TrimSpace(asStr(payload["id"])),
			Name:          strings.TrimSpace(asStr(payload["name"])),
			Provider:      strings.TrimSpace(asStr(payload["provider"])),
			BaseURL:       strings.TrimSpace(asStr(payload["base_url"])),
			APIKey:        strings.TrimSpace(asStr(payload["api_key"])),
			LeadModel:     strings.TrimSpace(asStr(payload["lead_model"])),
			WorkerModel:   strings.TrimSpace(asStr(payload["worker_model"])),
			ReviewerModel: strings.TrimSpace(asStr(payload["reviewer_model"])),
			FastModel:     strings.TrimSpace(asStr(payload["fast_model"])),
		})
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		activeID, profiles := swarm.DefaultManager.ListModelProfiles()
		writeJSON(w, 200, map[string]any{
			"ok":        true,
			"active_id": activeID,
			"profile":   modelProfileRow(saved),
			"profiles":  modelProfileRows(profiles),
		})
		return true

	case "/api/v3/model-profiles/delete":
		id := strings.TrimSpace(asStr(payload["id"]))
		if id == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "id 不能为空"})
			return true
		}
		deleted := swarm.DefaultManager.DeleteModelProfile(id)
		activeID, profiles := swarm.DefaultManager.ListModelProfiles()
		writeJSON(w, 200, map[string]any{
			"ok":        true,
			"deleted":   deleted,
			"active_id": activeID,
			"profiles":  modelProfileRows(profiles),
		})
		return true

	case "/api/v3/model-profiles/activate":
		id := strings.TrimSpace(asStr(payload["id"]))
		if id == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "id 不能为空"})
			return true
		}
		routing, err := swarm.DefaultManager.ActivateModelProfile(slug, id)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{
			"ok":        true,
			"active_id": id,
			"project":   slug,
			"routing":   routing,
		})
		return true

	case "/api/v3/materials":
		title := strings.TrimSpace(asStr(payload["title"]))
		rawMat := asStr(payload["raw_materials"])
		bb, err := swarm.DefaultManager.WithBlackboard(slug, func(cur *swarm.Blackboard) error {
			if title != "" {
				cur.Title = title
			}
			cur.RawMaterials = rawMat
			return nil
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		_, _ = swarm.DefaultManager.RunAuditWorker(slug)
		bb, _ = swarm.LoadBlackboard(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "blackboard": bb})
		return true

	case "/api/v3/section/save":
		secID := strings.TrimSpace(asStr(payload["section_id"]))
		title := strings.TrimSpace(asStr(payload["title"]))
		content := asStr(payload["content"])
		bb, err := swarm.DefaultManager.WithBlackboard(slug, func(cur *swarm.Blackboard) error {
			found := false
			for i := range cur.Sections {
				if cur.Sections[i].ID == secID {
					if title != "" {
						cur.Sections[i].Title = title
					}
					cur.Sections[i].Content = content
					if strings.TrimSpace(content) != "" && cur.Sections[i].Status == "empty" {
						cur.Sections[i].Status = "drafted"
					}
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("section %q not found", secID)
			}
			return nil
		})
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		_, _ = swarm.DefaultManager.RunAuditWorker(slug)
		bb, _ = swarm.LoadBlackboard(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "blackboard": bb})
		return true

	case "/api/v3/section/copilot":
		secID := strings.TrimSpace(asStr(payload["section_id"]))
		quote := asStr(payload["selected_quote"])
		inst := strings.TrimSpace(asStr(payload["instruction"]))
		revID := strings.TrimSpace(asStr(payload["review_comment_id"]))
		reb := asStr(payload["rebuttal_reply"])
		if inst == "" {
			inst = "Polish academic clarity while preserving every number verbatim."
		}
		var attIDs []string
		if raw, ok := payload["attachment_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					attIDs = append(attIDs, strings.TrimSpace(s))
				}
			}
		}
		// 局部补丁是执行型任务：用 executor（worker）模型，而不是 planner 模型
		_, workerModel, baseReq, effProf := swarm.DefaultManager.ResolveModelRoles(slug, ov)
		patch, err := swarm.DefaultManager.RunSurgicalPatchWorker(r.Context(), slug, secID, quote, inst, revID, reb, attIDs, effProf, baseReq, workerModel)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		bb, _ := swarm.LoadBlackboard(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "patch": patch, "blackboard": bb})
		return true

	case "/api/v3/patch/decide":
		patchID := strings.TrimSpace(asStr(payload["patch_id"]))
		decision := strings.TrimSpace(asStr(payload["decision"]))
		bb, err := swarm.DefaultManager.DecidePatch(slug, patchID, decision)
		if err != nil {
			status := 400
			if strings.Contains(err.Error(), "patch stale") || strings.Contains(err.Error(), "补丁已过期") {
				status = 409
			}
			writeJSON(w, status, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "blackboard": bb})
		return true

	case "/api/v3/action":
		act := strings.TrimSpace(asStr(payload["action"]))
		params, _ := payload["params"].(map[string]any)
		swarm.DefaultManager.StartAsyncAction(slug, act, params, ov)
		writeJSON(w, 200, map[string]any{"ok": true, "started": true, "action": act})
		return true

	case "/api/v3/paper/add":
		title := strings.TrimSpace(asStr(payload["title"]))
		authors := strings.TrimSpace(asStr(payload["authors"]))
		abs := strings.TrimSpace(asStr(payload["abstract"]))
		urlStr := strings.TrimSpace(asStr(payload["url"]))
		customKey := strings.TrimSpace(asStr(payload["cite_key"]))
		yr := toInt(payload["year"])
		if title == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "title 不能为空"})
			return true
		}
		ck := customKey
		if ck == "" {
			ck = research.MakeCiteKey(authors, yr, title)
		}
		card := research.PaperCard{
			CiteKey:     ck,
			Title:       title,
			Authors:     authors,
			Year:        yr,
			URL:         urlStr,
			Abstract:    abs,
			KeyFindings: abs,
			Source:      "local",
		}
		card.BibTeX = research.BuildBibTeX(card)
		bb, err := swarm.DefaultManager.WithBlackboard(slug, func(cur *swarm.Blackboard) error {
			cur.PaperCards = append([]research.PaperCard{card}, cur.PaperCards...)
			return nil
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "card": card, "blackboard": bb})
		return true

	case "/api/v3/memory/rule":
		ruleText := strings.TrimSpace(asStr(payload["rule_text"]))
		if len([]rune(ruleText)) < 4 {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "规则过短（至少 4 个字）"})
			return true
		}
		category := strings.TrimSpace(asStr(payload["category"]))
		if category == "" {
			category = "semantic_preference"
		}
		topicKey := strings.TrimSpace(asStr(payload["topic_key"]))
		confirmed := true
		if v, ok := payload["confirmed"].(bool); ok {
			confirmed = v
		}
		res := swarm.DefaultManager.SaveMemoryRule(ruleText, category, topicKey, slug, confirmed)
		code := 200
		if ok, _ := res["ok"].(bool); !ok {
			code = 400
		}
		writeJSON(w, code, res)
		return true

	case "/api/v3/memory/delete":
		ruleID := strings.TrimSpace(asStr(payload["rule_id"]))
		if ruleID == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "rule_id 不能为空"})
			return true
		}
		removed := swarm.DefaultManager.DeleteMemoryRule(ruleID)
		writeJSON(w, 200, map[string]any{"ok": removed, "removed": removed, "rule_id": ruleID})
		return true

	case "/api/v3/citations/verify":
		reports := swarm.DefaultManager.VerifyAllCitations(slug)
		bb, _ := swarm.LoadBlackboard(slug)
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "reports": reports, "blackboard": bb})
		return true
	}
	return false
}

// listProjectSummaries 返回带元信息的项目列表，供左栏项目列表渲染。
func listProjectSummaries() []map[string]any {
	return listProjectSummariesFor(nil)
}

func listProjectSummariesFor(r *http.Request) []map[string]any {
	names := paths.ListProjects()
	pub := auth.IsPublicMode()
	user := ""
	if r != nil {
		user = auth.UsernameFromRequest(r)
	}
	prefix := ""
	if pub && user != "" {
		prefix = "u_" + user + "__"
	}
	out := make([]map[string]any, 0, len(names))
	for _, name := range names {
		if pub {
			if prefix == "" || !strings.HasPrefix(name, prefix) {
				continue
			}
		}
		safe := paths.SafeProjectName(name)
		disp := auth.DisplaySlug(user, name)
		row := map[string]any{"name": disp}
		if origin := projectOrigin(safe); origin != "" {
			row["origin"] = origin
			row["readonly"] = auth.IsPublicMode() && origin == "demo"
		}
		bbPath := filepath.Join(paths.ProjectsDir(), safe, "v3_blackboard.json")
		if st, err := os.Stat(bbPath); err == nil {
			row["updated_at"] = st.ModTime().Format(time.RFC3339)
		}
		if b, err := os.ReadFile(bbPath); err == nil {
			var bb swarm.Blackboard
			if json.Unmarshal(b, &bb) == nil {
				row["title"] = bb.Title
				row["mode"] = string(bb.Mode)
				words := 0
				for _, s := range bb.Sections {
					words += s.WordCount
				}
				row["section_count"] = len(bb.Sections)
				row["word_count"] = words
			}
		}
		row["running"] = swarm.DefaultManager.IsRunning(safe)
		out = append(out, row)
	}
	return out
}

// maskAPIKey 只暴露密钥首尾少量字符，用于设置面板回显（绝不返回完整 api_key）。
func maskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	r := []rune(k)
	if len(r) <= 8 {
		return "***"
	}
	return string(r[:3]) + "..." + string(r[len(r)-4:])
}

// modelUsageRows 把黑板的「模型 + 角色」账本转成稳定排序的数组（前端表格直接渲染）。
func modelUsageRows(slug string) []swarm.ModelUsage {
	rows := []swarm.ModelUsage{}
	bb, err := swarm.LoadBlackboard(slug)
	if err != nil || bb == nil {
		return rows
	}
	for _, u := range bb.ModelUsage {
		rows = append(rows, u)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Role != rows[j].Role {
			return rows[i].Role < rows[j].Role
		}
		return rows[i].Model < rows[j].Model
	})
	return rows
}

// modelProfileRow 把一套配置档转成前端可见的掩码结构（绝不返回完整 api_key）。
func modelProfileRow(p swarm.ModelProfile) map[string]any {
	return map[string]any{
		"id":             p.ID,
		"name":           p.Name,
		"provider":       p.Provider,
		"base_url":       p.BaseURL,
		"api_key_masked": maskAPIKey(p.APIKey),
		"lead_model":     p.LeadModel,
		"worker_model":   p.WorkerModel,
		"reviewer_model": p.ReviewerModel,
		"fast_model":     p.FastModel,
		"updated_at":     p.UpdatedAt,
	}
}

// modelProfileRows 批量转换配置档（保持文件内顺序）。
func modelProfileRows(profiles []swarm.ModelProfile) []map[string]any {
	rows := make([]map[string]any, 0, len(profiles))
	for _, p := range profiles {
		rows = append(rows, modelProfileRow(p))
	}
	return rows
}

// buildTracesPayloadV3 把项目级 traces.jsonl 转成前端瀑布流需要的结构。
func buildTracesPayloadV3(slug, traceID string, limit int) map[string]any {
	if limit < 10 {
		limit = 10
	}
	if limit > 1000 {
		limit = 1000
	}
	traceFile := ""
	if root := paths.GetProjectRootByName(paths.SafeProjectName(slug)); strings.TrimSpace(root) != "" {
		traceFile = filepath.Join(root, "completed_history", "traces.jsonl")
	}
	spans := observability.ReadTraces(traceFile, traceID, limit)
	rows := make([]map[string]any, 0, len(spans))
	var totalTokens int
	var totalCost, minStart, maxEnd float64
	for i, sp := range spans {
		rows = append(rows, map[string]any{
			"trace_id":       sp.TraceID,
			"span_id":        sp.SpanID,
			"parent_span_id": sp.ParentSpanID,
			"name":           sp.Name,
			"kind":           sp.Kind,
			"status":         sp.Status,
			"start_ms":       sp.StartMS,
			"duration_ms":    sp.LatencyMS,
			"input_tokens":   sp.InputTokens,
			"output_tokens":  sp.OutputTokens,
			"cost_usd":       sp.CostUSD,
			"ttft_ms":        sp.TTFTMS,
			"attributes":     sp.Attributes,
		})
		totalTokens += sp.InputTokens + sp.OutputTokens
		totalCost += sp.CostUSD
		if i == 0 || sp.StartMS < minStart {
			minStart = sp.StartMS
		}
		if sp.EndMS > maxEnd {
			maxEnd = sp.EndMS
		}
	}
	wall := 0.0
	if maxEnd > minStart {
		wall = maxEnd - minStart
	}
	return map[string]any{
		"ok":                true,
		"trace_id":          traceID,
		"span_count":        len(rows),
		"total_tokens":      totalTokens,
		"total_cost_usd":    math.Round(totalCost*1e6) / 1e6,
		"total_duration_ms": math.Round(wall*10) / 10,
		"spans":             rows,
	}
}
