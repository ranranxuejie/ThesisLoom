package publish

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportIEEEHTMLEmbedsPythonFigure(t *testing.T) {
	root := t.TempDir()
	figDir := filepath.Join(root, "projects", "demo", "figures")
	if err := os.MkdirAll(figDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 1x1 transparent PNG.
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err := os.WriteFile(filepath.Join(figDir, "fig_2.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	sections := []ExportSection{{
		ID: "experiments", Title: "4 Experiments", Order: 1,
		Content: "如图 2 所示。\n\n![Fig. 2 主结果对比](/api/v4/figures/file?project=demo&name=fig_2.png)",
	}}
	html := ExportIEEEHTML("Test", sections, nil, root)
	if !strings.Contains(html, `<figure class="ieee-figure">`) {
		t.Fatalf("figure HTML was not rendered: %s", html)
	}
	if !strings.Contains(html, "data:image/png;base64,") {
		t.Fatalf("figure was not embedded as a data URI")
	}
	if strings.Contains(html, "![Fig. 2") {
		t.Fatalf("raw Markdown image syntax leaked into HTML")
	}
}
