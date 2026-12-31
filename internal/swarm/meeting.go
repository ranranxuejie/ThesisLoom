package swarm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/attach"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
)

type MeetingParticipant struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key"`
	Model    string `json:"model"`
}

type MeetingRequest struct {
	Topic          string               `json:"topic"`
	Participants   []MeetingParticipant `json:"participants"`
	Rounds         int                  `json:"rounds"`          // 1 or 2 (default 2: proposal + cross-discussion)
	Vote           bool                 `json:"vote"`            // whether to run final voting & consensus
	IncludeContext bool                 `json:"include_context"` // include current paper outline/abstract/recent chat
}

func (p MeetingParticipant) displayName() string {
	if strings.TrimSpace(p.Label) != "" {
		return strings.TrimSpace(p.Label)
	}
	return strings.TrimSpace(p.Model)
}

func buildMeetingProjectBrief(slug string, bb *Blackboard) string {
	if bb == nil {
		return ""
	}
	var b strings.Builder
	if t := strings.TrimSpace(bb.Title); t != "" {
		b.WriteString("【论文标题】" + t + "\n")
	}
	if v := strings.TrimSpace(bb.Metadata.TargetVenue); v != "" {
		b.WriteString("【目标期刊/会议】" + v + "\n")
	}
	if len(bb.Metadata.Keywords) > 0 {
		b.WriteString("【关键词】" + strings.Join(bb.Metadata.Keywords, ", ") + "\n")
	}
	if raw := strings.TrimSpace(bb.RawMaterials); raw != "" {
		b.WriteString("【原始实验材料/说明】\n" + clipText(raw, 24000) + "\n\n")
	}
	// 完整纳入项目附件上下文（优先 ActiveAttachments；若为空则自动纳入全部可用附件）
	if strings.TrimSpace(slug) != "" {
		store := attach.NewStore(slug)
		all := store.List()
		activeSet := map[string]bool{}
		for _, id := range bb.ActiveAttachments {
			activeSet[id] = true
		}
		mutedSet := map[string]bool{}
		for _, id := range bb.MutedAttachments {
			mutedSet[id] = true
		}
		var attParts []string
		attChars := 0
		const maxAttChars = 64000
		for _, a := range all {
			if len(activeSet) > 0 {
				if !activeSet[a.ID] {
					continue
				}
			} else if mutedSet[a.ID] {
				continue
			}
			txt := strings.TrimSpace(store.ReadText(a))
			if txt == "" {
				continue
			}
			rem := maxAttChars - attChars
			if rem < 800 {
				break
			}
			body := clipText(txt, rem)
			attParts = append(attParts, fmt.Sprintf("--- 附件：%s (%s, %d字) ---\n%s", a.Name, a.Kind, a.Chars, body))
			attChars += len([]rune(body))
		}
		if len(attParts) > 0 {
			b.WriteString("【项目附件完整内容】\n" + strings.Join(attParts, "\n\n") + "\n\n")
		}
	}
	if len(bb.Sections) > 0 {
		b.WriteString("【当前手稿章节内容】\n")
		secChars := 0
		const maxSecChars = 32000
		for _, sec := range bb.Sections {
			st := sec.Status
			if st == "" {
				st = "pending"
			}
			b.WriteString(fmt.Sprintf("- %s (%d字, %s)\n", sec.Title, sec.WordCount, st))
			if body := strings.TrimSpace(sec.Content); body != "" && secChars < maxSecChars {
				rem := maxSecChars - secChars
				limit := 4500
				if rem < limit {
					limit = rem
				}
				snippet := clipText(body, limit)
				b.WriteString("  内容：\n" + snippet + "\n")
				secChars += len([]rune(snippet))
			}
		}
		b.WriteString("\n")
	}
	if len(bb.ChatHistory) > 0 {
		start := len(bb.ChatHistory) - 8
		if start < 0 {
			start = 0
		}
		b.WriteString("【最近对话上下文】\n")
		for _, msg := range bb.ChatHistory[start:] {
			role := "用户"
			if msg.Role == "assistant" {
				role = "助手"
			}
			b.WriteString(fmt.Sprintf("- %s：%s\n", role, clipText(msg.Content, 600)))
		}
	}
	return strings.TrimSpace(b.String())
}

func (m *Manager) callMeetingModel(
	ctx context.Context,
	slug string,
	p MeetingParticipant,
	systemPrompt, userPrompt string,
	fallbackReq llm.CallRequest,
) (string, error) {
	req := fallbackReq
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
	req.SystemInput = systemPrompt
	req.UserInput = userPrompt
	req.MaxCompletionTokens = 4096
	req.Timeout = 150 * time.Second
	req.Node = "meeting:" + p.displayName()
	req.OnDelta = func(contentDelta, reasoningDelta string) {
		if reasoningDelta != "" {
			m.Events.Publish(events.Event{
				Project: slug, Type: "thinking", Agent: p.displayName(),
				Data: map[string]any{"delta": reasoningDelta},
			})
		}
		if contentDelta != "" {
			m.Events.Publish(events.Event{
				Project: slug, Type: "chat_delta", Agent: p.displayName(),
				Data: map[string]any{"delta": contentDelta},
			})
		}
	}
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.Content), nil
}

func (m *Manager) StartAsyncMeeting(slug string, req MeetingRequest, ov RuntimeOverrides) {
	ctx, cleanup := m.registerRun(slug)
	go func() {
		defer cleanup()
		m.runMeeting(ctx, slug, req, ov)
	}()
}

func (m *Manager) runMeeting(ctx context.Context, slug string, req MeetingRequest, ov RuntimeOverrides) {
	safe := paths.SafeProjectName(slug)
	leadModel, _, baseReq, _ := m.ResolveModelRoles(safe, ov)
	names := make([]string, 0, len(req.Participants))
	for _, p := range req.Participants {
		names = append(names, p.displayName())
	}
	userTitle := fmt.Sprintf("【多模型圆桌会议】%s\n参会模型：%s", req.Topic, strings.Join(names, " · "))

	var projectBrief string
	_, _ = m.WithBlackboard(safe, func(bb *Blackboard) error {
		if req.IncludeContext {
			projectBrief = buildMeetingProjectBrief(safe, bb)
		}
		bb.ChatHistory = append(bb.ChatHistory, ChatMessage{
			ID:        fmt.Sprintf("msg_u_mtg_%d", time.Now().UnixNano()),
			Role:      "user",
			Content:   userTitle,
			Timestamp: nowISO(),
		})
		return nil
	})

	m.Events.Publish(events.Event{
		Project: safe, Type: "turn_started", Agent: "MeetingChair",
		Message: userTitle,
		Data:    map[string]any{"activity": "正在召集参会模型并组织上下文…"},
	})

	emitChunk := func(chunk string) {
		m.Events.Publish(events.Event{
			Project: safe, Type: "chat_delta", Agent: "MeetingChair",
			Data: map[string]any{"delta": chunk},
		})
	}
	emitStep := func(id, name, status, detail string) {
		evType := "tool_call_started"
		if status != "running" {
			evType = "tool_call_finished"
		}
		m.Events.Publish(events.Event{
			Project: safe, Type: evType, Agent: "MeetingChair",
			Message: detail,
			Data: map[string]any{
				"call_id": id, "tool": name, "status": status, "output_preview": detail,
			},
		})
	}

	var transcript strings.Builder
	header := fmt.Sprintf("### 多模型圆桌会议纪要\n\n- **议题**：%s\n- **参会模型**：%s\n\n", req.Topic, strings.Join(names, "、"))
	transcript.WriteString(header)
	emitChunk(header)

	contextBlock := ""
	if projectBrief != "" {
		contextBlock = "以下是当前论文项目的共享背景上下文：\n" + projectBrief + "\n\n"
	}

	// Round 1: 独立提案发言
	type speech struct {
		name string
		text string
	}
	r1Title := "#### 第一轮：独立发言与方案提案\n\n"
	transcript.WriteString(r1Title)
	emitChunk(r1Title)
	round1 := make([]speech, 0, len(req.Participants))
	for i, p := range req.Participants {
		if ctx.Err() != nil {
			break
		}
		pName := p.displayName()
		stepID := fmt.Sprintf("mtg_r1_%d", i+1)
		act := fmt.Sprintf("第 1 轮独立发言：%s (%d/%d)", pName, i+1, len(req.Participants))
		m.Events.Publish(events.Event{Project: safe, Type: "worker_status", Agent: pName, Message: act})
		emitStep(stepID, "第1轮·"+pName, "running", act)
		subHead := fmt.Sprintf("**[%s]**\n\n", pName)
		transcript.WriteString(subHead)
		emitChunk(subHead)

		sysPrompt := fmt.Sprintf("你是学术论文圆桌会议的参会专家（模型：%s）。请紧扣议题与论文背景，给出清晰、可落地的独立观点与方案建议，避免空泛套话，控制在 250 字以内。", pName)
		userPrompt := fmt.Sprintf("%s【会议议题】\n%s\n\n请发表你的第 1 轮独立意见：", contextBlock, req.Topic)
		ans, err := m.callMeetingModel(ctx, safe, p, sysPrompt, userPrompt, baseReq)
		if err != nil {
			ans = fmt.Sprintf("（调用失败：%v）", err)
			emitChunk(ans)
			emitStep(stepID, "第1轮·"+pName, "failed", ans)
		} else {
			emitStep(stepID, "第1轮·"+pName, "done", fmt.Sprintf("%s 发言完成（%d 字）", pName, len([]rune(ans))))
		}
		transcript.WriteString(ans + "\n\n")
		emitChunk("\n\n")
		round1 = append(round1, speech{name: pName, text: ans})
	}

	// Round 2: 结合他人发言进行交叉讨论
	var r1Digest strings.Builder
	for _, s := range round1 {
		r1Digest.WriteString(fmt.Sprintf("【%s 第1轮发言】\n%s\n\n", s.name, s.text))
	}
	round2 := make([]speech, 0, len(req.Participants))
	if req.Rounds >= 2 && ctx.Err() == nil {
		r2Title := "#### 第二轮：结合各方发言交叉讨论\n\n"
		transcript.WriteString(r2Title)
		emitChunk(r2Title)
		for i, p := range req.Participants {
			if ctx.Err() != nil {
				break
			}
			pName := p.displayName()
			stepID := fmt.Sprintf("mtg_r2_%d", i+1)
			act := fmt.Sprintf("第 2 轮交叉讨论：%s (%d/%d)", pName, i+1, len(req.Participants))
			m.Events.Publish(events.Event{Project: safe, Type: "worker_status", Agent: pName, Message: act})
			emitStep(stepID, "第2轮·"+pName, "running", act)
			subHead := fmt.Sprintf("**[%s 补充与评议]**\n\n", pName)
			transcript.WriteString(subHead)
			emitChunk(subHead)

			sysPrompt := fmt.Sprintf("你是学术论文圆桌会议参会专家（%s）。现在进入第 2 轮交叉讨论，请阅读其他参会模型的第 1 轮发言，明确指出你赞同的观点、不同意或需修正的漏洞，并给出修订后的建议（220 字以内）。", pName)
			userPrompt := fmt.Sprintf("%s【会议议题】\n%s\n\n%s请结合其他参会模型的发言发表你的第 2 轮讨论意见：", contextBlock, req.Topic, r1Digest.String())
			ans, err := m.callMeetingModel(ctx, safe, p, sysPrompt, userPrompt, baseReq)
			if err != nil {
				ans = fmt.Sprintf("（调用失败：%v）", err)
				emitChunk(ans)
				emitStep(stepID, "第2轮·"+pName, "failed", ans)
			} else {
				emitStep(stepID, "第2轮·"+pName, "done", fmt.Sprintf("%s 交叉讨论完成", pName))
			}
			transcript.WriteString(ans + "\n\n")
			emitChunk("\n\n")
			round2 = append(round2, speech{name: pName, text: ans})
		}
	}

	// Round 3: 投票表决与共识结论
	if req.Vote && ctx.Err() == nil {
		var fullDisc strings.Builder
		fullDisc.WriteString(r1Digest.String())
		for _, s := range round2 {
			fullDisc.WriteString(fmt.Sprintf("【%s 第2轮讨论】\n%s\n\n", s.name, s.text))
		}
		vTitle := "#### 投票表决与共识结论\n\n"
		transcript.WriteString(vTitle)
		emitChunk(vTitle)

		var votesText strings.Builder
		for i, p := range req.Participants {
			if ctx.Err() != nil {
				break
			}
			pName := p.displayName()
			stepID := fmt.Sprintf("mtg_vote_%d", i+1)
			act := fmt.Sprintf("投票表决：%s (%d/%d)", pName, i+1, len(req.Participants))
			m.Events.Publish(events.Event{Project: safe, Type: "worker_status", Agent: pName, Message: act})
			emitStep(stepID, "投票·"+pName, "running", act)
			sysPrompt := fmt.Sprintf("你是参会模型（%s）。请基于前两轮完整讨论进行实名投票，严格用 2 行输出：\n- 投票选择：<明确选定方案名称或结论>\n- 核心理由：<一句话理由及关键注意点>", pName)
			userPrompt := fmt.Sprintf("【会议议题】%s\n\n%s请给出你的最终投票：", req.Topic, fullDisc.String())
			ans, err := m.callMeetingModel(ctx, safe, p, sysPrompt, userPrompt, baseReq)
			if err != nil {
				ans = fmt.Sprintf("（弃权/失败：%v）", err)
				emitStep(stepID, "投票·"+pName, "failed", ans)
			} else {
				emitStep(stepID, "投票·"+pName, "done", fmt.Sprintf("%s 已投票", pName))
			}
			line := fmt.Sprintf("- **%s**：%s\n", pName, strings.ReplaceAll(ans, "\n", " "))
			votesText.WriteString(line)
			transcript.WriteString(line)
			emitChunk(line)
		}

		// 主持人综合会议纪要
		chair := req.Participants[0]
		if leadModel != "" && baseReq.BaseURL != "" && baseReq.APIKey != "" {
			chair = MeetingParticipant{Label: "会议主持(" + leadModel + ")", Provider: baseReq.Provider, BaseURL: baseReq.BaseURL, APIKey: baseReq.APIKey, Model: leadModel}
		}
		emitStep("mtg_summary", "汇总表决结论", "running", "正在汇总各方投票并生成最终决议…")
		m.Events.Publish(events.Event{Project: safe, Type: "worker_status", Agent: "MeetingChair", Message: "正在汇总投票并生成会议决议…"})
		sumHead := "\n**【最终会议决议】**\n\n"
		transcript.WriteString(sumHead)
		emitChunk(sumHead)
		sumSys := "你是学术会议主持人。请根据各模型的讨论与投票结果，输出简明、结构化的最终决议：1）表决胜出方案及票数分布；2）采纳的核心理由与保留分歧；3）下一步可执行动作建议（250 字以内）。"
		sumUser := fmt.Sprintf("【议题】%s\n\n【讨论记录】\n%s\n【投票情况】\n%s", req.Topic, clipText(fullDisc.String(), 24000), votesText.String())
		summary, err := m.callMeetingModel(ctx, safe, chair, sumSys, sumUser, baseReq)
		if err != nil {
			summary = "各模型讨论与投票记录已完整汇总如上，您可以直接指定采用其中某项方案继续推进。"
			emitChunk(summary)
			emitStep("mtg_summary", "汇总表决结论", "failed", err.Error())
		} else {
			emitStep("mtg_summary", "汇总表决结论", "done", "会议决议已生成")
		}
		transcript.WriteString(summary + "\n")
	}

	finalContent := strings.TrimSpace(transcript.String())
	if ctx.Err() != nil {
		finalContent += "\n\n> 会议已被用户中断，以上为已完成的发言记录。"
	}
	msgID := fmt.Sprintf("msg_a_mtg_%d", time.Now().UnixNano())
	_, _ = m.WithBlackboard(safe, func(bb *Blackboard) error {
		bb.ChatHistory = append(bb.ChatHistory, ChatMessage{
			ID:        msgID,
			Role:      "assistant",
			Content:   finalContent,
			Timestamp: nowISO(),
		})
		if len(bb.ChatHistory) > 120 {
			bb.ChatHistory = bb.ChatHistory[len(bb.ChatHistory)-120:]
		}
		return nil
	})
	m.Events.Publish(events.Event{
		Project: safe, Type: "turn_done", Agent: "MeetingChair",
		Message: "多模型圆桌会议已完成",
		Data:    map[string]any{"message_id": msgID},
	})
}
