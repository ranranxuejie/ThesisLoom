package library

import (
	"testing"

	"thesisloom/internal/research"
)

func TestGlobalLibraryUpsertSearchAndDelete(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	st := NewStore()
	added, total, err := st.UpsertCards([]research.PaperCard{
		{CiteKey: "Xu2022AnomalyTransformer", Title: "Anomaly Transformer", Authors: "Xu et al.", Year: 2022, Venue: "ICLR"},
		{CiteKey: "Gu2024Mamba", Title: "Mamba: Linear-Time Sequence Modeling", Authors: "Gu, Dao", Year: 2024, Venue: "arXiv"},
	}, "proj_a")
	if err != nil || added != 2 || total != 2 {
		t.Fatalf("unexpected upsert result: added=%d total=%d err=%v", added, total, err)
	}
	// Dedupe across second project & track source_projects
	added2, total2, err := st.UpsertCards([]research.PaperCard{
		{CiteKey: "xu2022anomalytransformer", Title: "Anomaly Transformer", Year: 2022},
	}, "proj_b")
	if err != nil || added2 != 0 || total2 != 2 {
		t.Fatalf("expected dedupe: added=%d total=%d err=%v", added2, total2, err)
	}
	hits := st.ListPapers("Mamba")
	if len(hits) != 1 || hits[0].CiteKey != "Gu2024Mamba" {
		t.Fatalf("search failed: %+v", hits)
	}
	if !st.DeletePaper("Gu2024Mamba") || len(st.ListPapers("")) != 1 {
		t.Fatalf("delete failed")
	}
}
