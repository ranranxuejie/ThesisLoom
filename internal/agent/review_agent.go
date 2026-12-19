package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/rag"
	"thesisloom/internal/tools"
)

const ReviewAgentSystemPrompt = `You are ThesisLoom ReviewVerifierAgent, an evidence-grounded academic reviewer.
Unlike blind text review, you MUST actively verify questionable claims, citations, and cross-chapter consistency using your tools:
- ` + "`verify_citation(doc_id, claim)`" + ` to check ` + "`[cite:doc_id]`" + ` references against the indexed evidence pool
- ` + "`query_knowledge_base(query)`" + ` to retrieve supporting/contradicting evidence
- ` + "`read_draft_section(section_id, line_range)`" + ` to check consistency with other written chapters
When verification is complete, call ` + "`finish`" + ` with a strict JSON object matching:
{
  "passed": boolean,
  "major_summary": string,
  "sections_to_revise": [
    {
      "sub_chapter_id": string,
      "applied_review_guidance_key": string,
      "priority": "high"|"medium"|"low",
      "problem_types": ["logic"|"evidence"|"style"|"terminology"|"structure"|"novelty_alignment"],
      "issues": [{"issue_id": string, "problem": string, "evidence": string, "impact": string, "fix_strategy": string}],
      "rewrite_guidance": {"target": string, "must_keep": [string], "must_add": [string], "style_rules": [string]}
    }
  ]
}`

var jsonDictRe = regexp.MustCompile(`(?s)\{.*\}`)

func extractJSONDict(raw string) map[string]any {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	var obj map[string]any
	if err := json.Unmarshal([]byte(cleaned), &obj); err == nil && obj != nil {
		return obj
	}
	if m := jsonDictRe.FindString(cleaned); m != "" {
		if err := json.Unmarshal([]byte(m), &obj); err == nil && obj != nil {
			return obj
		}
	}
	return nil
}

type ReviewVerifierAgent struct {
	State     tools.DraftStateView
	Retriever *rag.HybridRetriever
	Verifier  *rag.CitationVerifier
	Registry  *tools.ToolRegistry
	LLMCaller LLMCallerFunc
	MaxSteps  int
}

func NewReviewVerifierAgent(state tools.DraftStateView, reg *tools.ToolRegistry, ret *rag.HybridRetriever, ver *rag.CitationVerifier, caller LLMCallerFunc, maxSteps int) *ReviewVerifierAgent {
	if ver == nil && ret != nil {
		ver = rag.NewCitationVerifier(ret, nil, 0.12, nil)
	}
	if reg == nil {
		reg = tools.BuildDefaultRegistry(tools.BuiltinDeps{State: state, Retriever: ret, Verifier: ver})
	}
	if maxSteps < 2 {
		maxSteps = 6
	}
	return &ReviewVerifierAgent{State: state, Retriever: ret, Verifier: ver, Registry: reg, LLMCaller: caller, MaxSteps: maxSteps}
}

func (rv *ReviewVerifierAgent) RunForMajor(
	ctx context.Context,
	majorID, majorTitle string,
	majorSections []map[string]any,
	reviewFocus string,
	selectedRules []map[string]any,
	language, model string,
	ledger *ctxeng.ConstraintLedger,
) map[string]any {
	if language == "" {
		language = "English"
	}
	if model == "" {
		model = "DeepSeek-V4.1-Flash"
	}
	if ledger == nil {
		ledger = ctxeng.NewConstraintLedger()
	}
	validIDs := make(map[string]bool)
	for _, s := range majorSections {
		if sid := strings.TrimSpace(fmt.Sprintf("%v", s["sub_chapter_id"])); sid != "" && sid != "<nil>" {
			validIDs[sid] = true
		}
	}
	preCitationReports := make(map[string]map[string]any)
	var ghostAlerts []string
	if rv.Verifier != nil {
		for _, s := range majorSections {
			sid := strings.TrimSpace(fmt.Sprintf("%v", s["sub_chapter_id"]))
			content := fmt.Sprintf("%v", s["content"])
			rep := rv.Verifier.VerifyText(content, sid, false)
			preCitationReports[sid] = rep.ToMap()
			if !rep.Passed {
				ghostAlerts = append(ghostAlerts, fmt.Sprintf("Section %s: %s", sid, rep.RepairInstructions))
			}
		}
	}
	harness := NewAgentHarness(BudgetConfig{
		MaxSteps: rv.MaxSteps, MaxWallTimeSeconds: 180.0, MaxTokens: 60000,
		MaxCostUSD: 2.0, ToolFailureThreshold: 3, GlobalFailureThreshold: 4,
	}, "", nil)
	loop := NewAgentLoop(
		rv.Registry, tools.NewToolExecutor(rv.Registry, 4), harness, ledger, nil,
		rv.LLMCaller, model, "reviewing",
		[]string{"verify_citation", "query_knowledge_base", "read_draft_section", "read_local_note"},
		"review_verifier_major_"+majorID,
	)

	sectionsCompact := make([]map[string]any, 0, len(majorSections))
	for _, s := range majorSections {
		c := fmt.Sprintf("%v", s["content"])
		if len(c) > 4500 {
			c = c[:4500]
		}
		sectionsCompact = append(sectionsCompact, map[string]any{
			"sub_chapter_id":  s["sub_chapter_id"],
			"title":           s["title"],
			"citations_found": rag.ExtractCitations(fmt.Sprintf("%v", s["content"])),
			"content":         c,
		})
	}
	alertsJSON, _ := json.Marshal(ghostAlerts)
	rulesJSON, _ := json.Marshal(selectedRules)
	if len(rulesJSON) > 2000 {
		rulesJSON = rulesJSON[:2000]
	}
	secJSON, _ := json.MarshalIndent(sectionsCompact, "", "  ")
	userTask := fmt.Sprintf(
		"Major Chapter: %s %s\nLanguage: %s\nReview Focus: %s\nDeterministic Pre-Audit Citation Alerts:\n%s\nReview Guidance Rules:\n%s\nMajor Chapter Sections:\n%s\nUse tools to verify citations, check knowledge base facts, or read related draft sections, then call `finish` with the review JSON.",
		majorID, majorTitle, language, reviewFocus, string(alertsJSON), string(rulesJSON), string(secJSON),
	)

	verifier := func(answer string, observations []map[string]any) (bool, string) {
		parsed := extractJSONDict(answer)
		if parsed == nil {
			return false, "Review output must be a valid JSON object containing passed, major_summary, sections_to_revise."
		}
		revs, ok := parsed["sections_to_revise"].([]any)
		if !ok {
			if _, okEmpty := parsed["sections_to_revise"]; okEmpty {
				return false, "sections_to_revise must be a JSON array."
			}
			revs = nil
		}
		for _, item := range revs {
			if im, ok := item.(map[string]any); ok {
				sid := strings.TrimSpace(fmt.Sprintf("%v", im["sub_chapter_id"]))
				if sid != "" && sid != "<nil>" && len(validIDs) > 0 && !validIDs[sid] {
					var keys []string
					for k := range validIDs {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					return false, fmt.Sprintf("Invalid sub_chapter_id '%s'; must be one of %v.", sid, keys)
				}
			}
		}
		return true, ""
	}

	runRes := loop.Run(ctx, ReviewAgentSystemPrompt, userTask, verifier)
	parsed := extractJSONDict(runRes.FinalOutput)
	if parsed == nil {
		sum := runRes.Summary
		if sum == "" {
			sum = fmt.Sprintf("Review completed (%s).", runRes.Status)
		}
		parsed = map[string]any{
			"passed": len(ghostAlerts) == 0, "major_summary": sum, "sections_to_revise": []any{},
		}
	}
	if len(ghostAlerts) > 0 {
		if existing, _ := parsed["sections_to_revise"].([]any); len(existing) == 0 {
			parsed["passed"] = false
			var injected []any
			for sid, repMap := range preCitationReports {
				if pOK, _ := repMap["passed"].(bool); !pOK {
					injected = append(injected, map[string]any{
						"sub_chapter_id": sid, "applied_review_guidance_key": "overall_review",
						"priority": "high", "problem_types": []string{"evidence"},
						"issues": []map[string]any{{
							"issue_id": "cite_" + sid, "problem": "Ghost or unfaithful citation detected by deterministic CitationVerifier.",
							"evidence": repMap["repair_instructions"], "impact": "Undermines factual reliability of the paper.",
							"fix_strategy": repMap["repair_instructions"],
						}},
						"rewrite_guidance": map[string]any{
							"target": "Resolve all ghost/unfaithful citations using verified evidence.",
							"must_keep": []string{"Verified claims and section structure"},
							"must_add": []string{"Valid [cite:doc_id] references from indexed knowledge base"},
							"style_rules": []string{"No fabricated references or numbers"},
						},
					})
				}
			}
			parsed["sections_to_revise"] = injected
		}
	}
	return map[string]any{
		"status": runRes.Status, "review": parsed, "citation_reports": preCitationReports,
		"steps": runRes.Steps, "harness_summary": runRes.HarnessSummary,
	}
}
