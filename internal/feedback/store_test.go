package feedback

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 240, G: 90, B: 80, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSubmitAndList(t *testing.T) {
	root := t.TempDir()
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", root)

	entry, err := Submit(Input{
		Text:    "导出按钮没有反应",
		Project: "u_alice__paper",
		Page:    "publish",
		Images:  []ImageInput{{Name: "screenshot.png", Data: testPNG(t)}},
	}, "alice", false)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if entry.ID == "" || len(entry.Images) != 1 {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	items, err := List(10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].Text != "导出按钮没有反应" || items[0].Username != "alice" {
		t.Fatalf("unexpected list: %+v", items)
	}
	if _, err := ImagePath(items[0].Images[0].File); err != nil {
		t.Fatalf("ImagePath: %v", err)
	}
	if _, err := ImagePath("../users.json"); err == nil {
		t.Fatal("path traversal must be rejected")
	}

	if _, err := os.Stat(filepath.Join(root, "feedback", "feedback.jsonl")); err != nil {
		t.Fatalf("feedback log missing: %v", err)
	}
}

func TestSubmitValidation(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())

	if _, err := Submit(Input{}, "", false); err == nil {
		t.Fatal("empty feedback must be rejected")
	}
	if _, err := Submit(Input{Images: []ImageInput{{Name: "x.png", Data: []byte("not an image")}}}, "alice", false); err == nil {
		t.Fatal("non-image bytes must be rejected")
	}
	if _, err := Submit(Input{Text: "x", Images: make([]ImageInput, MaxImages+1)}, "alice", false); err == nil {
		t.Fatal("too many images must be rejected")
	}
}
