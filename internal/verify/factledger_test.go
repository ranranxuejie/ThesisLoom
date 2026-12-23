package verify

import (
	"strings"
	"testing"
)

func testFactLedger(t *testing.T) CanonicalFactLedger {
	t.Helper()
	main := `{
	  "datasets": {
	    "NS-2D-HighRe (Re=1e4, 50-step rollout)": {
	      "FNO": {"nRMSE": 0.1482},
	      "FourCastNet-v2": {"nRMSE": 0.0912},
	      "OmniPhys-MoE-XL": {"nRMSE": 0.0418, "Rollout50_Err": 0.102}
	    },
	    "ShallowWater-Global (72h forecast)": {
	      "GraphCast": {"nRMSE": 0.0512},
	      "OmniPhys-MoE-XL": {"nRMSE": 0.0312}
	    }
	  }
	}`
	abl := `{
	  "ablation_NS2D_Base": [
	    {"variant": "Full OmniPhys-MoE-Base", "nRMSE": 0.0541, "Div_Violation": 0.0004},
	    {"variant": "w/o Helmholtz Projection", "nRMSE": 0.0597, "Div_Violation": 0.0412}
	  ],
	  "scaling_law": [
	    {"scale": "Small (24M / 9.8M active)", "NS2D_nRMSE": 0.0724, "FLOPs_G": 18.4}
	  ],
	  "zero_shot_transfer": {
	    "Cross_Reynolds_Re1e4_to_Re5e4": {"DPOT-L": 0.1942, "OmniPhys-MoE-XL": 0.0894}
	  }
	}`
	return BuildCanonicalFactLedger([]FactSource{
		{Name: "main_benchmarks.json", Text: main},
		{Name: "ablation_and_scaling.json", Text: abl},
		{Name: "exp_config.yaml", Text: "project: Demo\nmodel_scales:\n  Base: {total_params_M: 112.4}\ntraining:\n  batch_size_global: 256\n"},
	})
}

func TestBuildCanonicalFactLedgerExtractsKnownShapes(t *testing.T) {
	l := testFactLedger(t)
	if len(l.Facts) < 8 {
		t.Fatalf("expected at least 8 facts, got %d: %+v", len(l.Facts), l.Facts)
	}
	f, ok := l.Lookup("NS2D", "OmniPhys-MoE-XL", "nRMSE")
	if !ok || f.Value != 0.0418 {
		t.Fatalf("missing/wrong NS2D XL nRMSE: %+v ok=%v", f, ok)
	}
	f, ok = l.Lookup("ShallowWater", "GraphCast", "nRMSE")
	if !ok || f.Value != 0.0512 {
		t.Fatalf("missing/wrong ShallowWater GraphCast nRMSE: %+v ok=%v", f, ok)
	}
	f, ok = l.Lookup("NS2D", "w/o Helmholtz Projection", "Div_Violation")
	if !ok || f.Value != 0.0412 {
		t.Fatalf("missing/wrong ablation fact: %+v ok=%v", f, ok)
	}
	f, ok = l.Lookup("Transfer-Re5e4", "DPOT-L", "nRMSE")
	if !ok || f.Value != 0.1942 {
		t.Fatalf("missing/wrong transfer fact: %+v ok=%v", f, ok)
	}
	block := l.RenderPromptBlock()
	for _, want := range []string{"OmniPhys-MoE-XL: nRMSE=0.0418", "w/o Helmholtz Projection", "Transfer-Re5e4", "total_params_M"} {
		if !strings.Contains(block, want) {
			t.Fatalf("ledger prompt missing %q:\n%s", want, block)
		}
	}
}

func TestAuditCanonicalFactsCatchesMismatchAndDatasetConfusion(t *testing.T) {
	l := testFactLedger(t)
	sections := []SectionInput{
		{ID: "ok", Content: "在 NS-2D-HighRe 上，OmniPhys-MoE-XL 的 nRMSE 为 0.0418。"},
		{ID: "wrong", Content: "在 NS-2D-HighRe 上，OmniPhys-MoE-XL 的 nRMSE 为 0.102。"},
		{ID: "confused", Content: "在 ShallowWater-Global 上，FourCastNet-v2 的 nRMSE 为 0.0912。"},
	}
	issues := AuditCanonicalFacts(sections, l)
	var sawMismatch, sawDataset bool
	for _, it := range issues {
		if it.SectionID == "ok" {
			t.Fatalf("correct sentence should not be flagged: %+v", it)
		}
		if it.SectionID == "wrong" && (it.Kind == "value_mismatch" || it.Kind == "metric_confusion") && it.Expected == "0.0418" {
			sawMismatch = true
		}
		if it.SectionID == "confused" && it.Kind == "dataset_confusion" {
			sawDataset = true
		}
	}
	if !sawMismatch || !sawDataset {
		t.Fatalf("expected mismatch+dataset confusion, got %+v", issues)
	}
}

func TestAuditCanonicalFactsFindsCrossSectionConflict(t *testing.T) {
	l := testFactLedger(t)
	issues := AuditCanonicalFacts([]SectionInput{
		{ID: "abstract", Content: "OmniPhys-MoE-XL 在 NS-2D-HighRe 上的 nRMSE 为 0.0418。"},
		{ID: "experiments", Content: "OmniPhys-MoE-XL 在 NS-2D-HighRe 上的 nRMSE 为 0.0420。"},
	}, l)
	for _, it := range issues {
		if it.Kind == "cross_section_conflict" {
			return
		}
	}
	t.Fatalf("expected a cross-section conflict, got %+v", issues)
}

func TestAuditLanguageConsistencyFlagsEnglishDominantSection(t *testing.T) {
	zh := strings.Repeat("本节给出多物理场神经算子的方法说明，所有实验数值均来自原始材料。", 8)
	en := strings.Repeat("This section describes the method and reports the benchmark results. ", 8)
	issues := AuditLanguageConsistency([]SectionInput{
		{ID: "method", Content: zh},
		{ID: "discussion", Content: en},
	}, "中文")
	if len(issues) != 1 || issues[0].SectionID != "discussion" || issues[0].Kind != "language_mismatch" {
		t.Fatalf("expected one language issue for discussion, got %+v", issues)
	}
}

func TestAuditLanguageConsistencyIgnoresFigurePromptBlocks(t *testing.T) {
	zh := strings.Repeat("本节给出多物理场神经算子的方法说明，所有实验数值均来自原始材料。", 8)
	prompt := "\n\n> **[图片占位符 · Fig. 1] 总体架构**\n>\n> - **建议放置内容**：展示编码器、谱算子、专家路由与解码器。\n> - **AI 绘图提示词（可直接复制生成）**：`" +
		strings.Repeat("Clean vector architecture diagram with labeled encoder, spectral operator and decoder. ", 10) + "`\n"
	issues := AuditLanguageConsistency([]SectionInput{{ID: "method", Content: zh + prompt}}, "中文")
	if len(issues) != 0 {
		t.Fatalf("intentional figure placeholder must not trigger language mismatch: %+v", issues)
	}
}
