package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
)

// resolveAutonomousMeetingPanel 优先使用用户配置的多模型会议池（>=2 个模型）；
// 若仅配置了单模型，自动组建 3 角色对抗专家圆桌（方法架构师 / 严苛审稿人 / 顶刊叙事编辑），
// 确保 AI 自主发起会议始终可靠落地而不报错中断。
func (m *Manager) resolveAutonomousMeetingPanel(slug string, ov RuntimeOverrides) ([]MeetingParticipant, bool) {
	leadModel, workerModel, baseReq, _ := m.ResolveModelRoles(slug, ov)
	reviewerModel := m.ResolveReviewerModel(slug, ov)

	dedup := map[string]bool{}
	var pool []MeetingParticipant
	add := func(p MeetingParticipant) {
		mdl := strings.TrimSpace(p.Model)
		if mdl == "" {
			return
		}
		key := strings.ToLower(strings.TrimRight(strings.TrimSpace(p.BaseURL), "/") + "::" + mdl)
		if dedup[key] {
			return
		}
		dedup[key] = true
		if strings.TrimSpace(p.BaseURL) == "" {
			p.BaseURL = baseReq.BaseURL
		}
		if strings.TrimSpace(p.APIKey) == "" {
			p.APIKey = baseReq.APIKey
		}
		if strings.TrimSpace(p.Provider) == "" {
			p.Provider = baseReq.Provider
		}
		pool = append(pool, p)
	}
	for _, p := range ov.MeetingParticipants {
		add(p)
	}
	if len(pool) >= 2 {
		if len(pool) > 4 {
			pool = pool[:4]
		}
		return pool, true
	}
	for _, row := range []struct{ label, mdl string }{
		{"规划模型(" + leadModel + ")", leadModel},
		{"审稿模型(" + reviewerModel + ")", reviewerModel},
		{"执行模型(" + workerModel + ")", workerModel},
	} {
		if strings.TrimSpace(row.mdl) != "" {
			add(MeetingParticipant{
				Label: row.label, Provider: baseReq.Provider,
				BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: row.mdl,
			})
		}
	}
	if len(pool) >= 2 {
		return pool, true
	}
	// 单模型降级为 3 视角专家圆桌
	activeModel := firstNonEmptyStr(leadModel, workerModel, DefaultLeadModel)
	panel := []MeetingParticipant{
		{Label: "方法与实验架构师(" + activeModel + ")", Provider: baseReq.Provider, BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: activeModel},
		{Label: "严苛顶刊审稿人(" + activeModel + ")", Provider: baseReq.Provider, BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: activeModel},
		{Label: "叙事与结构编辑(" + activeModel + ")", Provider: baseReq.Provider, BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: activeModel},
	}
	return panel, false
}

// ExecuteMeetingForTool 供 Lead Architect 自主调用的同步圆桌会议工具：
// 完整携带论文、附件与最近对话上下文，执行提案 → 交叉讨论 → 投票表决 → 决议汇总，并返回结构化结果。
func (m *Manager) ExecuteMeetingForTool(
	ctx context.Context,
	slug, topic string,
	rounds int,
	vote, includeContext bool,
	ov RuntimeOverrides,
) string {
	safe := paths.SafeProjectName(slug)
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return `{"ok":false,"error":"topic is required"}`
	}
	if rounds <= 0 {
		rounds = 2
	}
	if rounds > 2 {
		rounds = 2
	}
	leadModel, _, baseReq, _ := m.ResolveModelRoles(safe, ov)
	panel, heterogeneous := m.resolveAutonomousMeetingPanel(safe, ov)

	var brief string
	if includeContext {
		if bb, err := LoadBlackboard(safe); err == nil && bb != nil {
			brief = buildMeetingProjectBrief(safe, bb)
		}
	}
	contextBlock := ""
	if brief != "" {
		contextBlock = "以下是当前论文项目的完整共享上下文（含附件与当前手稿）：\n" + brief + "\n\n"
	}

	callSilent := func(p MeetingParticipant, sysPrompt, userPrompt string) (string, error) {
		req := baseReq
		if strings.TrimSpace(p.Provider) != "" {
			req.Provider = strings.TrimSpace(p.Provider)
		}
		if strings.TrimSpace(p.BaseURL) != "" {
			req.BaseURL = strings.TrimSpace(p.BaseURL)
		}
		if strings.TrimSpace(p.APIKey) != "" {
			req.APIKey = strings.TrimSpace(p.APIKey)
		}
		req.Model = strings.TrimSpace(p.Model)
		req.SystemInput = sysPrompt
		req.UserInput = userPrompt
		req.MaxCompletionTokens = 2048
		req.Timeout = 150 * time.Second
		req.Node = "auto_meeting:" + p.displayName()
		resp, err := llm.CallLLM(ctx, req)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(resp.Content), nil
	}

	type speech struct{ name, text string }
	var r1 []speech
	var r1Buf strings.Builder
	for i, p := range panel {
		if ctx.Err() != nil {
			break
		}
		pName := p.displayName()
		m.Events.Publish(events.Event{
			Project: safe, Type: "worker_status", Agent: pName,
			Message: fmt.Sprintf("AI 自主会议·第1轮提案：%s (%d/%d)", pName, i+1, len(panel)),
		})
		sys := fmt.Sprintf("你是学术论文自主圆桌会议参会专家（%s）。请紧扣议题、完整附件数据与论文现状，给出清晰可落地的方案建议（260字内）。", pName)
		ans, err := callSilent(p, sys, fmt.Sprintf("%s【会议议题】\n%s\n\n请发表第1轮独立方案：", contextBlock, topic))
		if err != nil {
			ans = fmt.Sprintf("（调用失败：%v）", err)
		}
		r1 = append(r1, speech{name: pName, text: ans})
		r1Buf.WriteString(fmt.Sprintf("【%s 第1轮】\n%s\n\n", pName, ans))
	}

	var fullBuf strings.Builder
	fullBuf.WriteString(r1Buf.String())
	if rounds >= 2 && ctx.Err() == nil {
		for i, p := range panel {
			if ctx.Err() != nil {
				break
			}
			pName := p.displayName()
			m.Events.Publish(events.Event{
				Project: safe, Type: "worker_status", Agent: pName,
				Message: fmt.Sprintf("AI 自主会议·第2轮评议：%s (%d/%d)", pName, i+1, len(panel)),
			})
			sys := fmt.Sprintf("你是参会专家（%s）。请阅读其他专家第1轮观点，指出赞同点与关键漏洞，给出修订方案（220字内）。", pName)
			ans, err := callSilent(p, sys, fmt.Sprintf("%s【议题】%s\n\n%s请发表第2轮评议：", contextBlock, topic, r1Buf.String()))
			if err != nil {
				ans = fmt.Sprintf("（调用失败：%v）", err)
			}
			fullBuf.WriteString(fmt.Sprintf("【%s 第2轮】\n%s\n\n", pName, ans))
		}
	}

	var votes []string
	var resolution string
	if vote && ctx.Err() == nil {
		for i, p := range panel {
			if ctx.Err() != nil {
				break
			}
			pName := p.displayName()
			m.Events.Publish(events.Event{
				Project: safe, Type: "worker_status", Agent: pName,
				Message: fmt.Sprintf("AI 自主会议·投票表决：%s (%d/%d)", pName, i+1, len(panel)),
			})
			sys := fmt.Sprintf("你是参会专家（%s）。请基于讨论实名投票，2行输出：\n- 投票选择：<方案>\n- 核心理由：<一句话>", pName)
			ans, err := callSilent(p, sys, fmt.Sprintf("【议题】%s\n\n%s请投票：", topic, fullBuf.String()))
			if err != nil {
				ans = fmt.Sprintf("（弃权：%v）", err)
			}
			votes = append(votes, fmt.Sprintf("%s: %s", pName, strings.ReplaceAll(ans, "\n", " ")))
		}
		chair := MeetingParticipant{Label: "主持(" + leadModel + ")", Provider: baseReq.Provider, BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: firstNonEmptyStr(leadModel, panel[0].Model)}
		res, err := callSilent(chair,
			"你是学术会议主持人。请用 220 字以内输出最终决议：1）表决胜出方案及票数；2）核心理由；3）立即可执行的下一步动作。",
			fmt.Sprintf("【议题】%s\n\n【讨论】\n%s\n【投票】\n%s", topic, clipText(fullBuf.String(), 20000), strings.Join(votes, "\n")),
		)
		if err == nil {
			resolution = res
		}
	}
	names := make([]string, 0, len(panel))
	for _, p := range panel {
		names = append(names, p.displayName())
	}
	modeStr := "multi_perspective_panel"
	if heterogeneous {
		modeStr = "heterogeneous_models"
	}
	payload, _ := json.Marshal(map[string]any{
		"ok":           true,
		"topic":        topic,
		"mode":         modeStr,
		"participants": names,
		"votes":        votes,
		"resolution":   resolution,
		"transcript":   clipText(fullBuf.String(), 12000),
	})
	return string(payload)
}
