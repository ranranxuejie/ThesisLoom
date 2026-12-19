package swarm

import (
	"strings"
	"testing"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/research"
)

func TestTranslationContextAndStaleness(t *testing.T) {
	bb := &Blackboard{
		ProjectSlug:  "tr_test",
		Title:        "Spectral Graph Few-Shot Adaptation",
		RawMaterials: "SGFA improves Dice by +4.8% across 3 clinical cohorts.",
		Sections: []SectionDoc{
			{ID: "abstract", Title: "Abstract", Content: "We propose SGFA [cite:Kipf2017]."},
			{ID: "method", Title: "3. Method", Content: "The normalized Laplacian $L$ guides spectral filtering."},
		},
		PaperCards: []research.PaperCard{
			{CiteKey: "Kipf2017", Title: "GCN", Year: 2017, KeyFindings: "Spectral graph conv."},
		},
		ConstraintLedger: &ctxeng.ConstraintLedger{
			TerminologyGlossary: map[string]string{"SGFA": "谱图小样本适应 (SGFA)"},
		},
	}

	digest, note := buildTranslationContextDigest(bb)
	if !strings.Contains(digest, "Kipf2017") || !strings.Contains(digest, "SGFA improves Dice") {
		t.Fatalf("expected rich context digest, got: %s", digest)
	}
	if !strings.Contains(note, "原始实验材料") {
		t.Fatalf("expected context note to reflect raw materials, got: %s", note)
	}

	bb.Translations = map[string]TranslationMirror{
		"zh": {
			TargetLang: "zh",
			Sections: map[string]TranslatedSection{
				"abstract": {SectionID: "abstract", Title: "摘要", Content: "我们提出 SGFA。", SourceHash: SectionSourceHash("Abstract", "We propose SGFA [cite:Kipf2017].")},
				"method":   {SectionID: "method", Title: "3. 方法", Content: "旧译文", SourceHash: "outdated_hash"},
			},
		},
	}
	stale := StaleTranslatedSections(bb, "zh")
	if len(stale) != 1 || stale[0] != "method" {
		t.Fatalf("expected only method to be stale, got %v", stale)
	}
}

func TestAnnotationAdaptiveContextEscalation(t *testing.T) {
	bb := &Blackboard{
		ProjectSlug:  "ann_test",
		Title:        "SGFA Paper",
		RawMaterials: "Raw cohort metrics: UNet 82.4%, SGFA 89.9%.",
		Sections: []SectionDoc{
			{ID: "abstract", Title: "Abstract", Content: "Abstract states 89.9% Dice."},
			{ID: "method", Title: "3. Method", Content: "We define matrix H as feature embedding."},
			{ID: "experiments", Title: "4. Experiments", Content: "Table 1 shows SGFA reaches 89.9% Dice."},
		},
	}

	localAnn := ManuscriptAnnotation{ID: "a1", SectionID: "method", SectionTitle: "3. Method", SelectedText: "matrix H", Comment: "这里的英文措辞更学术一点"}
	if needsBroadContextPreload(localAnn, 1) {
		t.Fatalf("simple local phrasing comment should not force broad preload")
	}

	broadAnn := ManuscriptAnnotation{ID: "a2", SectionID: "method", SectionTitle: "3. Method", SelectedText: "matrix H", Comment: "把符号 H 改成 Z，并检查全文与摘要、实验部分保持一致"}
	if !needsBroadContextPreload(broadAnn, 1) {
		t.Fatalf("cross-section consistency comment must trigger broad context preload")
	}

	prompt, scopes, depth := buildAnnotationInitialContext(bb, broadAnn, true)
	if depth != "neighbors" || !strings.Contains(prompt, "Abstract states 89.9% Dice") || !strings.Contains(prompt, "Table 1 shows SGFA") {
		t.Fatalf("expected neighbors preloaded, depth=%s scopes=%v", depth, scopes)
	}

	fullText, fullScopes, fullDepth := execReadManuscriptContext(bb, broadAnn, "full_manuscript", nil)
	if fullDepth != "full_manuscript" || len(fullScopes) != 3 || !strings.Contains(fullText, "Abstract states 89.9% Dice") {
		t.Fatalf("full_manuscript context read failed: depth=%s scopes=%v", fullDepth, fullScopes)
	}
}
