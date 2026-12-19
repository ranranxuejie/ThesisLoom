package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/rag"
	"thesisloom/internal/tools"
)

const ResearchAgentSystemPrompt = `You are ThesisLoom ResearchAgent, an autonomous academic literature researcher.
Your goal is to perform iterative multi-round literature discovery (up to 3 query rounds):
1. Run initial searches using search_openalex / search_semantic_scholar / search_core (and query_knowledge_base for local notes).
2. Inspect returned titles & abstracts, identify coverage gaps (missing baselines, recent years, conflicting views, or methodology details), and issue targeted follow-up queries.
3. Once you have sufficient diverse, verified papers, call the ` + "`finish`" + ` tool with a concise structured literature synthesis & identified research gaps (citing retrieved titles/years).
Rules:
- Never fabricate papers or URLs.
- Do not repeat identical queries.
- Prefer issuing 2-3 complementary queries per round.`

type ResearchAgent struct {
	State     tools.DraftStateView
	Retriever *rag.HybridRetriever
	Registry  *tools.ToolRegistry
	LLMCaller LLMCallerFunc
	MaxRounds int
	MaxSteps  int
}

func NewResearchAgent(state tools.DraftStateView, reg *tools.ToolRegistry, ret *rag.HybridRetriever, caller LLMCallerFunc, maxRounds, maxSteps int) *ResearchAgent {
	if reg == nil {
		reg = tools.BuildDefaultRegistry(tools.BuiltinDeps{State: state, Retriever: ret})
	}
	if maxRounds < 1 {
		maxRounds = 3
	}
	if maxSteps < 2 {
		maxSteps = 6
	}
	return &ResearchAgent{State: state, Retriever: ret, Registry: reg, LLMCaller: caller, MaxRounds: maxRounds, MaxSteps: maxSteps}
}

func CollectPapersFromObservations(observations []map[string]any, totalLimit int) []map[string]any {
	var merged []map[string]any
	seen := make(map[string]bool)
	for _, obs := range observations {
		if ok, _ := obs["ok"].(bool); !ok {
			continue
		}
		outMap, _ := obs["output"].(map[string]any)
		if outMap == nil {
			continue
		}
		papersRaw, _ := outMap["papers"].([]map[string]any)
		var papers []map[string]any
		if papersRaw != nil {
			papers = papersRaw
		} else if anySlice, ok := outMap["papers"].([]any); ok {
			for _, it := range anySlice {
				if pm, ok2 := it.(map[string]any); ok2 {
					papers = append(papers, pm)
				}
			}
		}
		for _, p := range papers {
			title := strings.TrimSpace(fmt.Sprintf("%v", p["title"]))
			urlStr := strings.TrimSpace(fmt.Sprintf("%v", p["url"]))
			if title == "" || title == "<nil>" || strings.EqualFold(title, "N/A") {
				continue
			}
			key := strings.ToLower(urlStr) + "||" + strings.ToLower(title)
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, p)
			if totalLimit > 0 && len(merged) >= totalLimit {
				return merged
			}
		}
	}
	return merged
}

func (ra *ResearchAgent) Run(
	ctx context.Context,
	topic string,
	initialQueries []string,
	existingMaterial, userRequirements, language, model string,
	totalLimit int,
	ledger *ctxeng.ConstraintLedger,
) map[string]any {
	if language == "" {
		language = "English"
	}
	if model == "" {
		model = "DeepSeek-V4.1-Flash"
	}
	if totalLimit <= 0 {
		totalLimit = 20
	}
	if ledger == nil {
		ledger = ctxeng.NewConstraintLedger()
	}
	if topic != "" && ledger.CoreThesis == "" {
		ledger.CoreThesis = topic
	}
	budget := BudgetConfig{
		MaxSteps: ra.MaxSteps, MaxWallTimeSeconds: 180.0, MaxTokens: 60000,
		MaxCostUSD: 2.0, ToolFailureThreshold: 3, GlobalFailureThreshold: 4,
	}
	harness := NewAgentHarness(budget, "", nil)
	loop := NewAgentLoop(
		ra.Registry,
		tools.NewToolExecutor(ra.Registry, 4),
		harness,
		ledger,
		nil,
		ra.LLMCaller,
		model,
		"pre_research",
		[]string{"search_openalex", "search_semantic_scholar", "search_core", "read_local_note", "query_knowledge_base"},
		"research_agent",
	)
	qHint, _ := json.Marshal(initialQueries)
	topicDisp := topic
	if topicDisp == "" {
		topicDisp = "(infer from material)"
	}
	reqClip := userRequirements
	if len(reqClip) > 1200 {
		reqClip = reqClip[:1200]
	}
	matClip := existingMaterial
	if len(matClip) > 1500 {
		matClip = matClip[:1500]
	}
	userTask := fmt.Sprintf(
		"Research Topic: %s\nTarget Output Language: %s\nInitial Seed Queries: %s\nUser Requirements: %s\nExisting Material Excerpt: %s\nTarget Paper Count: up to %d unique relevant papers across at most %d search rounds.\nStart by searching key literature, evaluate gaps, perform follow-up searches if needed, then call `finish`.",
		topicDisp, language, string(qHint), reqClip, matClip, totalLimit, ra.MaxRounds,
	)

	verifier := func(answer string, observations []map[string]any) (bool, string) {
		papers := CollectPapersFromObservations(observations, totalLimit)
		hasKB := false
		for _, o := range observations {
			if o["tool"] == "query_knowledge_base" && o["ok"] == true {
				hasKB = true
				break
			}
		}
		if len(papers) == 0 && !hasKB {
			return false, "No academic papers or local evidence retrieved yet. Run at least one search tool before finishing."
		}
		if strings.TrimSpace(answer) == "" {
			return false, "Final synthesis answer cannot be empty."
		}
		return true, ""
	}

	runRes := loop.Run(ctx, ResearchAgentSystemPrompt, userTask, verifier)
	papers := CollectPapersFromObservations(runRes.ToolObservations, totalLimit)
	if ra.Retriever != nil && len(papers) > 0 {
		ra.Retriever.AddPapers(papers)
	}
	return map[string]any{
		"status":             runRes.Status,
		"papers":             papers,
		"synthesis":          runRes.FinalOutput,
		"steps":              runRes.Steps,
		"harness_summary":    runRes.HarnessSummary,
		"termination_reason": runRes.TerminationReason,
		"ledger":             ledger.ToMap(),
	}
}
