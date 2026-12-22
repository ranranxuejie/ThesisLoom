package swarm

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"thesisloom/internal/publish"
)

func TestMissingFigureNumbersRequiresAssetsOrStructuredPlaceholder(t *testing.T) {
	bb := &Blackboard{Sections: []SectionDoc{{
		ID: "experiments",
		Content: "如图 2 与 Fig. 3 所示。\n\n![Fig. 7](figures/fig7.png)\n\n" +
			"> **[图片占位符 · Fig. 1] 图 1**\n>\n> - **建议放置内容**：架构图",
	}}}
	if got := missingFigureNumbers(bb); !reflect.DeepEqual(got, []int{2, 3, 7}) {
		t.Fatalf("missing figures = %v, want [2 3 7]", got)
	}
	bb.Figures = append(bb.Figures, publish.FigureAsset{ID: "fig2_main_rollout", Title: "Main Rollout", Caption: "Fig. 2"})
	bb.Sections[0].Content += "\n\n> **[图片占位符 · Fig. 3] 图 3**"
	if got := missingFigureNumbers(bb); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("missing figures after asset+placeholder = %v, want [7]", got)
	}
	if !strings.Contains(figureNudgeMessage([]int{7}), "generate_python_figure") {
		t.Fatalf("nudge message must name the figure tool")
	}
}

func TestStripBrokenLocalFigureLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "figures"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "figures", "ok.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	bb := &Blackboard{Sections: []SectionDoc{{
		ID:      "experiments",
		Content: "正文\n\n![ok](figures/ok.png)\n\n![missing](figures/missing.png)\n\n![ext](https://example.com/a.png)",
	}}}
	if !stripBrokenLocalFigureLinks(bb, dir) {
		t.Fatal("expected a broken local link to be removed")
	}
	got := bb.Sections[0].Content
	if !strings.Contains(got, "figures/ok.png") || !strings.Contains(got, "https://example.com/a.png") {
		t.Fatalf("valid image links were removed: %s", got)
	}
	if strings.Contains(got, "figures/missing.png") {
		t.Fatalf("broken image link survived: %s", got)
	}
}
