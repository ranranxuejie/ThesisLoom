package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/tools"
)

type BudgetConfig struct {
	MaxSteps               int
	MaxWallTimeSeconds     float64
	MaxTokens              int
	MaxCostUSD             float64
	ToolFailureThreshold   int
	GlobalFailureThreshold int
}

func DefaultBudgetConfig() BudgetConfig {
	return BudgetConfig{
		MaxSteps:               8,
		MaxWallTimeSeconds:     180.0,
		MaxTokens:              80000,
		MaxCostUSD:             2.0,
		ToolFailureThreshold:   3,
		GlobalFailureThreshold: 4,
	}
}

type GuardDecision struct {
	Allowed           bool
	Reason            string
	CorrectionMessage string
	Code              string
}

func CanonicalCallFingerprint(toolName string, arguments map[string]any) string {
	b, err := json.Marshal(arguments)
	if err != nil {
		b = []byte(fmt.Sprintf("%v", arguments))
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%s::%s", strings.TrimSpace(toolName), hex.EncodeToString(sum[:])[:16])
}

type AgentHarness struct {
	Budget                  BudgetConfig
	ProjectRoot             string
	HITLApprover            func(toolName string, args map[string]any) bool
	StartedAt               time.Time
	StepsTaken              int
	TokensUsed              int
	CostUsedUSD             float64
	fingerprintHistory      []string
	toolConsecutiveFailures map[string]int
	disabledTools           map[string]bool
	globalConsecutiveFails  int
	GlobalBreakerTripped    bool
	BreakerReason           string
	Interceptions           []map[string]any
}

func NewAgentHarness(budget BudgetConfig, projectRoot string, approver func(string, map[string]any) bool) *AgentHarness {
	if budget.MaxSteps <= 0 {
		budget = DefaultBudgetConfig()
	}
	if budget.ToolFailureThreshold <= 0 {
		budget.ToolFailureThreshold = 3
	}
	if budget.GlobalFailureThreshold <= 0 {
		budget.GlobalFailureThreshold = 4
	}
	return &AgentHarness{
		Budget:                  budget,
		ProjectRoot:             projectRoot,
		HITLApprover:            approver,
		StartedAt:               time.Now(),
		toolConsecutiveFailures: make(map[string]int),
		disabledTools:           make(map[string]bool),
	}
}

func (h *AgentHarness) Reset() {
	h.StartedAt = time.Now()
	h.StepsTaken = 0
	h.TokensUsed = 0
	h.CostUsedUSD = 0
	h.fingerprintHistory = nil
	h.toolConsecutiveFailures = make(map[string]int)
	h.disabledTools = make(map[string]bool)
	h.globalConsecutiveFails = 0
	h.GlobalBreakerTripped = false
	h.BreakerReason = ""
	h.Interceptions = nil
}

func (h *AgentHarness) RecordUsage(inTok, outTok int, costUSD float64) {
	if inTok > 0 {
		h.TokensUsed += inTok
	}
	if outTok > 0 {
		h.TokensUsed += outTok
	}
	if costUSD > 0 {
		h.CostUsedUSD = math.Round((h.CostUsedUSD+costUSD)*1e6) / 1e6
	}
}

func (h *AgentHarness) CheckBudget() (bool, string) {
	elapsed := time.Since(h.StartedAt).Seconds()
	if h.StepsTaken >= h.Budget.MaxSteps {
		return false, fmt.Sprintf("max_steps budget reached (%d/%d)", h.StepsTaken, h.Budget.MaxSteps)
	}
	if elapsed >= h.Budget.MaxWallTimeSeconds {
		return false, fmt.Sprintf("max_wall_time budget reached (%.1fs/%.1fs)", elapsed, h.Budget.MaxWallTimeSeconds)
	}
	if h.TokensUsed >= h.Budget.MaxTokens {
		return false, fmt.Sprintf("max_tokens budget reached (%d/%d)", h.TokensUsed, h.Budget.MaxTokens)
	}
	if h.CostUsedUSD >= h.Budget.MaxCostUSD {
		return false, fmt.Sprintf("max_cost_usd budget reached ($%.4f/$%.4f)", h.CostUsedUSD, h.Budget.MaxCostUSD)
	}
	if h.GlobalBreakerTripped {
		return false, fmt.Sprintf("global_circuit_breaker_tripped (%s)", h.BreakerReason)
	}
	return true, ""
}

func (h *AgentHarness) recordInterception(code, toolName, reason string) GuardDecision {
	h.Interceptions = append(h.Interceptions, map[string]any{
		"step": h.StepsTaken, "code": code, "tool": toolName, "reason": reason,
	})
	return GuardDecision{
		Allowed: false,
		Reason:  reason,
		Code:    code,
		CorrectionMessage: fmt.Sprintf(
			"[HARNESS GUARD: %s] Blocked call to '%s': %s. Do NOT repeat the same action. Change query/parameters, use a different tool, or call 'finish' to converge.",
			code, toolName, reason,
		),
	}
}

func (h *AgentHarness) CheckToolCall(toolName string, args map[string]any, spec *tools.ToolSpec) GuardDecision {
	if h.GlobalBreakerTripped {
		return h.recordInterception("global_breaker", toolName, h.BreakerReason)
	}
	if h.disabledTools[toolName] {
		return h.recordInterception(
			"tool_disabled", toolName,
			fmt.Sprintf("Tool '%s' was disabled by circuit breaker after %d consecutive failures.", toolName, h.Budget.ToolFailureThreshold),
		)
	}
	if spec != nil && (spec.Permission == tools.PermissionWrite || spec.Permission == tools.PermissionHighRiskWrite) {
		for _, pk := range []string{"path", "file_path", "target_path", "output_path"} {
			if rawP, ok := args[pk]; ok && rawP != nil && fmt.Sprintf("%v", rawP) != "" {
				if _, err := tools.ResolveSandboxedProjectPath(fmt.Sprintf("%v", rawP), h.ProjectRoot); err != nil {
					return h.recordInterception("sandbox_denied", toolName, err.Error())
				}
			}
		}
		if spec.Permission == tools.PermissionHighRiskWrite {
			if h.HITLApprover == nil || !h.HITLApprover(toolName, args) {
				return h.recordInterception("hitl_required", toolName, fmt.Sprintf("High-risk write tool '%s' requires explicit HITL approval.", toolName))
			}
		}
	}
	fp := CanonicalCallFingerprint(toolName, args)
	n := len(h.fingerprintHistory)
	if n >= 1 && h.fingerprintHistory[n-1] == fp {
		return h.recordInterception("duplicate", toolName, fmt.Sprintf("Identical tool call fingerprint '%s' repeated consecutively.", fp))
	}
	if n >= 3 && h.fingerprintHistory[n-3] == h.fingerprintHistory[n-1] && h.fingerprintHistory[n-2] == fp && h.fingerprintHistory[n-1] != fp {
		return h.recordInterception("oscillation", toolName, fmt.Sprintf("Ping-pong oscillation pattern (A->B->A->B) detected on '%s'.", toolName))
	}
	h.fingerprintHistory = append(h.fingerprintHistory, fp)
	return GuardDecision{Allowed: true, Code: "ok"}
}

func (h *AgentHarness) RecordToolOutcome(toolName string, ok bool, errMsg string) {
	_ = errMsg
	if ok {
		h.toolConsecutiveFailures[toolName] = 0
		return
	}
	cnt := h.toolConsecutiveFailures[toolName] + 1
	h.toolConsecutiveFailures[toolName] = cnt
	if cnt >= h.Budget.ToolFailureThreshold {
		h.disabledTools[toolName] = true
	}
}

func (h *AgentHarness) RecordStepOutcome(stepHadProgress bool, errMsg string) {
	h.StepsTaken++
	if stepHadProgress {
		h.globalConsecutiveFails = 0
		return
	}
	h.globalConsecutiveFails++
	if h.globalConsecutiveFails >= h.Budget.GlobalFailureThreshold {
		h.GlobalBreakerTripped = true
		reason := fmt.Sprintf("Global circuit breaker tripped after %d consecutive failed steps", h.globalConsecutiveFails)
		if errMsg != "" {
			reason += ": " + errMsg
		}
		h.BreakerReason = reason
	}
}

func (h *AgentHarness) IsToolDisabled(toolName string) bool { return h.disabledTools[toolName] }

func (h *AgentHarness) Summary() map[string]any {
	disabled := make([]string, 0, len(h.disabledTools))
	for k := range h.disabledTools {
		disabled = append(disabled, k)
	}
	sort.Strings(disabled)
	ints := h.Interceptions
	if ints == nil {
		ints = []map[string]any{}
	}
	return map[string]any{
		"steps_taken":            h.StepsTaken,
		"tokens_used":            h.TokensUsed,
		"cost_used_usd":          h.CostUsedUSD,
		"elapsed_seconds":        math.Round(time.Since(h.StartedAt).Seconds()*1000) / 1000,
		"disabled_tools":         disabled,
		"global_breaker_tripped": h.GlobalBreakerTripped,
		"breaker_reason":         h.BreakerReason,
		"interception_count":     len(ints),
		"interceptions":          ints,
	}
}
