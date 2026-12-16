package rag

import "testing"

func TestHybridRetrieverAndCitationVerifier(t *testing.T) {
	ret := NewHybridRetriever(NewLocalHashEmbedder(384))
	y2025 := 2025
	y2018 := 2018
	ret.AddDocument("# ADRL-TSC Results\nADRL-TSC achieves 28.4% delay reduction on SUMO-Beijing64 compared with FT.", "doc_adrl", "ADRL-TSC Paper", "paper", &y2025, "", "")
	ret.AddDocument("# Legacy Control\nFixed time control from 2018.", "doc_old", "Old Paper", "paper", &y2018, "", "")

	hits := ret.Search("ADRL-TSC 28.4% SUMO-Beijing64", 3, map[string]any{"year_min": 2024}, "hybrid", true)
	if len(hits) != 1 || hits[0].DocID != "doc_adrl" {
		t.Fatalf("expected doc_adrl filtered hit, got %+v", hits)
	}

	ver := NewCitationVerifier(ret, nil, 0.12, nil)
	repGhost := ver.VerifyText("ADRL-TSC achieves 28.4% reduction [cite:ghost_99].", "2.1", false)
	if repGhost.Passed || len(repGhost.GhostCitations) != 1 || repGhost.GhostCitations[0] != "ghost_99" {
		t.Fatalf("expected ghost citation detection, got %+v", repGhost)
	}
	repGood := ver.VerifyText("ADRL-TSC achieves 28.4% delay reduction on SUMO-Beijing64 [cite:doc_adrl].", "2.1", false)
	if !repGood.Passed || repGood.GroundingRate != 1.0 {
		t.Fatalf("expected valid citation pass, got %+v", repGood)
	}
}
