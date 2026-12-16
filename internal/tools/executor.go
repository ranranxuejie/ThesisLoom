package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/observability"
)

type ToolExecutionResult struct {
	ToolCallID       string  `json:"tool_call_id"`
	ToolName         string  `json:"tool_name"`
	OK               bool    `json:"ok"`
	Output           any     `json:"output"`
	SerializedOutput string  `json:"serialized_output"`
	Error            string  `json:"error"`
	ErrorType        string  `json:"error_type"`
	Retries          int     `json:"retries"`
	LatencyMS        float64 `json:"latency_ms"`
	Truncated        bool    `json:"truncated"`
}

func (r ToolExecutionResult) ToToolMessage() map[string]any {
	return map[string]any{
		"role":         "tool",
		"tool_call_id": r.ToolCallID,
		"name":         r.ToolName,
		"content":      r.SerializedOutput,
	}
}

func TruncateAndCleanOutput(raw any, maxChars int) (string, bool) {
	var text string
	if s, ok := raw.(string); ok {
		text = strings.TrimSpace(s)
	} else if b, err := json.MarshalIndent(raw, "", "  "); err == nil {
		text = strings.TrimSpace(string(b))
	} else {
		text = strings.TrimSpace(fmt.Sprintf("%v", raw))
	}
	text = strings.ReplaceAll(text, "\x00", "")
	limit := maxChars
	if limit < 256 {
		limit = 256
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text, false
	}
	head := int(float64(limit) * 0.78)
	tail := limit - head - 96
	if tail < 80 {
		tail = 80
	}
	omitted := len(runes) - head - tail
	if omitted < 0 {
		omitted = 0
	}
	clipped := fmt.Sprintf(
		"%s\n\n... [TRUNCATED %d chars to protect context window; use narrower query/line_range for exact lines] ...\n\n%s",
		string(runes[:head]),
		omitted,
		string(runes[len(runes)-tail:]),
	)
	return clipped, true
}

type ToolExecutor struct {
	Registry              *ToolRegistry
	MaxConcurrency        int
	MaxRetries            int
	BaseBackoff           time.Duration
	DefaultMaxOutputChars int
}

func NewToolExecutor(reg *ToolRegistry, maxConcurrency int) *ToolExecutor {
	if maxConcurrency < 1 {
		maxConcurrency = 4
	}
	return &ToolExecutor{
		Registry:              reg,
		MaxConcurrency:        maxConcurrency,
		MaxRetries:            2,
		BaseBackoff:           400 * time.Millisecond,
		DefaultMaxOutputChars: 6000,
	}
}

func (e *ToolExecutor) runWithTimeout(ctx context.Context, spec *ToolSpec, args map[string]any) (any, error) {
	timeout := spec.TimeoutDuration()
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type resPair struct {
		out any
		err error
	}
	ch := make(chan resPair, 1)
	go func() {
		out, err := spec.Handler(tctx, args)
		ch <- resPair{out, err}
	}()
	select {
	case rp := <-ch:
		return rp.out, rp.err
	case <-tctx.Done():
		return nil, fmt.Errorf("Tool '%s' timed out after %.1fs: %w", spec.Name, timeout.Seconds(), context.DeadlineExceeded)
	}
}

func (e *ToolExecutor) ExecuteOne(ctx context.Context, toolName string, arguments map[string]any, toolCallID string) ToolExecutionResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if arguments == nil {
		arguments = map[string]any{}
	}
	t0 := time.Now()
	spec := e.Registry.Get(toolName)
	if spec == nil {
		avail := make([]string, 0)
		for _, s := range e.Registry.ListSpecs("", nil, "", 0) {
			avail = append(avail, s.Name)
		}
		payload := map[string]any{
			"ok": false, "error_type": "tool_not_found", "tool": toolName,
			"hint": fmt.Sprintf("Tool '%s' is not registered. Available: %v", toolName, avail),
		}
		ser, _ := TruncateAndCleanOutput(payload, e.DefaultMaxOutputChars)
		return ToolExecutionResult{
			ToolCallID: toolCallID, ToolName: toolName, OK: false, Output: payload,
			SerializedOutput: ser, Error: "Unknown tool: " + toolName, ErrorType: "tool_not_found",
			LatencyMS: round2MS(time.Since(t0)),
		}
	}
	if valid, errs := ValidateJSONSchema(arguments, spec.Parameters, "$"); !valid {
		hint := BuildSchemaCorrectionHint(spec.Name, errs, spec.Parameters)
		maxCh := spec.MaxOutputChars
		if maxCh <= 0 {
			maxCh = e.DefaultMaxOutputChars
		}
		ser, _ := TruncateAndCleanOutput(hint, maxCh)
		return ToolExecutionResult{
			ToolCallID: toolCallID, ToolName: spec.Name, OK: false, Output: hint,
			SerializedOutput: ser, Error: strings.Join(errs, "; "), ErrorType: "schema_validation_error",
			LatencyMS: round2MS(time.Since(t0)),
		}
	}
	return e.executeWithRetries(ctx, spec, arguments, toolCallID, t0)
}

func (e *ToolExecutor) executeWithRetries(ctx context.Context, spec *ToolSpec, arguments map[string]any, toolCallID string, t0 time.Time) ToolExecutionResult {
	attempts := 1
	if spec.Permission == PermissionReadOnly && spec.Idempotent {
		attempts += e.MaxRetries
	}
	retriesUsed := 0
	var lastErr error
	spanCtx, sp, endSpan := observability.StartSpan(ctx, "tool:"+spec.Name, "tool", map[string]any{
		"permission": string(spec.Permission),
		"idempotent": spec.Idempotent,
	})
	for attempt := 1; attempt <= attempts; attempt++ {
		rawOut, err := e.runWithTimeout(spanCtx, spec, arguments)
		if err == nil {
			maxCh := spec.MaxOutputChars
			if maxCh <= 0 {
				maxCh = e.DefaultMaxOutputChars
			}
			ser, truncated := TruncateAndCleanOutput(rawOut, maxCh)
			sp.RetryCount = retriesUsed
			sp.Attributes["truncated"] = truncated
			endSpan(nil)
			return ToolExecutionResult{
				ToolCallID: toolCallID, ToolName: spec.Name, OK: true, Output: rawOut,
				SerializedOutput: ser, Retries: retriesUsed, LatencyMS: round2MS(time.Since(t0)), Truncated: truncated,
			}
		}
		lastErr = err
		if attempt < attempts {
			retriesUsed++
			backoff := e.BaseBackoff * time.Duration(1<<(attempt-1))
			if backoff > 0 {
				time.Sleep(backoff)
			}
		}
	}
	sp.RetryCount = retriesUsed
	endSpan(lastErr)
	errType := "execution_error"
	if errors.Is(lastErr, context.DeadlineExceeded) {
		errType = "timeout"
	}
	errPayload := map[string]any{
		"ok": false, "error_type": errType, "tool": spec.Name, "error": lastErr.Error(), "retries": retriesUsed,
	}
	ser, _ := TruncateAndCleanOutput(errPayload, e.DefaultMaxOutputChars)
	return ToolExecutionResult{
		ToolCallID: toolCallID, ToolName: spec.Name, OK: false, Output: errPayload,
		SerializedOutput: ser, Error: lastErr.Error(), ErrorType: errType,
		Retries: retriesUsed, LatencyMS: round2MS(time.Since(t0)),
	}
}

type CallSpec struct {
	ID        string
	Name      string
	Arguments map[string]any
}

func (e *ToolExecutor) ExecuteBatch(ctx context.Context, calls []CallSpec) []ToolExecutionResult {
	if len(calls) == 0 {
		return nil
	}
	if len(calls) == 1 {
		return []ToolExecutionResult{e.ExecuteOne(ctx, calls[0].Name, calls[0].Arguments, calls[0].ID)}
	}
	results := make([]ToolExecutionResult, len(calls))
	var readIdx, writeIdx []int
	for i, c := range calls {
		sp := e.Registry.Get(c.Name)
		if sp != nil && sp.Permission == PermissionReadOnly {
			readIdx = append(readIdx, i)
		} else {
			writeIdx = append(writeIdx, i)
		}
	}
	if len(readIdx) > 0 {
		sem := make(chan struct{}, e.MaxConcurrency)
		var wg sync.WaitGroup
		for _, idx := range readIdx {
			wg.Add(1)
			go func(pos int) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				c := calls[pos]
				results[pos] = e.ExecuteOne(ctx, c.Name, c.Arguments, c.ID)
			}(idx)
		}
		wg.Wait()
	}
	for _, idx := range writeIdx {
		c := calls[idx]
		results[idx] = e.ExecuteOne(ctx, c.Name, c.Arguments, c.ID)
	}
	return results
}

func round2MS(d time.Duration) float64 {
	return math.Round(float64(d.Microseconds())/10.0) / 100.0
}
