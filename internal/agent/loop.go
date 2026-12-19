package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/llm"
	"thesisloom/internal/observability"
	"thesisloom/internal/tools"
)

var FinishToolSchema = map[string]any{
	"type": "function",
	"function": map[string]any{
		"name":        "finish",
		"description": "Call this tool when you have gathered sufficient verified evidence and are ready to deliver the final structured result.",
		"parameters": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"answer":  map[string]any{"type": "string", "description": "Final synthesized answer or JSON payload."},
				"summary": map[string]any{"type": "string", "description": "Brief summary of evidence gathered and verification performed."},
			},
			"required":             []string{"answer"},
			"additionalProperties": false,
		},
	},
}

type AgentRunResult struct {
	Status            string           `json:"status"`
	FinalOutput       string           `json:"final_output"`
	Summary           string           `json:"summary"`
	Steps             int              `json:"steps"`
	ToolObservations  []map[string]any `json:"tool_observations"`
	HarnessSummary    map[string]any   `json:"harness_summary"`
	Compactions       int              `json:"compactions"`
	VerifierFeedback  []string         `json:"verifier_feedback"`
	TerminationReason string           `json:"termination_reason"`
}

type LLMCallerFunc func(ctx context.Context, messages []map[string]any, toolDefs []map[string]any, model string) (*llm.LLMResponse, error)
type VerifierFunc func(answer string, observations []map[string]any) (bool, string)

type AgentLoop struct {
	Registry         *tools.ToolRegistry
	Executor         *tools.ToolExecutor
	Harness          *AgentHarness
	Ledger           *ctxeng.ConstraintLedger
	Compactor        *ctxeng.ContextCompactor
	LLMCaller        LLMCallerFunc
	Model            string
	Stage            string
	AllowedToolNames []string
	Name             string
}

func NewAgentLoop(reg *tools.ToolRegistry, exec *tools.ToolExecutor, harness *AgentHarness, ledger *ctxeng.ConstraintLedger, compactor *ctxeng.ContextCompactor, caller LLMCallerFunc, model, stage string, allowed []string, name string) *AgentLoop {
	if exec == nil {
		exec = tools.NewToolExecutor(reg, 4)
	}
	if harness == nil {
		harness = NewAgentHarness(DefaultBudgetConfig(), "", nil)
	}
	if ledger == nil {
		ledger = ctxeng.NewConstraintLedger()
	}
	if compactor == nil {
		compactor = ctxeng.NewContextCompactor(16000, 0.65, 4, nil)
	}
	if model == "" {
		model = "DeepSeek-V4.1-Flash"
	}
	if name == "" {
		name = "agent_loop"
	}
	return &AgentLoop{
		Registry: reg, Executor: exec, Harness: harness, Ledger: ledger,
		Compactor: compactor, LLMCaller: caller, Model: model, Stage: stage,
		AllowedToolNames: allowed, Name: name,
	}
}

func (l *AgentLoop) buildToolsPayload(queryHint string) []map[string]any {
	specs := l.Registry.ListSpecs(l.Stage, l.AllowedToolNames, queryHint, 0)
	out := make([]map[string]any, 0, len(specs)+1)
	for _, sp := range specs {
		if !l.Harness.IsToolDisabled(sp.Name) {
			out = append(out, sp.ToOpenAISchema())
		}
	}
	out = append(out, FinishToolSchema)
	return out
}

func (l *AgentLoop) invokeLLM(ctx context.Context, messages, toolDefs []map[string]any) (*llm.LLMResponse, error) {
	if l.LLMCaller != nil {
		return l.LLMCaller(ctx, messages, toolDefs, l.Model)
	}
	return llm.CallLLM(ctx, llm.CallRequest{
		Messages:   messages,
		Tools:      toolDefs,
		ToolChoice: "auto",
		Model:      l.Model,
		Thinking:   false,
		Node:       l.Name,
	})
}

func (l *AgentLoop) buildDegradedOutput(observations []map[string]any, reason string) string {
	var goodFindings []map[string]any
	for _, o := range observations {
		if ok, _ := o["ok"].(bool); ok {
			prev := fmt.Sprintf("%v", o["serialized_output"])
			if len(prev) > 600 {
				prev = prev[:600]
			}
			goodFindings = append(goodFindings, map[string]any{"tool": o["tool"], "preview": prev})
		}
	}
	validCount := len(goodFindings)
	if len(goodFindings) > 8 {
		goodFindings = goodFindings[len(goodFindings)-8:]
	}
	if goodFindings == nil {
		goodFindings = []map[string]any{}
	}
	b, _ := json.MarshalIndent(map[string]any{
		"degraded": true, "reason": reason,
		"valid_intermediate_count": validCount, "valid_findings": goodFindings,
	}, "", "  ")
	return string(b)
}

func (l *AgentLoop) Run(ctx context.Context, systemPrompt, userTask string, verifier VerifierFunc) AgentRunResult {
	if ctx == nil {
		ctx = context.Background()
	}
	l.Harness.Reset()
	l.Ledger.IngestTextConstraints(userTask)
	messages := []map[string]any{
		{"role": "system", "content": systemPrompt},
		{"role": "system", "content": l.Ledger.RenderPinnedBlock()},
		{"role": "user", "content": userTask},
	}
	observations := []map[string]any{}
	verifierFeedback := []string{}
	compactions := 0

	spanCtx, loopSpan, endSpan := observability.StartSpan(ctx, l.Name, "agent_loop", map[string]any{
		"stage": l.Stage, "model": l.Model,
	})
	var runRes AgentRunResult
	defer func() { endSpan(nil) }()

	hint := userTask
	if len(hint) > 200 {
		hint = hint[:200]
	}

	for {
		if okBudget, budgetReason := l.Harness.CheckBudget(); !okBudget {
			loopSpan.CircuitBreakerTripped = l.Harness.GlobalBreakerTripped
			loopSpan.Attributes["termination_reason"] = budgetReason
			runRes = AgentRunResult{
				Status: "degraded", FinalOutput: l.buildDegradedOutput(observations, budgetReason),
				Summary: "Graceful degradation triggered: " + budgetReason, Steps: l.Harness.StepsTaken,
				ToolObservations: observations, HarnessSummary: l.Harness.Summary(),
				Compactions: compactions, VerifierFeedback: verifierFeedback, TerminationReason: budgetReason,
			}
			return runRes
		}
		var cInfo map[string]any
		messages, cInfo = l.Compactor.Compact(messages, l.Ledger, false)
		if comp, _ := cInfo["compacted"].(bool); comp {
			compactions++
		}

		llmResp, err := l.invokeLLM(spanCtx, messages, l.buildToolsPayload(hint))
		if err != nil {
			l.Harness.RecordStepOutcome(false, err.Error())
			messages = append(messages, map[string]any{
				"role": "user", "content": fmt.Sprintf("[SYSTEM ERROR] LLM call failed: %v. Retry or finish.", err),
			})
			continue
		}
		l.Harness.RecordUsage(llmResp.Usage.InputTokens, llmResp.Usage.OutputTokens, llmResp.CostUSD)

		if len(llmResp.ToolCalls) == 0 {
			cand := strings.TrimSpace(llmResp.Content)
			if verifier != nil {
				if vOK, vMsg := verifier(cand, observations); !vOK {
					verifierFeedback = append(verifierFeedback, vMsg)
					l.Harness.RecordStepOutcome(false, vMsg)
					messages = append(messages,
						map[string]any{"role": "assistant", "content": cand},
						map[string]any{"role": "user", "content": fmt.Sprintf("[VERIFIER REJECTED] %s\nFix the issue or gather missing evidence before finishing.", vMsg)},
					)
					continue
				}
			}
			l.Harness.RecordStepOutcome(true, "")
			loopSpan.Attributes["termination_reason"] = "model_stop"
			return AgentRunResult{
				Status: "finished", FinalOutput: cand, Steps: l.Harness.StepsTaken,
				ToolObservations: observations, HarnessSummary: l.Harness.Summary(),
				Compactions: compactions, VerifierFeedback: verifierFeedback, TerminationReason: "model_stop",
			}
		}

		var stopped bool
		messages, observations, verifierFeedback, stopped, runRes = l.handleToolCallsStep(
			spanCtx, llmResp, messages, observations, verifierFeedback, compactions, verifier, loopSpan,
		)
		if stopped {
			return runRes
		}
	}
}

func (l *AgentLoop) handleToolCallsStep(
	ctx context.Context,
	llmResp *llm.LLMResponse,
	messages, observations []map[string]any,
	verifierFeedback []string,
	compactions int,
	verifier VerifierFunc,
	loopSpan *observability.Span,
) ([]map[string]any, []map[string]any, []string, bool, AgentRunResult) {
	tcDicts := make([]map[string]any, len(llmResp.ToolCalls))
	for i, tc := range llmResp.ToolCalls {
		tcDicts[i] = tc.ToOpenAIDict()
	}
	messages = append(messages, map[string]any{
		"role": "assistant", "content": llmResp.Content, "tool_calls": tcDicts,
	})

	var finishCall *llm.ToolCall
	var toDispatch []tools.CallSpec
	var blockedMsgs []map[string]any
	for i := range llmResp.ToolCalls {
		tc := llmResp.ToolCalls[i]
		if tc.Name == "finish" {
			tcCopy := tc
			finishCall = &tcCopy
			continue
		}
		spec := l.Registry.Get(tc.Name)
		dec := l.Harness.CheckToolCall(tc.Name, tc.Arguments, spec)
		if !dec.Allowed {
			blockedMsgs = append(blockedMsgs, map[string]any{
				"role": "tool", "tool_call_id": tc.ID, "name": tc.Name, "content": dec.CorrectionMessage,
			})
		} else {
			toDispatch = append(toDispatch, tools.CallSpec{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
		}
	}
	messages = append(messages, blockedMsgs...)
	batchRes := l.Executor.ExecuteBatch(ctx, toDispatch)
	stepOK := false
	for _, res := range batchRes {
		l.Harness.RecordToolOutcome(res.ToolName, res.OK, res.Error)
		if res.OK {
			stepOK = true
			l.Ledger.IngestTextConstraints(res.SerializedOutput)
		}
		observations = append(observations, map[string]any{
			"step": l.Harness.StepsTaken + 1, "tool": res.ToolName, "ok": res.OK,
			"error": res.Error, "output": res.Output, "serialized_output": res.SerializedOutput,
		})
		messages = append(messages, res.ToToolMessage())
	}

	if finishCall != nil {
		cand := ""
		if ans, ok := finishCall.Arguments["answer"].(string); ok && strings.TrimSpace(ans) != "" {
			cand = strings.TrimSpace(ans)
		} else {
			cand = strings.TrimSpace(llmResp.Content)
		}
		sumTxt, _ := finishCall.Arguments["summary"].(string)
		if verifier != nil {
			if vOK, vMsg := verifier(cand, observations); !vOK {
				verifierFeedback = append(verifierFeedback, vMsg)
				l.Harness.RecordStepOutcome(false, vMsg)
				messages = append(messages, map[string]any{
					"role": "tool", "tool_call_id": finishCall.ID, "name": "finish",
					"content": fmt.Sprintf("[VERIFIER REJECTED FINISH] %s. Please resolve and call finish again.", vMsg),
				})
				return messages, observations, verifierFeedback, false, AgentRunResult{}
			}
		}
		l.Harness.RecordStepOutcome(true, "")
		loopSpan.Attributes["termination_reason"] = "finish_tool"
		return messages, observations, verifierFeedback, true, AgentRunResult{
			Status: "finished", FinalOutput: cand, Summary: strings.TrimSpace(sumTxt),
			Steps: l.Harness.StepsTaken, ToolObservations: observations,
			HarnessSummary: l.Harness.Summary(), Compactions: compactions,
			VerifierFeedback: verifierFeedback, TerminationReason: "finish_tool",
		}
	}

	errReason := "no_successful_tool_call_in_step"
	if stepOK {
		errReason = ""
	}
	l.Harness.RecordStepOutcome(stepOK, errReason)
	return messages, observations, verifierFeedback, false, AgentRunResult{}
}
