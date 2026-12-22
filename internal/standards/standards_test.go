package standards

import (
	"strings"
	"testing"
)

func TestRenderPromptBlockForCategories(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	store := NewStore()

	writing, names := store.RenderPromptBlockForCategories(32000, "writing")
	if !strings.Contains(writing, "std_paper_skeleton") {
		t.Fatalf("writing standards should include the writing skeleton: %s", writing)
	}
	if strings.Contains(writing, "std_professor_wang_revision") {
		t.Fatalf("writing-only prompt must not inject the revision framework")
	}
	for _, name := range names {
		if name == "std_professor_wang_revision" {
			t.Fatalf("writing-only category selected the revision framework")
		}
	}

	all, _ := store.RenderPromptBlock(32000)
	if !strings.Contains(all, "std_professor_wang_revision") {
		t.Fatalf("full standards render should still include the revision framework")
	}
}

func TestBuiltinWritingNormsDefaultEnabled(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	items := NewStore().List()
	byID := make(map[string]Standard, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	required := map[string]string{
		"std_arch_argument_chain":         "writing",
		"std_title_abstract_moves":        "abstract",
		"std_intro_gap_funnel":            "intro",
		"std_related_mechanism_axes":      "related",
		"std_method_three_elements":       "method",
		"std_results_evidence_ladder":     "results",
		"std_discussion_meaning_boundary": "discussion",
		"std_conclusion_scope":            "conclusion",
		"std_logic_given_new":             "logic",
		"std_evidence_citation_chain":     "evidence",
		"std_style_clarity_control":       "style",
		"std_integrity_ai_boundary":       "integrity",
		"std_venue_reporting_checklist":   "venue",
	}
	for id, category := range required {
		it, ok := byID[id]
		if !ok {
			t.Fatalf("missing builtin standard %s", id)
		}
		if !it.Enabled || !it.Builtin || it.Category != category {
			t.Fatalf("builtin standard %s not active/correct: %+v", id, it)
		}
		if len([]rune(it.Content)) < 200 {
			t.Fatalf("builtin standard %s content too short: %d", id, len([]rune(it.Content)))
		}
	}
}
