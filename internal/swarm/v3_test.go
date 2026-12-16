package swarm

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"thesisloom/internal/events"
	"thesisloom/internal/graph"
	"thesisloom/internal/profile"
	"thesisloom/internal/publish"
	"thesisloom/internal/research"
)

func TestV3CoreSubsystems(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())

	bus := events.NewBus()
	ch, _, cancel := bus.Subscribe("demo")
	defer cancel()
	bus.Publish(events.Event{Project: "demo", Type: "task_update", Message: "ok"})
	got := <-ch
	if got.Type != "task_update" {
		t.Fatalf("unexpected event: %+v", got)
	}

	gp := profile.DefaultProfile()
	gp.CustomRules = []string{"Keep numbers exact"}
	if err := profile.SaveGlobal(gp); err != nil {
		t.Fatalf("SaveGlobal failed: %v", err)
	}
	loaded := profile.LoadGlobal()
	merged := profile.Merge(loaded, profile.WritingProfile{TargetVenue: "NeurIPS"})
	block := profile.FormatPromptBlock(merged)
	if !strings.Contains(block, "Keep numbers exact") || !strings.Contains(block, "STRICT EXPERIMENTAL FIDELITY") {
		t.Fatalf("profile block missing rules: %s", block)
	}

	xmlSample := `<?xml version="1.0" encoding="UTF-8"?><feed><entry><id>http://arxiv.org/abs/2501.00001</id><title>Agentic Paper Systems</title><summary>We propose an orchestrator achieving 91.4% accuracy.</summary><published>2025-01-10T00:00:00Z</published><author><name>Alice Zhang</name></author></entry></feed>`
	papers, err := research.ParseArxivAtomXML([]byte(xmlSample))
	if err != nil || len(papers) != 1 || papers[0].Year != 2025 {
		t.Fatalf("ParseArxivAtomXML failed: %v %+v", err, papers)
	}
	card := research.PaperCard{
		CiteKey: research.MakeCiteKey(papers[0].Authors, papers[0].Year, papers[0].Title),
		Title:   papers[0].Title, Authors: papers[0].Authors, Year: 2025, URL: papers[0].URL, KeyFindings: papers[0].Abstract,
	}
	card.BibTeX = research.BuildBibTeX(card)
	if !strings.Contains(card.BibTeX, "@article{") {
		t.Fatalf("unexpected bibtex: %s", card.BibTeX)
	}

	cg := graph.RebuildGraph(map[string]string{
		"intro":       "Prior systems [zhang2025agentic] establish strong foundations.",
		"experiments": "Our model reached accuracy = 91.4% on TestSet.",
	}, "Experiment yielded accuracy = 91.4% on TestSet.", []research.PaperCard{card})
	if len(cg.Claims) != 2 || cg.Claims[0].Status != "verified" || cg.Claims[1].Status != "verified" {
		t.Fatalf("unexpected claim graph: %+v", cg.Claims)
	}

	issues := publish.AuditNumericConsistency(map[string]string{
		"abstract":    "accuracy = 92.1%",
		"experiments": "accuracy = 91.4%",
	}, "accuracy = 91.4%")
	if len(issues) == 0 {
		t.Fatalf("expected numeric consistency warning")
	}

	secs := []publish.ExportSection{{ID: "intro", Title: "1. Introduction", Order: 1, Content: "Hello [zhang2025agentic]."}}
	if tex := publish.ExportLaTeX("Test Paper", "ieee", secs, []research.PaperCard{card}); !strings.Contains(tex, "IEEEtran") {
		t.Fatalf("missing IEEEtran in tex")
	}
	docxBytes, err := publish.ExportDOCX("Test Paper", secs, []research.PaperCard{card})
	if err != nil {
		t.Fatalf("ExportDOCX failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("invalid docx zip: %v", err)
	}
	hasDocXML := false
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			hasDocXML = true
		}
	}
	if !hasDocXML {
		t.Fatalf("docx missing word/document.xml")
	}
}

func TestLiveV3MultiTurnStudio(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv("THESISLOOM_LIVE_API_KEY"))
	if apiKey == "" {
		t.Skip("THESISLOOM_LIVE_API_KEY not set; skipping live Tongji v3 studio E2E")
	}
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	slug := "live_v3_demo"
	mgr := NewManager()

	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Title = "Adaptive Retrieval-Augmented Drafting for Low-Resource Domains"
		bb.RawMaterials = "Dataset: BioMini-500. Baseline F1 = 71.2%, Latency = 420ms. Proposed Method F1 = 76.8%, Latency = 310ms. No extra ablation was run beyond temperature=0.2 vs 0.7."
		return nil
	})
	if err != nil {
		t.Fatalf("setup blackboard failed: %v", err)
	}
	ov := RuntimeOverrides{
		Provider: "base_url",
		BaseURL:  "https://agi.tongji.edu.cn/v1",
		APIKey:   apiKey,
		Model:    "DeepSeek-V4.1-Flash",
	}

	bb1, err := mgr.RunLeadChatTurn(context.Background(), slug, "请帮我记住一条长期写作规范：中文学术风格，绝对不要用'颠覆性'这个词；另外请用我提供的实验结果，在 experiments 章节写一段实验分析。", ov)
	if err != nil {
		t.Fatalf("Turn 1 failed: %v", err)
	}
	if len(bb1.ChatHistory) < 2 {
		t.Fatalf("expected >= 2 messages after turn 1, got %d", len(bb1.ChatHistory))
	}

	bb2, err := mgr.RunLeadChatTurn(context.Background(), slug, "现在进入 revision 模式，请只用 propose_section_patch 对 experiments 节做一个小幅润色补丁，保留 76.8% 和 310ms 原值不变。", ov)
	if err != nil {
		t.Fatalf("Turn 2 failed: %v", err)
	}
	if len(bb2.ChatHistory) < 4 {
		t.Fatalf("expected >= 4 messages after turn 2, got %d", len(bb2.ChatHistory))
	}
	t.Logf("Live v3 E2E OK: chat_turns=%d, patches=%d, custom_rules=%v", len(bb2.ChatHistory), len(bb2.Patches), profile.LoadGlobal().CustomRules)
}
