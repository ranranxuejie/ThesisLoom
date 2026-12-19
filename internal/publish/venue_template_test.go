package publish

import (
	"strings"
	"testing"

	"thesisloom/internal/research"
)

func TestRenderWithVenueTemplateFillsMetadataAndDeclarations(t *testing.T) {
	tmpl := BuiltinVenueTemplates()[0]
	meta := PaperMetadata{
		TargetVenue: "IEEE Transactions on Industrial Informatics",
		Authors: []AuthorInfo{
			{Name: "Zhang San", AffiliationIDs: "1", Email: "zs@tongji.edu.cn", ORCID: "0000-0001-2345-6789", Corresponding: true},
			{Name: "Li Si", AffiliationIDs: "1,2"},
		},
		Affiliations: []AffiliationInfo{
			{ID: "1", Name: "Tongji University", Location: "Shanghai, China"},
		},
		Keywords:            []string{"Time Series", "Anomaly Detection", "State Space Model"},
		Funding:             "Supported by NSFC Grant No. 62300001.",
		DataAvailability:    "Code and scripts available at https://example.org/specgate.",
		CompetingInterests:  "The authors declare no competing interests.",
		AuthorContributions: "Z.S.: Conceptualization, Methodology; L.S.: Validation.",
	}
	secs := []ExportSection{
		{ID: "abstract", Title: "Abstract", Order: 1, Content: "We propose SpecGate-Net for low-latency anomaly detection."},
		{ID: "intro", Title: "1. Introduction", Order: 2, Content: "Prior work [cite:Xu2022] suffers from quadratic cost.\n\n![Fig. 1 Overview](/api/v4/figures/file?project=demo&name=fig1.png)"},
	}
	cards := []research.PaperCard{{CiteKey: "Xu2022", Title: "Anomaly Transformer", Authors: "J. Xu et al.", Year: 2022, Venue: "ICLR"}}

	htmlDoc, latexDoc := RenderWithVenueTemplate(tmpl, "SpecGate-Net Paper", meta, secs, cards)
	for _, want := range []string{"Zhang San", "Tongji University", "NSFC Grant No. 62300001", "Competing Interests", "fig1.png", "[1]", "Anomaly Transformer"} {
		if !strings.Contains(htmlDoc, want) {
			t.Fatalf("missing %q in rendered HTML", want)
		}
	}
	if !strings.Contains(latexDoc, "NSFC Grant No. 62300001") || !strings.Contains(latexDoc, "Zhang San") {
		t.Fatalf("missing metadata in rendered LaTeX")
	}
}
