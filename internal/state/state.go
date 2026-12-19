package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/paths"
)

const MaxReviewRoundsSafetyLimit = 20

type PaperWriterState struct {
	Model                       string              `json:"model"`
	Topic                       string              `json:"topic"`
	ExistingSections            string              `json:"existing_sections"`
	ExistingMaterial            string              `json:"existing_material"`
	ResearchGaps                string              `json:"research_gaps"`
	Language                    string              `json:"language"`
	UserRequirements            string              `json:"user_requirements"`
	UserImageDescriptions       []map[string]string `json:"user_image_descriptions"`
	PlannedImageDescriptions    []map[string]string `json:"planned_image_descriptions"`
	ImageDescriptions           []map[string]string `json:"image_descriptions"`
	ImagePlanningDone           bool                `json:"image_planning_done"`
	ImagePlanningSummary        string              `json:"image_planning_summary"`
	RelatedWorksPath            string              `json:"related_works_path"`
	ResearchGapOutputPath       string              `json:"research_gap_output_path"`
	PaperSearchLimit            int                 `json:"paper_search_limit"`
	OpenAlexAPIKey              string              `json:"openalex_api_key"`
	ArkAPIKey                   string              `json:"ark_api_key"`
	BaseURL                     string              `json:"base_url,omitempty"`
	ModelAPIKey                 string              `json:"model_api_key,omitempty"`
	ModelProvider               string              `json:"model_provider,omitempty"`
	EnableAutoTitle             *bool               `json:"enable_auto_title"`
	EnablePaperSearch           *bool               `json:"enable_paper_search"`
	PreDoneTitle                bool                `json:"pre_done_title"`
	PreDoneQueryBuilder         bool                `json:"pre_done_query_builder"`
	PreDonePaperSearch          bool                `json:"pre_done_paper_search"`
	PreDoneRelatedConfirm       bool                `json:"pre_done_related_confirm"`
	PreDoneResearchGaps         bool                `json:"pre_done_research_gaps"`
	WaitForManualRelatedWorks   bool                `json:"wait_for_manual_related_works"`
	RelatedWorksSummary         string              `json:"related_works_summary"`
	SearchQueries               []string            `json:"search_queries"`
	ManualRevisionPath          string              `json:"manual_revision_path"`
	ManualRevisionNotes         string              `json:"manual_revision_notes"`
	PendingAction               string              `json:"pending_action"`
	PendingActionMessage        string              `json:"pending_action_message"`
	ActionPreferences           map[string]any      `json:"action_preferences"`
	ActionHistory               []map[string]any    `json:"action_history"`
	AutoApplySavedActions       bool                `json:"auto_apply_saved_actions"`
	RuntimeCheckpointPath       string              `json:"runtime_checkpoint_path"`
	WritingGuidanceLibrary      map[string]string   `json:"writing_guidance_library"`
	ReviewGuidanceLibrary       map[string]string   `json:"review_guidance_library"`
	Domain                      string              `json:"domain"`
	Outline                     []map[string]any    `json:"outline"`
	GapsAndContributions        string              `json:"gaps_and_contributions"`
	CompletedSections           []map[string]any    `json:"completed_sections"`
	Passed                      bool                `json:"passed"`
	ReviewedSections            []map[string]any    `json:"reviewed_sections"`
	ReviewSummary               string              `json:"review_summary"`
	MajorReviewPlans            []map[string]any    `json:"major_review_plans"`
	ReviewRound                 int                 `json:"review_round"`
	MaxReviewRounds             int                 `json:"max_review_rounds"`
	RewriteDoneSubIDs           []string            `json:"rewrite_done_sub_ids"`
	ArchitectureReviewEnabled   bool                `json:"architecture_review_enabled"`
	ArchitectureReviewRound     int                 `json:"architecture_review_round"`
	MaxArchitectureReviewRounds int                 `json:"max_architecture_review_rounds"`
	ArchitecturePassed          bool                `json:"architecture_passed"`
	ArchitectureSummary         string              `json:"architecture_summary"`
	ArchitectureIssues          []map[string]any    `json:"architecture_issues"`
	ArchitectureImprovementActs []map[string]any    `json:"architecture_improvement_actions"`
	ArchitectureForceContinue   bool                `json:"architecture_force_continue"`
	WorkflowPhase               string              `json:"workflow_phase"`
	CurrentMajorChapterID       string              `json:"current_major_chapter_id"`
	CurrentSubChapterID         string              `json:"current_sub_chapter_id"`
	CurrentNode                 string              `json:"current_node"`
	NextStepsPlan               []map[string]any    `json:"next_steps_plan"`
	NextStepsUpdatedAt          string              `json:"next_steps_updated_at"`
	LastCheckpointReason        string              `json:"last_checkpoint_reason"`
	LastCheckpointTime          string              `json:"last_checkpoint_time"`
	ResumeCount                 int                 `json:"resume_count"`
	TraceID                     string              `json:"trace_id"`
	AgentMode                   bool                `json:"agent_mode"`
	EnableHybridRAG             bool                `json:"enable_hybrid_rag"`
	EnableCitationVerifier      bool                `json:"enable_citation_verifier"`
	ConstraintLedger            map[string]any      `json:"constraint_ledger"`
	OffloadedSections           []map[string]any    `json:"offloaded_sections"`
	StaleSubIDs                 []string            `json:"stale_sub_ids"`
	CitationReports             map[string]any      `json:"citation_reports"`
	AgentRunReports             []map[string]any    `json:"agent_run_reports"`
	LastRevisionNotesSnapshot   string              `json:"last_revision_notes_snapshot"`
	ReconciliationHistory       []map[string]any    `json:"reconciliation_history"`
	RAGDocCount                 int                 `json:"rag_doc_count"`
}

func NewPaperWriterState(inputs map[string]any, inputFromMD bool) *PaperWriterState {
	merged := make(map[string]any, len(inputs))
	for k, v := range inputs {
		merged[k] = v
	}
	if inputFromMD {
		CatInputFromMD(merged, "")
	}
	userImgs := normalizeImageDescriptions(getFirst(merged, "user_image_descriptions", "image_descriptions"))
	plannedImgs := normalizeImageDescriptions(merged["planned_image_descriptions"])
	activeImgs := append([]map[string]string(nil), userImgs...)
	if len(plannedImgs) > 0 {
		activeImgs = append([]map[string]string(nil), plannedImgs...)
	}
	imgDone := getBool(merged["image_planning_done"], len(plannedImgs) > 0)
	if imgDone && len(plannedImgs) == 0 {
		plannedImgs = append([]map[string]string(nil), activeImgs...)
	}

	rgOutPath := getString(merged["research_gap_output_path"], paths.ProjectPath("inputs", "research_gaps.md"))
	_ = os.MkdirAll(filepath.Dir(rgOutPath), 0o755)
	rwPath := getString(merged["related_works_path"], paths.ProjectPath("inputs", "related_works.md"))
	rwSum := getString(merged["related_works_summary"], "")
	if rwSum == "" {
		rwSum = ReadTextIfExists(rwPath)
	}

	writeLib := getStringMap(merged["writing_guidance_library"])
	if len(writeLib) == 0 {
		writeLib = paths.ReadSharedGuidanceMap(getString(merged["guidance_dir"], ""))
	}
	revLib := getStringMap(merged["review_guidance_library"])
	if len(revLib) == 0 {
		revLib = paths.ReadSharedReviewMap(getString(merged["review_dir"], ""))
	}

	maxArchRounds := getInt(merged["max_architecture_review_rounds"], 3)
	if maxArchRounds <= 0 {
		maxArchRounds = 3
	}
	paperLim := getInt(merged["paper_search_limit"], 20)
	if paperLim <= 0 {
		paperLim = 20
	}

	return &PaperWriterState{
		Model:                       getString(merged["model"], "DeepSeek-V4.1-Flash"),
		Topic:                       strings.TrimSpace(getString(merged["topic"], "")),
		ExistingSections:            getString(merged["existing_sections"], "无"),
		ExistingMaterial:            getString(merged["existing_material"], "无"),
		ResearchGaps:                getString(merged["research_gaps"], ""),
		Language:                    getString(merged["language"], "English"),
		UserRequirements:            getString(getFirst(merged, "write_requests", "user_requirements"), ""),
		UserImageDescriptions:       userImgs,
		PlannedImageDescriptions:    plannedImgs,
		ImageDescriptions:           activeImgs,
		ImagePlanningDone:           imgDone,
		ImagePlanningSummary:        strings.TrimSpace(getString(merged["image_planning_summary"], "")),
		RelatedWorksPath:            rwPath,
		ResearchGapOutputPath:       rgOutPath,
		PaperSearchLimit:            paperLim,
		OpenAlexAPIKey:              strings.TrimSpace(getString(merged["openalex_api_key"], "")),
		ArkAPIKey:                   strings.TrimSpace(getString(merged["ark_api_key"], "")),
		BaseURL:                     strings.TrimSpace(getString(merged["base_url"], "")),
		ModelAPIKey:                 strings.TrimSpace(getString(merged["model_api_key"], "")),
		ModelProvider:               strings.TrimSpace(getString(merged["model_provider"], "")),
		EnableAutoTitle:             getOptBool(merged["enable_auto_title"]),
		EnablePaperSearch:           getOptBool(merged["enable_paper_search"]),
		PreDoneTitle:                getBool(merged["pre_done_title"], false),
		PreDoneQueryBuilder:         getBool(merged["pre_done_query_builder"], false),
		PreDonePaperSearch:          getBool(merged["pre_done_paper_search"], false),
		PreDoneRelatedConfirm:       getBool(merged["pre_done_related_confirm"], false),
		PreDoneResearchGaps:         getBool(merged["pre_done_research_gaps"], false),
		WaitForManualRelatedWorks:   getBool(merged["wait_for_manual_related_works"], false),
		RelatedWorksSummary:         rwSum,
		SearchQueries:               toStrSlice(merged["search_queries"]),
		ManualRevisionPath:          getString(merged["manual_revision_path"], paths.ProjectPath("inputs", "revision_requests.md")),
		ManualRevisionNotes:         getString(merged["manual_revision_notes"], ""),
		PendingAction:               strings.TrimSpace(getString(merged["pending_action"], "")),
		PendingActionMessage:        strings.TrimSpace(getString(merged["pending_action_message"], "")),
		ActionPreferences:           getAnyMap(merged["action_preferences"]),
		ActionHistory:               toMapSlice(merged["action_history"]),
		AutoApplySavedActions:       getBool(merged["auto_apply_saved_actions"], true),
		RuntimeCheckpointPath:       strings.TrimSpace(getString(merged["runtime_checkpoint_path"], "")),
		WritingGuidanceLibrary:      writeLib,
		ReviewGuidanceLibrary:       revLib,
		Domain:                      getString(merged["domain"], ""),
		Outline:                     CoerceOutlineList(merged["outline"]),
		GapsAndContributions:        getString(merged["gaps_and_contributions"], ""),
		CompletedSections:           toMapSlice(merged["completed_sections"]),
		Passed:                      getBool(merged["passed"], false),
		ReviewedSections:            toMapSlice(merged["reviewed_sections"]),
		ReviewSummary:               getString(merged["review_summary"], ""),
		MajorReviewPlans:            toMapSlice(merged["major_review_plans"]),
		ReviewRound:                 getInt(merged["review_round"], 0),
		MaxReviewRounds:             MaxReviewRoundsSafetyLimit,
		RewriteDoneSubIDs:           toStrSlice(merged["rewrite_done_sub_ids"]),
		ArchitectureReviewEnabled:   getBool(merged["architecture_review_enabled"], true),
		ArchitectureReviewRound:     getInt(merged["architecture_review_round"], 0),
		MaxArchitectureReviewRounds: maxArchRounds,
		ArchitecturePassed:          getBool(merged["architecture_passed"], false),
		ArchitectureSummary:         getString(merged["architecture_summary"], ""),
		ArchitectureIssues:          toMapSlice(merged["architecture_issues"]),
		ArchitectureImprovementActs: toMapSlice(merged["architecture_improvement_actions"]),
		ArchitectureForceContinue:   getBool(merged["architecture_force_continue"], false),
		WorkflowPhase:               getString(merged["workflow_phase"], "pre_research"),
		CurrentMajorChapterID:       strings.TrimSpace(getString(merged["current_major_chapter_id"], "")),
		CurrentSubChapterID:         strings.TrimSpace(getString(merged["current_sub_chapter_id"], "")),
		CurrentNode:                 strings.TrimSpace(getString(merged["current_node"], "")),
		NextStepsPlan:               toMapSlice(merged["next_steps_plan"]),
		NextStepsUpdatedAt:          strings.TrimSpace(getString(merged["next_steps_updated_at"], "")),
		LastCheckpointReason:        strings.TrimSpace(getString(merged["last_checkpoint_reason"], "")),
		LastCheckpointTime:          strings.TrimSpace(getString(merged["last_checkpoint_time"], "")),
		ResumeCount:                 getInt(merged["resume_count"], 0),
		TraceID:                     strings.TrimSpace(getString(merged["trace_id"], "")),
		AgentMode:                   getBool(merged["agent_mode"], true),
		EnableHybridRAG:             getBool(merged["enable_hybrid_rag"], true),
		EnableCitationVerifier:      getBool(merged["enable_citation_verifier"], true),
		ConstraintLedger:            getAnyMap(merged["constraint_ledger"]),
		OffloadedSections:           toMapSlice(merged["offloaded_sections"]),
		StaleSubIDs:                 toStrSlice(merged["stale_sub_ids"]),
		CitationReports:             getAnyMap(merged["citation_reports"]),
		AgentRunReports:             toMapSlice(merged["agent_run_reports"]),
		LastRevisionNotesSnapshot:   getString(merged["last_revision_notes_snapshot"], ""),
		ReconciliationHistory:       toMapSlice(merged["reconciliation_history"]),
		RAGDocCount:                 getInt(merged["rag_doc_count"], 0),
	}
}

func (s *PaperWriterState) OpenAlexKey() string { return s.OpenAlexAPIKey }

func (s *PaperWriterState) ReadDraftSection(sectionID string) (string, string, bool) {
	sid := strings.TrimSpace(sectionID)
	for _, sec := range s.CompletedSections {
		if strings.TrimSpace(getString(sec["sub_chapter_id"], "")) == sid {
			return getString(sec["title"], ""), getString(sec["content"], ""), true
		}
	}
	return "", "", false
}

func (s *PaperWriterState) PatchDraftSection(sectionID, targetText, replacementText string) (string, string, error) {
	sid := strings.TrimSpace(sectionID)
	for _, sec := range s.CompletedSections {
		if strings.TrimSpace(getString(sec["sub_chapter_id"], "")) == sid {
			content := getString(sec["content"], "")
			if !strings.Contains(content, targetText) {
				return "", "", fmt.Errorf("target_text not found in section '%s'", sid)
			}
			updated := strings.Replace(content, targetText, replacementText, 1)
			sec["content"] = updated
			return getString(sec["title"], ""), updated, nil
		}
	}
	return "", "", fmt.Errorf("Draft section '%s' not found in state", sid)
}

func (s *PaperWriterState) MarkProgress(node, reason, majorID, subID string) {
	if strings.TrimSpace(node) != "" {
		s.CurrentNode = strings.TrimSpace(node)
	}
	if strings.TrimSpace(reason) != "" {
		s.LastCheckpointReason = strings.TrimSpace(reason)
	}
	s.CurrentMajorChapterID = strings.TrimSpace(majorID)
	s.CurrentSubChapterID = strings.TrimSpace(subID)
	s.LastCheckpointTime = time.Now().Format("2006-01-02 15:04:05")
}

func (s *PaperWriterState) GetPromptLanguage() string { return "en" }

func (s *PaperWriterState) GetOverallGuidance() string {
	return s.WritingGuidanceLibrary["overall_guidance"]
}

func (s *PaperWriterState) GetOverallReview() string {
	return s.ReviewGuidanceLibrary["overall_review"]
}

func (s *PaperWriterState) ExportCheckpoint() map[string]any {
	b, _ := json.Marshal(s)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}
