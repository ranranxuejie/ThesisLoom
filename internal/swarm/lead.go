package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/agent"
	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/observability"
	"thesisloom/internal/profile"
)

// memoryTriggerRe 匹配「用户明确要求记住」的表述，用于长期记忆的确定性兜底。
var memoryTriggerRe = regexp.MustCompile(`(?i)(记住|记一下|以后都|以后每|以后我|从现在起|请始终|始终都要|remember|from now on|always use)`)

// lead.go —— Lead Architect 对话循环（Orchestrator）。
// 每次 turn：装配上下文 → LLM 决策 → Harness 守卫 → 工具执行（带重试）→ 观测 →
// 终止判定；全过程写入计划 / 子智能体 / 工具调用 / 上下文 / 护栏指标。

var toolTitles = map[string]string{
	"run_deep_research":       "深度文献调研",
	"draft_sections":          "并行撰写章节",
	"propose_section_patch":   "生成修订补丁",
	"run_peer_review":         "3 视角盲审",
	"generate_figure":         "生成学术图表",
	"audit_consistency":       "数值一致性审计",
	"query_knowledge_base":    "检索本地知识库",
	"read_draft_section":      "按需读取章节",
	"update_outline":          "更新论文架构",
	"save_writing_preference": "持久化写作规范",
	"set_paper_mode":          "切换写作阶段",
	"run_python_script":       "Python 数值与统计验算",
	"generate_python_figure":  "Python 出版级科研绘图表",
	"update_paper_metadata":   "更新作者基金与出版声明",
	"build_venue_template":    "AI 实时构建期刊排版模板",
	"translate_manuscript":    "全篇上下文感知英中对照翻译",
	"ask_user_clarification":  "整理并抛出关键确认问题",
	"ask_user_quiz":           "生成交互式随堂自测",
	"process_annotations":     "逐条审阅批注与自适应长上下文修订",
}

func toolTitle(name string) string {
	if t, ok := toolTitles[name]; ok {
		return t
	}
	return name
}

func modeGuideFor(mode PaperMode) string {
	switch mode {
	case ModeRevision:
		return "Mode: revision (大修改稿/Rebuttal). Focus on surgical patches (propose_section_patch), reviewer responses, and restructuring."
	case ModePolish:
		return "Mode: polish (终稿小幅润色). Keep structure and numbers untouched; propose concise language/clarity patches via propose_section_patch."
	default:
		return "Mode: drafting (初稿撰写). Focus on clear outline, literature grounding, and faithful section drafting."
	}
}

type turnOutcome struct {
	Reply     string
	Thinking  string
	ToolCalls []ToolCallRecord
	TraceID   string
	Tokens    int
	CostUSD   float64
	Duration  time.Duration
	Steps     int
	ToolCount int
	Intercept int
	Tripped   bool
}

func (m *Manager) RunLeadChatTurn(ctx context.Context, slug, userText string, ov RuntimeOverrides) (*Blackboard, error) {
	return m.runLeadTurn(ctx, slug, userText, ov, true)
}

// RetryLastTurn 实现「轮级重试」：丢弃最后一条 assistant 回复，用同一条 user 输入重跑。
func (m *Manager) RetryLastTurn(ctx context.Context, slug string, ov RuntimeOverrides) (bool, error) {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return false, err
	}
	lastUser := -1
	for i := len(bb.ChatHistory) - 1; i >= 0; i-- {
		if bb.ChatHistory[i].Role == "user" {
			lastUser = i
			break
		}
	}
	if lastUser < 0 {
		return false, nil
	}
	userText := bb.ChatHistory[lastUser].Content
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.ChatHistory = cur.ChatHistory[:lastUser+1]
		return nil
	})
	if err != nil {
		return false, err
	}
	m.Events.Publish(events.Event{Project: slug, Type: "retry", Agent: "LeadArchitect", Message: "轮级重试：重新生成上一轮回复", Data: map[string]any{"scope": "turn", "attempt": 1}})
	_, err = m.runLeadTurn(ctx, slug, userText, ov, false)
	return true, err
}

func (m *Manager) runLeadTurn(ctx context.Context, slug, userText string, ov RuntimeOverrides, appendUser bool) (*Blackboard, error) {
	trimmed := strings.TrimSpace(userText)
	if trimmed == "" {
		return nil, fmt.Errorf("empty chat message")
	}
	// v3.3：统一走 swarm.LoadSettings()（唯一事实来源是 appcfg），
	// appCfg 只用于读取与预算无关的界面/记忆开关。
	settings := LoadSettings()
	appCfg := appcfg.Load()
	// 双模型指挥：本轮 Lead 规划用 planner 模型，工具落地一律用 executor 模型
	leadModel, workerModel, baseReq, effProf := m.ResolveModelRoles(slug, ov)

	traceID := observability.DefaultTracer().NewTrace("")
	ctx = observability.WithTraceID(ctx, traceID)
	turnStart := time.Now()
	_, _, endTurnSpan := observability.StartSpan(ctx, "turn:lead_architect", "workflow", map[string]any{"project": slug})
	defer endTurnSpan(nil)

	msgID := fmt.Sprintf("msg_a_%d", time.Now().UnixNano())
	userMsgID := fmt.Sprintf("msg_u_%d", time.Now().UnixNano())

	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		if appendUser {
			cur.ChatHistory = append(cur.ChatHistory, ChatMessage{
				ID: userMsgID, Role: "user", Content: trimmed, Timestamp: nowISO(),
			})
		}
		// 用户开启新一轮对话时，上一轮尚未作答的随堂自测自动失效。
		for i := range cur.Quizzes {
			if cur.Quizzes[i].Status == "pending" {
				cur.Quizzes[i].Status = "skipped"
				cur.Quizzes[i].UpdatedAt = nowISO()
			}
		}
		cur.TraceID = traceID
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 收件箱：本轮开始时领取 queue 消息（DSH 的 next-turn 输入）
	queueClaimed := m.claimInbox(slug, InboxQueue, 4)
	if len(queueClaimed) > 0 {
		_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
			for _, q := range queueClaimed {
				cur.ChatHistory = append(cur.ChatHistory, ChatMessage{
					ID: "msg_u_" + q.ID, Role: "user", Content: q.Text, Timestamp: nowISO(),
				})
			}
			return nil
		})
	}
	claimedInboxIDs := make([]string, 0, 8)
	for _, q := range queueClaimed {
		claimedInboxIDs = append(claimedInboxIDs, q.ID)
	}
	if fresh, e := LoadBlackboard(slug); e == nil && fresh != nil {
		bb = fresh
	}

	m.Events.Publish(events.Event{
		Project: slug, Type: "turn_started", Agent: "LeadArchitect",
		Message: trimmed,
		Data: map[string]any{
			"message_id": msgID, "trace_id": traceID, "user_message_id": userMsgID,
			"queued_inputs": len(queueClaimed),
		},
	})

	// 计划：等待模型先通过 update_plan 制定完整全局路线，再逐步推进
	planIntentID := fmt.Sprintf("plan_intent_%d", time.Now().UnixNano())
	m.startPlan(slug, []PlanStep{{
		ID: planIntentID, Title: "制定全局研究与写作计划", Kind: "plan", Stage: string(bb.Mode),
		Status: "running", Owner: "LeadArchitect",
	}})

	// 在首次调用模型前明确提示前台当前正在理解需求并准备关键确认问题
	if len(bb.Sections) == 0 && (bb.PendingClarification == nil || bb.PendingClarification.Status == "") {
		m.Events.Publish(events.Event{
			Project: slug, Type: "tool_call", Agent: "LeadArchitect",
			Message: "正在理解您的需求与附件，并准备关键确认问题…",
		})
	} else {
		m.Events.Publish(events.Event{
			Project: slug, Type: "tool_call", Agent: "LeadArchitect",
			Message: "正在分析您的指令与上下文…",
		})
	}

	wallLimit := appcfg.Load().MaxWallTimeSec
	if wallLimit < float64(settings.LLMTimeoutSeconds)*2 {
		wallLimit = float64(settings.LLMTimeoutSeconds) * 2
	}
	harness := agent.NewAgentHarness(agent.BudgetConfig{
		MaxSteps:               settings.MaxAgentSteps,
		MaxWallTimeSeconds:     wallLimit,
		MaxTokens:              settings.MaxTokensPerTurn,
		MaxCostUSD:             settings.MaxCostUSD,
		ToolFailureThreshold:   3,
		GlobalFailureThreshold: 4,
	}, m.projectRoot(slug), nil)
	out := turnOutcome{TraceID: traceID}
	var toolEvents []map[string]any

	// 斜杠命令：确定性快速通道
	if appendUser || strings.HasPrefix(strings.ToLower(trimmed), "/") {
		if handled, reply := m.trySlashCommand(ctx, slug, trimmed, &effProf, baseReq, workerModel); handled {
			m.setPlanStatus(slug, planIntentID, "done", "已按指令执行")
			m.finishOpenPlanSteps(slug, "done")
			out.Reply = reply
			out.Duration = time.Since(turnStart)
			m.bumpHarness(slug, func(h *HarnessStats) { h.StepsTaken = 1 })
			m.publishContext(slug)
			return m.finalizeAssistantTurn(slug, msgID, reply, "", nil, toolEvents, traceID, out)
		}
	}

	asm := m.buildLeadContext(ctx, slug, bb, effProf, trimmed, modeGuideFor(bb.Mode), workerModel, baseReq)
	msgs := asm.Messages
	toolDefs := leadArchitectTools()
	var finalReply, thinkingBuf string
	var records []ToolCallRecord
	// 分级重复提醒（对齐 DSH 的 repeat-tool-reminder）：同一工具连续 3/6 次时注入提醒，
	// 只提醒不阻断；真正的死循环由 Harness 指纹去重与 token 预算兜底。
	lastToolName := ""
	sameToolRun := 0
	hasExplicitPlan := false
	figureNudges := 0
	quizNudges := 0

	for step := 0; step < settings.MaxAgentSteps; step++ {
		if ctx.Err() != nil {
			finalReply = "任务已被中断。已有草稿、写作规范和历史对话已保存。"
			break
		}
		if ok, reason := harness.CheckBudget(); !ok {
			out.Tripped = true
			m.Events.Publish(events.Event{Project: slug, Type: "retry", Agent: "Harness", Message: "触发预算/熔断：" + reason, Data: map[string]any{"scope": "budget", "reason": reason}})
			finalReply = strings.TrimSpace(finalReply + "\n\n[已触发安全预算：" + reason + "，已保留当前进展并停止自动循环。]")
			break
		}

		// 收件箱：步骤边界领取 steer 消息（DSH 的 Steer 语义：不打断当前工具，下一步生效）
		if steers := m.claimInbox(slug, InboxSteer, 3); len(steers) > 0 {
			for _, st := range steers {
				msgs = append(msgs, map[string]any{"role": "user", "content": st.Text})
				claimedInboxIDs = append(claimedInboxIDs, st.ID)
			}
			_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
				for _, st := range steers {
					cur.ChatHistory = append(cur.ChatHistory, ChatMessage{
						ID: "msg_u_" + st.ID, Role: "user", Content: st.Text, Timestamp: nowISO(),
					})
				}
				return nil
			})
			m.Events.Publish(events.Event{
				Project: slug, Type: "inbox_update", Agent: "Inbox",
				Message: "插话已在下一步生效",
				Data:    map[string]any{"steered": len(steers)},
			})
		}

		// 压力式上下文：裁剪 → 重估 → 必要时压缩（每步执行）
		msgs = m.applyContextPressure(ctx, slug, msgs, asm.Ledger, asm.Policy, baseReq, workerModel, &asm.Metrics)

		req := baseReq
		req.Model = leadModel
		req.Messages = msgs
		req.Tools = toolDefs
		req.ToolChoice = "auto"
		req.MaxCompletionTokens = settings.MaxOutputTokens
		req.Timeout = time.Duration(settings.LLMTimeoutSeconds) * time.Second
		req.MaxRetries = settings.MaxLLMRetries
		req.Node = "lead_architect"
		req.OnRetry = m.llmRetryHook(slug)
		req.OnDelta = func(cDelta, rDelta string) {
			if cDelta != "" {
				m.Events.Publish(events.Event{
					Project: slug, Type: "chat_delta", Agent: "LeadArchitect",
					Data: map[string]any{"delta": cDelta, "message_id": msgID},
				})
			}
			if rDelta != "" {
				thinkingBuf += rDelta
				m.Events.Publish(events.Event{
					Project: slug, Type: "thinking", Agent: "LeadArchitect",
					Data: map[string]any{"delta": rDelta, "message_id": msgID},
				})
			}
		}

		llmStart := time.Now()
		resp, err := llm.CallLLM(ctx, req)
		llmElapsed := time.Since(llmStart).Seconds()
		if err != nil {
			m.Events.Publish(events.Event{Project: slug, Type: "chat_error", Agent: "LeadArchitect", Message: err.Error()})
			out.Reply = "执行遇到错误：" + err.Error()
			out.Thinking = thinkingBuf
			out.ToolCalls = records
			out.Duration = time.Since(turnStart)
			m.setPlanStatus(slug, planIntentID, "failed", clipText(err.Error(), 120))
			m.finishOpenPlanSteps(slug, "failed")
			harness.RecordStepOutcome(false, err.Error())
			m.applyHarnessDelta(slug, harness, &out)
			return m.finalizeAssistantTurn(slug, msgID, out.Reply, thinkingBuf, records, toolEvents, traceID, out)
		}
		// 规划侧记账：planner 模型的 token / 成本与纯大模型推理吞吐率（严禁计入工具执行耗时）
		m.recordModelUsage(slug, resp.Model, ModelRolePlanner, resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
		if resp.Usage.OutputTokens > 0 && llmElapsed > 0.05 {
			tps := float64(resp.Usage.OutputTokens) / llmElapsed
			m.bumpHarness(slug, func(h *HarnessStats) {
				h.LastLLMThroughput = float64(int(tps*10+0.5)) / 10.0
				h.LastLLMOutputToks = resp.Usage.OutputTokens
			})
		}
		out.Tokens += resp.Usage.InputTokens + resp.Usage.OutputTokens
		out.CostUSD += resp.CostUSD
		harness.RecordUsage(resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.CostUSD)
		m.notePromptTokens(slug, resp.Usage.InputTokens)
		if strings.TrimSpace(resp.Content) != "" {
			thinkingBuf = strings.TrimSpace(thinkingBuf)
		}

		if len(resp.ToolCalls) == 0 {
			// Finalization gate: a manifest that says "Ready" is not an image
			// asset. If the manuscript references figures but no Python figure
			// or structured placeholder exists, send the model back to use the
			// actual figure tools instead of accepting a text-only final answer.
			if cur, e := m.WithBlackboard(slug, func(cur *Blackboard) error {
				stripBrokenLocalFigureLinks(cur, projectDirOf(slug))
				return nil
			}); e == nil && cur != nil {
				bb = cur
			}
			if missing := missingFigureNumbers(bb); len(missing) > 0 && figureNudges < 2 {
				figureNudges++
				msg := figureNudgeMessage(missing)
				msgs = append(msgs, map[string]any{"role": "user", "content": msg})
				m.Events.Publish(events.Event{
					Project: slug, Type: "figure_generation_required", Agent: "Harness",
					Message: fmt.Sprintf("系统校验：正文引用了 Fig. %v，但尚无对应图片资产，已要求模型调用绘图工具", missing),
					Data:    map[string]any{"missing": missing, "attempt": figureNudges},
				})
				continue
			}
			// 模型偶尔仍会把选择题写成纯文本；检测到这种输出时，强制它改走交互工具。
			if quizNudges < 1 && !hasToolRecord(records, "ask_user_quiz") &&
				wantsInteractiveQuiz(trimmed) && looksLikePlaintextQuiz(resp.Content) {
				quizNudges++
				msgs = append(msgs, map[string]any{"role": "assistant", "content": resp.Content})
				msgs = append(msgs, map[string]any{
					"role":    "user",
					"content": "[系统提醒] 你刚才把选择题写成了纯文本。用户要求可交互的选择题；请立即调用 ask_user_quiz，把刚才的题目、选项、正确答案和解析填入工具参数，不要再用纯文本重复题目或泄露答案。",
				})
				m.Events.Publish(events.Event{
					Project: slug, Type: "tool_call", Agent: "Harness",
					Message: "检测到纯文本选择题，正在改用交互式卡片…",
					Data:    map[string]any{"scope": "quiz", "attempt": quizNudges},
				})
				continue
			}
			finalReply = strings.TrimSpace(resp.Content)
			m.setPlanStatus(slug, planIntentID, "done", "")
			harness.RecordStepOutcome(true, "")
			out.Steps++
			break
		}

		// 记录 assistant 的工具调用轮
		var tcPayload []map[string]any
		for _, tc := range resp.ToolCalls {
			argBytes, _ := json.Marshal(tc.Arguments)
			tcPayload = append(tcPayload, map[string]any{
				"id": tc.ID, "type": "function",
				"function": map[string]any{"name": tc.Name, "arguments": string(argBytes)},
			})
		}
		msgs = append(msgs, map[string]any{"role": "assistant", "content": resp.Content, "tool_calls": tcPayload})

		stepHadProgress := false
		pausedForInteraction := false
		for _, tc := range resp.ToolCalls {
			callID := tc.ID
			if callID == "" {
				callID = shortID("call")
			}
			if tc.Name == "update_plan" {
				hasExplicitPlan = true
			}
			// 只有模型尚未调用 update_plan 时才暂挂工具级步骤；一旦建立了全局计划，
			// 不再用零碎工具轨迹污染 bb.Plan（工具明细由 tool_call 事件与运行控制台独立承载）。
			planStepID := ""
			if !hasExplicitPlan && tc.Name != "update_plan" {
				planStepID = "plan_tool_" + callID
				m.addPlanStep(slug, PlanStep{
					ID: planStepID, Title: toolTitle(tc.Name), Kind: "tool", Stage: string(bb.Mode),
					Status: "running", Owner: "LeadArchitect",
					Detail: previewArgs(tc.Arguments),
				})
			}

			decision := harness.CheckToolCall(tc.Name, tc.Arguments, nil)
			if !decision.Allowed {
				out.Intercept++
				rec := ToolCallRecord{
					ID: callID, Tool: tc.Name, ArgsPreview: previewArgs(tc.Arguments),
					Status: "intercepted", Error: decision.Reason,
					StartedAt: nowISO(), EndedAt: nowISO(),
				}
				records = append(records, rec)
				if planStepID != "" {
					m.setPlanStatus(slug, planStepID, "failed", "被护栏拦截："+decision.Reason)
				}
				m.Events.Publish(events.Event{
					Project: slug, Type: "tool_call_finished", Agent: "Harness",
					Message: "已拦截 " + tc.Name,
					Data: map[string]any{
						"call_id": callID, "tool": tc.Name, "status": "intercepted",
						"error": decision.Reason, "duration_ms": 0, "retries": 0,
					},
				})
				msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": tc.ID, "name": tc.Name, "content": decision.CorrectionMessage})
				toolEvents = append(toolEvents, map[string]any{"tool": tc.Name, "result": decision.CorrectionMessage})
				continue
			}

			m.Events.Publish(events.Event{
				Project: slug, Type: "tool_call_started", Agent: "LeadArchitect",
				Message: "调用 " + tc.Name,
				Data: map[string]any{
					"call_id": callID, "tool": tc.Name,
					"args_preview": previewArgs(tc.Arguments), "agent": "LeadArchitect",
				},
			})

			callStart := time.Now()
			if tc.Name == lastToolName {
				sameToolRun++
			} else {
				lastToolName = tc.Name
				sameToolRun = 1
			}
			// 工具执行超时：长耗时多步编排工具（write_paper/draft_sections/run_peer_review）使用放宽预算
			toolCtx, toolCancel := withToolTimeoutFor(ctx, tc.Name)
			res := m.execToolWithRetry(toolCtx, slug, tc.Name, func() string {
				return m.executeLeadTool(toolCtx, slug, tc.Name, tc.Arguments, &effProf, baseReq, workerModel)
			})
			toolCancel()
			dur := time.Since(callStart).Milliseconds()
			status := "done"
			if !res.OK {
				status = "failed"
				if res.Retries > 0 {
					status = "retried"
				}
			} else if res.Retries > 0 {
				status = "retried"
			}
			rec := ToolCallRecord{
				ID: callID, Tool: tc.Name, ArgsPreview: previewArgs(tc.Arguments),
				Status: status, DurationMS: dur, Retries: res.Retries,
				OutputPreview: clipText(res.Output, 400),
				StartedAt:     callStart.Format(time.RFC3339), EndedAt: nowISO(),
			}
			if !res.OK {
				rec.Error = res.ErrMsg
			}
			records = append(records, rec)
			out.ToolCount++

			m.Events.Publish(events.Event{
				Project: slug, Type: "tool_call_finished", Agent: "LeadArchitect",
				Message: fmt.Sprintf("%s %s（%dms）", tc.Name, status, dur),
				Data: map[string]any{
					"call_id": callID, "tool": tc.Name, "status": status,
					"duration_ms": dur, "retries": res.Retries,
					"output_preview": rec.OutputPreview, "error": rec.Error,
					"artifact_ref": rec.ArtifactRef,
				},
			})
			if res.OK {
				if planStepID != "" {
					m.setPlanStatus(slug, planStepID, "done", fmt.Sprintf("耗时 %dms", dur))
				}
				stepHadProgress = true
			} else {
				if planStepID != "" {
					m.setPlanStatus(slug, planStepID, "failed", clipText(res.ErrMsg, 100))
				}
			}

			harness.RecordToolOutcome(tc.Name, res.OK, res.ErrMsg)
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": tc.ID, "name": tc.Name, "content": res.Output})
			toolEvents = append(toolEvents, map[string]any{"tool": tc.Name, "result": clipText(res.Output, 500)})

			if tc.Name == "ask_user_clarification" && res.OK {
				var cObj map[string]any
				_ = json.Unmarshal([]byte(res.Output), &cObj)
				if introStr, ok := cObj["intro"].(string); ok && strings.TrimSpace(introStr) != "" {
					finalReply = introStr
				} else {
					finalReply = "我已理解您的需求，请先在下方确认以下关键设定，确认后立即为您开始生成："
				}
				pausedForInteraction = true
				break
			}

			if tc.Name == "ask_user_quiz" && res.OK {
				var qObj map[string]any
				_ = json.Unmarshal([]byte(res.Output), &qObj)
				if introStr, ok := qObj["intro"].(string); ok && strings.TrimSpace(introStr) != "" {
					finalReply = introStr
				} else {
					finalReply = "我准备了一组交互式选择题，请直接在下方选择并提交："
				}
				pausedForInteraction = true
				break
			}

			if sameToolRun == 3 || sameToolRun == 6 {
				reminder := fmt.Sprintf("[系统提醒] 你已连续 %d 次调用 `%s`。如果已有足够信息，请直接给出结论或改用 propose_section_patch；不要重复读取同一内容，重复调用会消耗预算并可能被护栏中断。", sameToolRun, tc.Name)
				msgs = append(msgs, map[string]any{"role": "user", "content": reminder})
				m.Events.Publish(events.Event{
					Project: slug, Type: "retry", Agent: "Harness",
					Message: fmt.Sprintf("重复调用提醒：%s × %d", tc.Name, sameToolRun),
					Data:    map[string]any{"scope": "reminder", "tool": tc.Name, "count": sameToolRun},
				})
			}
		}
		harness.RecordStepOutcome(stepHadProgress, "")
		out.Steps++
		if bb2, e := LoadBlackboard(slug); e == nil && bb2 != nil {
			bb = bb2
		}
		if pausedForInteraction {
			break
		}
	}

	// 把本轮刚生成的测验挂到即将保存的助手消息上，刷新后仍能定位到原消息。
	_, _ = m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := len(cur.Quizzes) - 1; i >= 0; i-- {
			if cur.Quizzes[i].Status == "pending" && cur.Quizzes[i].MessageID == "" {
				cur.Quizzes[i].MessageID = msgID
				cur.Quizzes[i].UpdatedAt = nowISO()
				break
			}
		}
		return nil
	})

	if strings.TrimSpace(finalReply) == "" {
		finalReply = m.buildTurnSummary(slug, records)
	}
	// 确定性兜底：用户明确说「记住…」但模型没调用 save_writing_preference 时，
	// 直接把这条要求写入长期记忆，保证「用户说了就真的记住」。
	savedByModel := false
	for _, rec := range records {
		if rec.Tool == "save_writing_preference" && rec.Status != "failed" {
			savedByModel = true
			break
		}
	}
	if !savedByModel && appCfg.AutoRemember && memoryTriggerRe.MatchString(trimmed) {
		if res := m.saveConfirmedRule(firstRunes(trimmed, 240), "semantic_preference", "general", slug, true); res != nil {
			if ok, _ := res["ok"].(bool); ok {
				toolEvents = append(toolEvents, map[string]any{
					"tool": "save_writing_preference", "result": "（确定性兜底）已写入长期记忆",
				})
			}
		}
	}
	// 收尾：补一个「汇总回复」步骤
	m.addPlanStep(slug, PlanStep{
		ID: fmt.Sprintf("plan_reply_%d", time.Now().UnixNano()), Title: "汇总并回复用户",
		Kind: "reply", Status: "done", Owner: "LeadArchitect", Stage: string(bb.Mode),
	})
	m.finishOpenPlanSteps(slug, "done")
	m.offloadCompletedSections(slug, bb)
	m.finishInbox(slug, claimedInboxIDs, inboxDone)
	if len(m.ListMemoryRules()) > memoryConsolidateThreshold {
		if report := m.consolidateMemory(); report != nil {
			m.Events.Publish(events.Event{
				Project: slug, Type: "memory_updated", Agent: "MemoryStore",
				Message: fmt.Sprintf("长期记忆合并：%v → %v 条（合并 %v，淘汰 %v）",
					report["before"], report["after"], report["merged"], report["removed"]),
				Data: report,
			})
		}
	}
	m.saveContextState(slug, asm.Metrics)
	m.applyHarnessDelta(slug, harness, &out)

	out.Reply = finalReply
	out.Thinking = thinkingBuf
	out.ToolCalls = records
	out.Duration = time.Since(turnStart)
	return m.finalizeAssistantTurn(slug, msgID, finalReply, thinkingBuf, records, toolEvents, traceID, out)
}

// applyHarnessDelta 把本轮护栏增量累加进黑板统计。
func (m *Manager) applyHarnessDelta(slug string, harness *agent.AgentHarness, out *turnOutcome) {
	m.bumpHarness(slug, func(h *HarnessStats) {
		h.TotalToolCalls += out.ToolCount
		h.LoopInterceptions += out.Intercept
		h.StepsTaken = out.Steps
		h.TokensUsed += out.Tokens
		h.CostUSD = math.Round((h.CostUSD+out.CostUSD)*1e4) / 1e4
		if harness != nil && harness.GlobalBreakerTripped {
			h.CircuitTrips++
		}
	})
	m.publishContext(slug)
}

func (m *Manager) finalizeAssistantTurn(
	slug, msgID, reply, thinking string,
	toolCalls []ToolCallRecord,
	toolEvents []map[string]any,
	traceID string,
	out turnOutcome,
) (*Blackboard, error) {
	msg := ChatMessage{
		ID: msgID, Role: "assistant", Content: reply, Thinking: thinking,
		ToolCalls: toolCalls, ToolEvents: toolEvents, TraceID: traceID,
		Timestamp: nowISO(),
	}
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.ChatHistory = append(cur.ChatHistory, msg)
		if len(cur.ChatHistory) > 120 {
			cur.ChatHistory = cur.ChatHistory[len(cur.ChatHistory)-120:]
		}
		return nil
	})
	m.Events.Publish(events.Event{
		Project: slug, Type: "turn_done", Agent: "LeadArchitect",
		Message: "本轮完成",
		Data: map[string]any{
			"message_id": msgID, "trace_id": traceID,
			"tokens": out.Tokens, "cost_usd": math.Round(out.CostUSD*1e6) / 1e6,
			"duration_ms": out.Duration.Milliseconds(), "tool_calls": len(toolCalls),
		},
	})
	m.Events.Publish(events.Event{
		Project: slug, Type: "chat_done", Agent: "LeadArchitect", Message: "回复完成",
		Data: map[string]any{"message": msg},
	})
	return bb, err
}

func (m *Manager) StartAsyncChat(slug, userText string, ov RuntimeOverrides) {
	ctx, cleanup := m.registerRun(slug)
	go func() {
		defer cleanup()
		_, _ = m.RunLeadChatTurn(ctx, slug, userText, ov)
	}()
}

func (m *Manager) StartAsyncRetry(slug string, ov RuntimeOverrides) {
	ctx, cleanup := m.registerRun(slug)
	go func() {
		defer cleanup()
		_, _ = m.RetryLastTurn(ctx, slug, ov)
	}()
}

func (m *Manager) ClearChat(slug string) (*Blackboard, error) {
	return m.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.ChatHistory = nil
		bb.Quizzes = nil
		bb.Plan = nil
		bb.Subagents = nil
		bb.PromptCommit = nil
		bb.PromptLog = nil
		bb.ContextState = ContextMetrics{}
		return nil
	})
}

func countPendingPatches(patches []SectionPatch) int {
	n := 0
	for _, p := range patches {
		if p.Status == "pending" {
			n++
		}
	}
	return n
}

// buildTurnSummary 在模型没有给出收尾回复（步数/预算用尽）时，
// 用文档树与工具记录拼一份确定性总结，避免只回一句"已完成编排"。
func (m *Manager) buildTurnSummary(slug string, records []ToolCallRecord) string {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return "本轮已结束，但读取工作区失败；请刷新后查看画布。"
	}
	doc := DocumentFromBlackboard(bb)
	var done, empty []string
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			empty = append(empty, s.Title)
			continue
		}
		if len([]rune(s.Content)) < minSectionChars {
			empty = append(empty, s.Title+"（过短，可能被截断）")
			continue
		}
		done = append(done, fmt.Sprintf("%s %d 字", s.Title, s.WordCount))
	}
	var tools []string
	seen := map[string]bool{}
	for _, r := range records {
		if r.Status == "failed" || seen[r.Tool] {
			continue
		}
		seen[r.Tool] = true
		tools = append(tools, toolTitle(r.Tool))
	}
	var sb strings.Builder
	sb.WriteString("本轮已达到步数/预算上限，自动收尾：\n\n")
	if len(tools) > 0 {
		sb.WriteString("- 已执行：" + strings.Join(tools, "、") + "\n")
	}
	if len(done) > 0 {
		sb.WriteString(fmt.Sprintf("- 已成稿 %d 节：%s\n", len(done), strings.Join(done, "；")))
	}
	if len(empty) > 0 {
		sb.WriteString(fmt.Sprintf("- 仍待补 %d 节：%s\n", len(empty), strings.Join(empty, "；")))
	}
	sb.WriteString(fmt.Sprintf("- 全文共 %d 字 / %d 块。", doc.Stats().Words, len(doc.Blocks)))
	if len(empty) > 0 {
		sb.WriteString("\n\n下一步：直接说「继续写 " + empty[0] + "」，或在画布点「生成未完成部分」。")
	}
	return sb.String()
}

func truncateRaw(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}

// trySlashCommand 保留确定性快捷通道，并同步写入计划与子智能体。
// 所有落地执行（调研 / 写作 / 审稿 / 图表）都走 executor 模型。
func (m *Manager) trySlashCommand(ctx context.Context, slug, text string, effProf *profile.WritingProfile, baseReq llm.CallRequest, workerModel string) (bool, string) {
	low := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(low, "/research"):
		q := strings.TrimSpace(text[len("/research"):])
		if q == "" {
			if bb, err := LoadBlackboard(slug); err == nil {
				q = bb.Title
			}
		}
		m.addPlanStep(slug, PlanStep{ID: shortID("plan_research"), Title: "深度文献调研", Kind: "research", Status: "running", Owner: "ResearchSwarm", Detail: q})
		added, err := m.RunDeepResearchSwarm(ctx, slug, q, 6, true, baseReq, workerModel)
		if err != nil {
			return true, "文献调研失败：" + err.Error()
		}
		return true, fmt.Sprintf("已完成主题 **%s** 的多源深度调研与引文滚雪球，共新增 **%d** 篇结构化 PaperCard。", q, added)

	case low == "/draft":
		m.addPlanStep(slug, PlanStep{ID: shortID("plan_draft"), Title: "并行撰写全部章节", Kind: "draft", Status: "running", Owner: "SectionWriterSwarm"})
		res, err := m.RunDocumentWriting(ctx, slug,
			"把论文正文写成完整初稿：先确认结构与论证链，再逐块写；每个数字都必须来自用户材料。",
			"不要改写实验数字；缺数据处标注【待补充】。", nil, nil, *effProf, baseReq, workerModel)
		if err != nil {
			return true, "并行撰写失败：" + err.Error()
		}
		return true, fmt.Sprintf("已通过文档树写作 agent 完成 **%d** 次块写入（%d 步），并同步更新论点-证据图谱、数值一致性检查与引用核验。", res.Applied, res.Steps)

	case low == "/review":
		m.addPlanStep(slug, PlanStep{ID: shortID("plan_review"), Title: "3 视角盲审", Kind: "review", Status: "running", Owner: "ReviewPanel(3)"})
		round, err := m.RunPeerReviewSwarm(ctx, slug, *effProf, baseReq, workerModel)
		if err != nil {
			return true, "审稿面板运行失败：" + err.Error()
		}
		return true, fmt.Sprintf("已完成第 **%d** 轮 3 视角独立审稿。\n\n**Meta Summary**：\n%s", round.Round, round.MetaSummary)

	case low == "/audit":
		m.addPlanStep(slug, PlanStep{ID: shortID("plan_audit"), Title: "数值一致性审计", Kind: "audit", Status: "running", Owner: "ConsistencyAuditor"})
		issues, err := m.RunAuditWorker(slug)
		if err != nil {
			return true, "数值一致性审计失败：" + err.Error()
		}
		return true, fmt.Sprintf("已完成跨章节与原始实验数据的数值一致性审计，发现 **%d** 项潜在数值不一致。", len(issues))

	case strings.HasPrefix(low, "/figure"):
		desc := strings.TrimSpace(text[len("/figure"):])
		if desc == "" {
			desc = "Overall method architecture and pipeline"
		}
		m.addPlanStep(slug, PlanStep{ID: shortID("plan_figure"), Title: "生成学术插图", Kind: "figure", Status: "running", Owner: "FigureDesigner"})
		fig, err := m.RunFigureWorker(ctx, slug, "Paper Architecture", desc, "svg", "method", baseReq, workerModel)
		if err != nil {
			return true, "生成学术插图失败：" + err.Error()
		}
		return true, fmt.Sprintf("已生成学术插图 **%s**（格式 `%s`），可在中栏 **导出** 查看。", fig.Title, fig.Format)
	}
	return false, ""
}
