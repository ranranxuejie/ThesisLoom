package workflow

import (
	"context"
	"fmt"
	"strings"

	"thesisloom/internal/agent"
	"thesisloom/internal/ctxeng"
	"thesisloom/internal/rag"
	"thesisloom/internal/state"
)

func SyncStateConstraintLedger(st *state.PaperWriterState) *ctxeng.ConstraintLedger {
	ledger := ctxeng.ConstraintLedgerFromMap(st.ConstraintLedger)
	if st.Topic != "" && ledger.CoreThesis == "" {
		ledger.CoreThesis = st.Topic
	}
	if st.UserRequirements != "" {
		ledger.IngestTextConstraints(st.UserRequirements)
	}
	if st.ManualRevisionNotes != "" {
		ledger.IngestTextConstraints(st.ManualRevisionNotes)
	}
	if len(st.Outline) > 0 {
		var anchors []string
		for _, major := range st.Outline {
			mid := strings.TrimSpace(asString(major["major_chapter_id"], ""))
			mtitle := strings.TrimSpace(asString(major["major_title"], ""))
			if joined := strings.TrimSpace(mid + " " + mtitle); joined != "" {
				anchors = append(anchors, joined)
			}
		}
		if len(anchors) > 0 {
			ledger.OutlineAnchors = anchors
		}
	}
	st.ConstraintLedger = ledger.ToMap()
	return ledger
}

func EnsureProjectRAG(st *state.PaperWriterState, extraPapers []map[string]any, forceReindex bool) *rag.HybridRetriever {
	ret := rag.GetProjectRetriever("", forceReindex)
	if len(extraPapers) > 0 {
		ret.AddPapers(extraPapers)
		rag.IndexProjectInputs(ret, "", extraPapers)
	} else if ret.ChunkCount() == 0 {
		rag.IndexProjectInputs(ret, "", nil)
	}
	st.RAGDocCount = ret.DocCount()
	return ret
}

func GetStateOffloader(st *state.PaperWriterState) *ctxeng.ArtifactOffloader {
	off := ctxeng.NewArtifactOffloader("")
	off.LoadHandles(st.OffloadedSections)
	for _, sec := range st.CompletedSections {
		sid := strings.TrimSpace(asString(sec["sub_chapter_id"], ""))
		if sid != "" {
			if _, ok := off.GetHandle(sid); !ok {
				off.OffloadSection(sid, asString(sec["title"], ""), asString(sec["content"], ""))
			}
		}
	}
	st.OffloadedSections = off.ExportHandles()
	return off
}

func RecordOffloadedSection(st *state.PaperWriterState, sectionID, title, content string) {
	off := GetStateOffloader(st)
	handle := off.OffloadSection(sectionID, title, content)
	st.OffloadedSections = off.ExportHandles()
	ledger := SyncStateConstraintLedger(st)
	ledger.UpdateSectionSummary(sectionID, handle.Summary200)
	ledger.IngestTextConstraints(content)
	st.ConstraintLedger = ledger.ToMap()
}

func FormatRAGHitsForPrompt(hits []rag.RetrievalHit) string {
	if len(hits) == 0 {
		return "No additional retrieved evidence chunks."
	}
	blocks := make([]string, 0, len(hits))
	for _, h := range hits {
		yearPart := ""
		if h.Year != nil {
			yearPart = fmt.Sprintf(" (%d)", *h.Year)
		}
		pt := h.ParentText
		if len(pt) > 1200 {
			pt = pt[:1200]
		}
		blocks = append(blocks, fmt.Sprintf(
			"[cite:%s] %s%s | source=%s | section=%s\n%s",
			h.DocID, h.Title, yearPart, h.SourceType, h.PageOrSection, pt,
		))
	}
	return strings.Join(blocks, "\n\n---\n\n")
}

type WriterRAGContext struct {
	LedgerBlock           string
	RetrievedEvidence     string
	Retriever             *rag.HybridRetriever
	OffloadedHandlesBlock string
	LongTermMemory        string
}

func BuildWriterRAGAndContext(st *state.PaperWriterState, currentMajor, currentSub map[string]any, requiredSectionIDs []string) WriterRAGContext {
	ledger := SyncStateConstraintLedger(st)
	offloader := GetStateOffloader(st)
	reqSet := make(map[string]bool, len(requiredSectionIDs))
	for _, id := range requiredSectionIDs {
		reqSet[id] = true
	}
	var nonRequired []string
	for _, sec := range st.CompletedSections {
		if sid := strings.TrimSpace(asString(sec["sub_chapter_id"], "")); sid != "" && !reqSet[sid] {
			nonRequired = append(nonRequired, sid)
		}
	}
	handlesBlock := ""
	if len(nonRequired) > 0 {
		handlesBlock = offloader.RenderHandlesContext(nonRequired)
	}
	var hits []rag.RetrievalHit
	var ret *rag.HybridRetriever
	if st.EnableHybridRAG {
		ret = EnsureProjectRAG(st, nil, false)
		anchors := asString(currentSub["content_anchors"], "")
		if len(anchors) > 300 {
			anchors = anchors[:300]
		}
		q := strings.Join([]string{
			st.Topic,
			asString(currentMajor["major_title"], ""),
			asString(currentSub["sub_title"], ""),
			anchors,
		}, " ")
		hits = ret.Search(strings.TrimSpace(q), 6, nil, "hybrid", true)
	}
	ltm := ctxeng.NewLongTermMemoryStore("", 0.55).RenderPromptBlock(10)
	if ltm == "" {
		ltm = "No saved cross-project rules."
	}
	return WriterRAGContext{
		LedgerBlock:           ledger.RenderPinnedBlock(),
		RetrievedEvidence:     FormatRAGHitsForPrompt(hits),
		Retriever:             ret,
		OffloadedHandlesBlock: handlesBlock,
		LongTermMemory:        ltm,
	}
}

func VerifyAndRepairCitations(
	st *state.PaperWriterState,
	subID, draftText string,
	ret *rag.HybridRetriever,
	repairFn func(badDraft, instructions string) (string, error),
	maxRepairRounds int,
) (string, rag.CitationVerificationReport) {
	if !st.EnableCitationVerifier || ret == nil || ret.ChunkCount() == 0 {
		return draftText, rag.CitationVerificationReport{SectionID: subID, GroundingRate: 1.0, Passed: true}
	}
	verifier := rag.NewCitationVerifier(ret, nil, 0.12, nil)
	curText := draftText
	rep := verifier.VerifyText(curText, subID, false)
	for r := 1; r <= maxRepairRounds; r++ {
		if rep.Passed {
			break
		}
		repaired, err := repairFn(curText, rep.RepairInstructions)
		if err != nil || strings.TrimSpace(repaired) == "" {
			break
		}
		curText = strings.TrimSpace(repaired)
		rep = verifier.VerifyText(curText, subID, false)
	}
	if st.CitationReports == nil {
		st.CitationReports = make(map[string]any)
	}
	st.CitationReports[subID] = rep.ToMap()
	return curText, rep
}

func RunAgenticPaperSearch(ctx context.Context, st *state.PaperWriterState, queries []string, totalLimit int) []map[string]any {
	if !st.AgentMode {
		return nil
	}
	ret := EnsureProjectRAG(st, nil, false)
	ra := agent.NewResearchAgent(st, nil, ret, nil, 3, 6)
	ledger := ctxeng.ConstraintLedgerFromMap(st.ConstraintLedger)
	res := ra.Run(ctx, st.Topic, queries, st.ExistingMaterial, st.UserRequirements, st.Language, st.Model, totalLimit, ledger)
	if lm, ok := res["ledger"].(map[string]any); ok {
		st.ConstraintLedger = lm
	}
	papers, _ := res["papers"].([]map[string]any)
	st.AgentRunReports = append(st.AgentRunReports, map[string]any{
		"agent":           "ResearchAgent",
		"status":          res["status"],
		"steps":           res["steps"],
		"papers_found":    len(papers),
		"harness_summary": res["harness_summary"],
	})
	if len(st.AgentRunReports) > 50 {
		st.AgentRunReports = st.AgentRunReports[len(st.AgentRunReports)-50:]
	}
	if len(papers) > 0 {
		EnsureProjectRAG(st, papers, false)
		return papers
	}
	return nil
}

func RunAgenticMajorReview(
	ctx context.Context,
	st *state.PaperWriterState,
	majorID, majorTitle string,
	majorSections []map[string]any,
	reviewFocus string,
	selectedRules []map[string]any,
) map[string]any {
	if !st.AgentMode {
		return nil
	}
	ret := EnsureProjectRAG(st, nil, false)
	rv := agent.NewReviewVerifierAgent(st, nil, ret, nil, nil, 6)
	ledger := ctxeng.ConstraintLedgerFromMap(st.ConstraintLedger)
	res := rv.RunForMajor(ctx, majorID, majorTitle, majorSections, reviewFocus, selectedRules, st.Language, st.Model, ledger)
	if reps, ok := res["citation_reports"].(map[string]map[string]any); ok {
		if st.CitationReports == nil {
			st.CitationReports = make(map[string]any)
		}
		for k, v := range reps {
			st.CitationReports[k] = v
		}
	}
	st.AgentRunReports = append(st.AgentRunReports, map[string]any{
		"agent":           fmt.Sprintf("ReviewVerifierAgent(%s)", majorID),
		"status":          res["status"],
		"steps":           res["steps"],
		"harness_summary": res["harness_summary"],
	})
	if len(st.AgentRunReports) > 50 {
		st.AgentRunReports = st.AgentRunReports[len(st.AgentRunReports)-50:]
	}
	rev, _ := res["review"].(map[string]any)
	return rev
}
