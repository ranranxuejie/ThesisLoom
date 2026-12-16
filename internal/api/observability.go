package api

import (
	"math"
	"sort"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/observability"
	"thesisloom/internal/rag"
)

func BuildTracesPayload(traceID string, limit int) map[string]any {
	if limit < 10 {
		limit = 10
	}
	if limit > 1000 {
		limit = 1000
	}
	spans := observability.ReadTraces("", strings.TrimSpace(traceID), limit)
	summary := observability.SummarizeTraces(spans, strings.TrimSpace(traceID))
	summary["ok"] = true
	return summary
}

func BuildCitationsPayload(ckptData map[string]any) map[string]any {
	rawReports, _ := ckptData["citation_reports"].(map[string]any)
	keys := make([]string, 0, len(rawReports))
	for k := range rawReports {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	sections := []map[string]any{}
	var totalCites, validCites, ghostTotal, unfaithfulTotal, passedCount int
	for _, sid := range keys {
		rep, ok := rawReports[sid].(map[string]any)
		if !ok {
			continue
		}
		tc := toInt(rep["total_citations"])
		vc := toInt(rep["valid_citations"])
		ghosts := toSlice(rep["ghost_citations"])
		unfaithful := toSlice(rep["unfaithful_claims"])
		passed := true
		if p, ok2 := rep["passed"].(bool); ok2 {
			passed = p
		}
		totalCites += tc
		validCites += vc
		ghostTotal += len(ghosts)
		unfaithfulTotal += len(unfaithful)
		if passed {
			passedCount++
		}
		ufClip := unfaithful
		if len(ufClip) > 5 {
			ufClip = ufClip[:5]
		}
		sections = append(sections, map[string]any{
			"section_id":          firstStr(asStr(rep["section_id"]), sid),
			"total_citations":     tc,
			"valid_citations":     vc,
			"ghost_citations":     ghosts,
			"unfaithful_count":    len(unfaithful),
			"unfaithful_claims":   ufClip,
			"grounding_rate":      asFloat(rep["grounding_rate"], 1.0),
			"hallucination_rate":  asFloat(rep["hallucination_rate"], 0.0),
			"passed":              passed,
			"repair_instructions": asStr(rep["repair_instructions"]),
		})
	}
	groundingRate := 1.0
	hallucinationRate := 0.0
	if totalCites > 0 {
		groundingRate = math.Round((float64(validCites)/float64(totalCites))*1e4) / 1e4
		hallucinationRate = math.Round((1.0-groundingRate)*1e4) / 1e4
	}
	return map[string]any{
		"ok":                 true,
		"section_count":      len(sections),
		"passed_sections":    passedCount,
		"total_citations":    totalCites,
		"valid_citations":    validCites,
		"ghost_count":        ghostTotal,
		"unfaithful_count":   unfaithfulTotal,
		"grounding_rate":     groundingRate,
		"hallucination_rate": hallucinationRate,
		"sections":           sections,
	}
}

func BuildContextPayload(ckptData map[string]any) map[string]any {
	if ckptData == nil {
		ckptData = map[string]any{}
	}
	ledger := ctxeng.ConstraintLedgerFromMap(ckptData["constraint_ledger"]).ToMap()
	ltmRules := ctxeng.NewLongTermMemoryStore("", 0.55).ListRules("")
	agentMode := true
	if am, ok := ckptData["agent_mode"].(bool); ok {
		agentMode = am
	}
	return map[string]any{
		"ok":                     true,
		"trace_id":               asStr(ckptData["trace_id"]),
		"agent_mode":             agentMode,
		"rag_doc_count":          toInt(ckptData["rag_doc_count"]),
		"constraint_ledger":      ledger,
		"offloaded_sections":     toSlice(ckptData["offloaded_sections"]),
		"stale_sub_ids":          toSlice(ckptData["stale_sub_ids"]),
		"reconciliation_history": toSlice(ckptData["reconciliation_history"]),
		"agent_run_reports":      toSlice(ckptData["agent_run_reports"]),
		"long_term_memory":       ltmRules,
	}
}

func RunRAGQueryPayload(query string, topK int, sourceType string) map[string]any {
	q := strings.TrimSpace(query)
	if q == "" {
		return map[string]any{"ok": false, "message": "query must not be empty", "results": []any{}}
	}
	if topK < 1 {
		topK = 5
	}
	if topK > 12 {
		topK = 12
	}
	ret := rag.GetProjectRetriever("", false)
	var filters map[string]any
	if strings.TrimSpace(sourceType) != "" {
		filters = map[string]any{"source_type": strings.TrimSpace(sourceType)}
	}
	hits := ret.Search(q, topK, filters, "hybrid", true)
	if hits == nil {
		hits = []rag.RetrievalHit{}
	}
	return map[string]any{
		"ok":          true,
		"query":       q,
		"doc_count":   ret.DocCount(),
		"chunk_count": ret.ChunkCount(),
		"results":     hits,
	}
}

func SaveConfirmedMemoryRule(payload map[string]any, projectName string) map[string]any {
	store := ctxeng.NewLongTermMemoryStore("", 0.55)
	conf, _ := payload["confirmed"].(bool)
	return store.UpsertConfirmedRule(
		asStr(payload["rule_text"]),
		firstStr(asStr(payload["category"]), "semantic_preference"),
		firstStr(asStr(payload["topic_key"]), "general"),
		conf,
		firstStr(asStr(payload["confirmed_by"]), "user"),
		projectName,
	)
}
