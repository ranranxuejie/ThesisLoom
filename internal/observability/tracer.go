package observability

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/paths"
)

type ctxKey string

const (
	traceIDKey ctxKey = "tl_trace_id"
	spanIDKey  ctxKey = "tl_span_id"
)

type Span struct {
	TraceID               string         `json:"trace_id"`
	SpanID                string         `json:"span_id"`
	ParentSpanID          string         `json:"parent_span_id"`
	Name                  string         `json:"name"`
	Kind                  string         `json:"kind"`
	StartTime             string         `json:"start_time"`
	EndTime               string         `json:"end_time"`
	StartMS               float64        `json:"start_ms"`
	EndMS                 float64        `json:"end_ms"`
	LatencyMS             float64        `json:"latency_ms"`
	TTFTMS                float64        `json:"ttft_ms"`
	InputTokens           int            `json:"input_tokens"`
	OutputTokens          int            `json:"output_tokens"`
	CostUSD               float64        `json:"cost_usd"`
	CacheHit              bool           `json:"cache_hit"`
	RetryCount            int            `json:"retry_count"`
	CircuitBreakerTripped bool           `json:"circuit_breaker_tripped"`
	Status                string         `json:"status"`
	Error                 string         `json:"error"`
	Attributes            map[string]any `json:"attributes"`
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func roundFloat(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

type TraceCollector struct {
	mu           sync.Mutex
	fileOverride string
	activeTrace  string
}

var defaultTracer = &TraceCollector{}

func NewTraceCollector(traceFile string) *TraceCollector {
	return &TraceCollector{fileOverride: traceFile}
}

func DefaultTracer() *TraceCollector {
	return defaultTracer
}

func (tc *TraceCollector) resolveFile() string {
	if tc.fileOverride != "" {
		return tc.fileOverride
	}
	return paths.ProjectPath("completed_history", "traces.jsonl")
}

func (tc *TraceCollector) NewTrace(traceID string) string {
	tid := strings.TrimSpace(traceID)
	if tid == "" {
		tid = "tr_" + randomHex(8)
	}
	tc.mu.Lock()
	tc.activeTrace = tid
	tc.mu.Unlock()
	return tid
}

func (tc *TraceCollector) CurrentTraceID(ctx context.Context) string {
	if ctx != nil {
		if v, ok := ctx.Value(traceIDKey).(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	tc.mu.Lock()
	tid := tc.activeTrace
	tc.mu.Unlock()
	if tid == "" {
		return tc.NewTrace("")
	}
	return tid
}

func WithTraceID(ctx context.Context, traceID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	tid := defaultTracer.NewTrace(traceID)
	return context.WithValue(ctx, traceIDKey, tid)
}

func ActiveTraceID(ctx context.Context) string {
	return defaultTracer.CurrentTraceID(ctx)
}

func (tc *TraceCollector) Emit(sp *Span) {
	if sp == nil {
		return
	}
	path := tc.resolveFile()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	data, err := json.Marshal(sp)
	if err != nil {
		return
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(data, '\n'))
	_ = f.Close()
}

func (tc *TraceCollector) StartSpan(ctx context.Context, name, kind string, attrs map[string]any) (context.Context, *Span, func(error)) {
	if ctx == nil {
		ctx = context.Background()
	}
	tid := tc.CurrentTraceID(ctx)
	parentID := ""
	if v, ok := ctx.Value(spanIDKey).(string); ok {
		parentID = v
	}
	sid := "sp_" + randomHex(6)
	if strings.TrimSpace(name) == "" {
		name = "unnamed"
	}
	if strings.TrimSpace(kind) == "" {
		kind = "node"
	}
	attrCopy := make(map[string]any, len(attrs))
	for k, v := range attrs {
		attrCopy[k] = v
	}
	startNow := time.Now()
	startWall := float64(startNow.UnixNano()) / 1e6
	sp := &Span{
		TraceID:      tid,
		SpanID:       sid,
		ParentSpanID: parentID,
		Name:         name,
		Kind:         kind,
		StartTime:    startNow.Format("2006-01-02 15:04:05"),
		StartMS:      roundFloat(startWall, 3),
		Status:       "ok",
		Attributes:   attrCopy,
	}
	childCtx := context.WithValue(context.WithValue(ctx, traceIDKey, tid), spanIDKey, sid)
	var once sync.Once
	endFn := func(err error) {
		once.Do(func() {
			elapsedMS := float64(time.Since(startNow).Microseconds()) / 1000.0
			if err != nil {
				sp.Status = "error"
				sp.Error = err.Error()
			}
			sp.EndTime = time.Now().Format("2006-01-02 15:04:05")
			sp.EndMS = roundFloat(startWall+elapsedMS, 3)
			sp.LatencyMS = roundFloat(elapsedMS, 3)
			tc.Emit(sp)
		})
	}
	return childCtx, sp, endFn
}

func StartSpan(ctx context.Context, name, kind string, attrs map[string]any) (context.Context, *Span, func(error)) {
	return defaultTracer.StartSpan(ctx, name, kind, attrs)
}

func ReadTraces(traceFile, traceID string, limit int) []Span {
	path := strings.TrimSpace(traceFile)
	if path == "" {
		path = defaultTracer.resolveFile()
	}
	if limit < 1 {
		limit = 300
	}
	f, err := os.Open(path)
	if err != nil {
		return []Span{}
	}
	defer f.Close()
	rows := make([]Span, 0)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var sp Span
		if err := json.Unmarshal([]byte(line), &sp); err != nil {
			continue
		}
		if traceID != "" && sp.TraceID != traceID {
			continue
		}
		if sp.Attributes == nil {
			sp.Attributes = map[string]any{}
		}
		rows = append(rows, sp)
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return rows
}

type CostBucket struct {
	Key          string  `json:"key"`
	Count        int     `json:"count"`
	Errors       int     `json:"errors"`
	LatencyMS    float64 `json:"latency_ms"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
}

func SummarizeTraces(spans []Span, traceID string) map[string]any {
	filtered := make([]Span, 0, len(spans))
	for _, s := range spans {
		if traceID == "" || s.TraceID == traceID {
			filtered = append(filtered, s)
		}
	}
	traceIDs := make([]string, 0)
	seen := map[string]bool{}
	var totalIn, totalOut, errCount, retryTotal, breakerTrips int
	var totalCost, totalLat float64
	byKind := map[string]*CostBucket{}
	byName := map[string]*CostBucket{}
	for _, s := range filtered {
		if s.TraceID != "" && !seen[s.TraceID] {
			seen[s.TraceID] = true
			traceIDs = append(traceIDs, s.TraceID)
		}
		totalIn += s.InputTokens
		totalOut += s.OutputTokens
		totalCost += s.CostUSD
		totalLat += s.LatencyMS
		retryTotal += s.RetryCount
		if s.Status != "ok" {
			errCount++
		}
		if s.CircuitBreakerTripped {
			breakerTrips++
		}
		for _, pair := range []struct {
			m map[string]*CostBucket
			k string
		}{{byKind, nonEmpty(s.Kind, "node")}, {byName, nonEmpty(s.Name, "unnamed")}} {
			b, ok := pair.m[pair.k]
			if !ok {
				b = &CostBucket{Key: pair.k}
				pair.m[pair.k] = b
			}
			b.Count++
			if s.Status != "ok" {
				b.Errors++
			}
			b.LatencyMS = roundFloat(b.LatencyMS+s.LatencyMS, 2)
			b.InputTokens += s.InputTokens
			b.OutputTokens += s.OutputTokens
			b.CostUSD = roundFloat(b.CostUSD+s.CostUSD, 6)
		}
	}
	return buildTraceSummaryPayload(traceIDs, filtered, totalIn, totalOut, totalCost, totalLat, errCount, retryTotal, breakerTrips, byKind, byName)
}

func nonEmpty(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return v
}

func buildTraceSummaryPayload(
	traceIDs []string,
	filtered []Span,
	totalIn, totalOut int,
	totalCost, totalLat float64,
	errCount, retryTotal, breakerTrips int,
	byKind, byName map[string]*CostBucket,
) map[string]any {
	nameList := make([]CostBucket, 0, len(byName))
	for _, v := range byName {
		nameList = append(nameList, *v)
	}
	sort.Slice(nameList, func(i, j int) bool {
		if nameList[i].CostUSD != nameList[j].CostUSD {
			return nameList[i].CostUSD > nameList[j].CostUSD
		}
		return nameList[i].InputTokens > nameList[j].InputTokens
	})
	topCost := nameList
	if len(topCost) > 10 {
		topCost = topCost[:10]
	}
	latList := append([]CostBucket(nil), nameList...)
	sort.Slice(latList, func(i, j int) bool {
		return latList[i].LatencyMS > latList[j].LatencyMS
	})
	if len(latList) > 10 {
		latList = latList[:10]
	}
	if len(traceIDs) > 20 {
		traceIDs = traceIDs[len(traceIDs)-20:]
	}
	activeTID := ""
	if len(traceIDs) > 0 {
		activeTID = traceIDs[len(traceIDs)-1]
	}
	recentSpans := filtered
	if len(recentSpans) > 200 {
		recentSpans = recentSpans[len(recentSpans)-200:]
	}
	return map[string]any{
		"trace_ids":             traceIDs,
		"active_trace_id":       activeTID,
		"span_count":            len(filtered),
		"total_input_tokens":    totalIn,
		"total_output_tokens":   totalOut,
		"total_cost_usd":        roundFloat(totalCost, 6),
		"total_latency_ms":      roundFloat(totalLat, 2),
		"error_count":           errCount,
		"retry_total":           retryTotal,
		"circuit_breaker_trips": breakerTrips,
		"by_kind":               byKind,
		"top_by_cost":           topCost,
		"top_by_latency":        latList,
		"spans":                 recentSpans,
	}
}
