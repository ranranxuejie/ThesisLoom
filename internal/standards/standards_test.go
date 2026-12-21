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
