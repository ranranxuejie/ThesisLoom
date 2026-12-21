package graph

import (
	"testing"

	"thesisloom/internal/research"
)

func TestRebuildGraphIsDeterministicAndLabelsEvidenceHonestly(t *testing.T) {
	sections := map[string]string{
		"intro":    "A prior method reports 0.0842 accuracy [cite:paperA]. A missing work is cited [cite:missing].",
		"abstract": "Our method reaches 0.0418 accuracy [cite:paperA].",
	}
	cards := []research.PaperCard{{
		CiteKey: "paperA", Title: "Paper A", KeyFindings: "A prior method reports strong results.",
	}}
	var first ClaimGraph
	for i := 0; i < 10; i++ {
		first = RebuildGraph(sections, "", cards)
		if len(first.Claims) != 3 {
			t.Fatalf("expected 3 claims, got %d", len(first.Claims))
		}
		if first.Claims[0].ID != "abstract_c1" || first.Claims[1].ID != "intro_c1" {
			t.Fatalf("claim order must be deterministic and abstract-first: %+v", first.Claims)
		}
	}
	for _, c := range first.Claims {
		if c.Statement == "0.0842" || c.Statement == "0.0418" {
			t.Fatalf("decimal was split into a fragment: %q", c.Statement)
		}
	}
	if first.Claims[0].EvidenceLevel != "citation_resolved" {
		t.Fatalf("resolved citation should be labeled citation_resolved, got %q", first.Claims[0].EvidenceLevel)
	}
	if first.Claims[2].EvidenceLevel != "unresolved" {
		t.Fatalf("missing citation should be labeled unresolved, got %q", first.Claims[2].EvidenceLevel)
	}
	for _, ev := range first.Evidences {
		if ev.Relation == "SUPPORTS" {
			t.Fatalf("evidence must not claim semantic SUPPORTS: %+v", ev)
		}
	}
}
