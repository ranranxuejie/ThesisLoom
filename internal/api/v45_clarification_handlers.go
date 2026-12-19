package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/publish"
	"thesisloom/internal/swarm"
)

func handleV45ClarificationPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if p != "/api/v4/clarification/submit" && p != "/api/v4/clarification/skip" {
		return false
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	ov := extractRuntimeOverrides(payload)

	if p == "/api/v4/clarification/skip" {
		_, _ = swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
			if bb.PendingClarification != nil {
				bb.PendingClarification.Status = "skipped"
				bb.PendingClarification.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			}
			return nil
		})
		startMsg := "请跳过确认，直接按默认最佳方案（生成完整全文、定量结果图用 Python 自动绘制）开始执行写作任务。"
		swarm.DefaultManager.StartAsyncChat(slug, startMsg, ov)
		writeJSON(w, 200, map[string]any{"ok": true, "skipped": true, "started": true})
		return true
	}

	answers, _ := payload["answers"].(map[string]any)
	if answers == nil {
		answers = map[string]any{}
	}

	var venueName string
	var summaryLines []string
	_, err := swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
		if bb.PendingClarification != nil {
			bb.PendingClarification.Status = "answered"
			bb.PendingClarification.Answers = answers
			bb.PendingClarification.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			for _, q := range bb.PendingClarification.Questions {
				ansStr := formatClarificationAnswer(answers[q.ID])
				if ansStr == "" {
					continue
				}
				summaryLines = append(summaryLines, fmt.Sprintf("- **%s**：%s", q.Title, ansStr))
				qid := strings.ToLower(q.ID)
				if qid == "target_venue" || qid == "venue" || strings.Contains(q.Title, "期刊") || strings.Contains(q.Title, "会议") {
					venueName = ansStr
				}
			}
		}
		if venueName != "" {
			bb.Metadata.TargetVenue = venueName
		}
		return nil
	})
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
		return true
	}

	// 动态期刊模板匹配/后台构建（命中全局模板库则直接绑定，否则后台生成并入库缓存）
	templateStatus := ""
	if venueName != "" && !strings.Contains(venueName, "暂不确定") && !strings.Contains(venueName, "无指定") {
		projDir := projectDirAPI(slug)
		if matched, ok := publish.FindVenueTemplateByName(projDir, venueName); ok {
			_, _ = swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
				bb.Metadata.SelectedTemplateID = matched.ID
				return nil
			})
			templateStatus = fmt.Sprintf("已从模板库匹配「%s」，写完后将默认套用", matched.Name)
			swarm.DefaultManager.Events.Publish(events.Event{
				Project: slug, Type: "worker_status", Agent: "TemplateCenter", Message: templateStatus,
			})
		} else {
			templateStatus = fmt.Sprintf("正在后台为「%s」构建并缓存期刊排版模板…", venueName)
			swarm.DefaultManager.Events.Publish(events.Event{
				Project: slug, Type: "worker_status", Agent: "TemplateCenter", Message: templateStatus,
			})
			go func(projSlug, dir, venue string, overrides swarm.RuntimeOverrides) {
				leadModel, _, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(projSlug, overrides)
				if strings.TrimSpace(baseReq.BaseURL) == "" {
					return
				}
				bgCtx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
				defer cancel()
				built, err2 := publish.BuildDynamicVenueTemplate(bgCtx, venue, "按照目标期刊官方最新作者指南自动适配栏数、字号、标题作者机构栏、基金与文末声明及参考文献格式。", baseReq, leadModel)
				if err2 != nil {
					return
				}
				saved, err2 := publish.SaveVenueTemplate(dir, built)
				if err2 != nil {
					return
				}
				_, _ = swarm.DefaultManager.WithBlackboard(projSlug, func(bb *swarm.Blackboard) error {
					bb.Metadata.SelectedTemplateID = saved.ID
					return nil
				})
				swarm.DefaultManager.Events.Publish(events.Event{
					Project: projSlug, Type: "memory_updated", Agent: "TemplateCenter",
					Message: fmt.Sprintf("已自动构建并缓存期刊模板「%s」，后续项目可直接复用", saved.Name),
				})
			}(slug, projDir, venueName, ov)
		}
	}

	var msg strings.Builder
	msg.WriteString("我已确认以下写作与投稿设定，请立即据此制定全局计划并开始执行（无需再重复提问）：\n")
	if len(summaryLines) > 0 {
		msg.WriteString(strings.Join(summaryLines, "\n"))
	} else {
		msg.WriteString("- 按默认配置生成完整全文")
	}
	if templateStatus != "" {
		msg.WriteString("\n- **期刊模板状态**：" + templateStatus)
	}

	swarm.DefaultManager.StartAsyncChat(slug, msg.String(), ov)
	writeJSON(w, 200, map[string]any{
		"ok":              true,
		"started":         true,
		"venue":           venueName,
		"template_status": templateStatus,
	})
	return true
}

func formatClarificationAnswer(raw any) string {
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		var parts []string
		for _, item := range v {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "；")
	case map[string]any:
		var parts []string
		if sel, ok := v["selected"].([]any); ok {
			for _, item := range sel {
				if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
					parts = append(parts, s)
				}
			}
		} else if s, ok := v["selected"].(string); ok && strings.TrimSpace(s) != "" {
			parts = append(parts, strings.TrimSpace(s))
		}
		if custom, ok := v["custom"].(string); ok && strings.TrimSpace(custom) != "" {
			parts = append(parts, strings.TrimSpace(custom))
		}
		return strings.Join(parts, "；")
	}
	return ""
}
