package swarm

import (
	"strings"
	"testing"

	"thesisloom/internal/attach"
	"thesisloom/internal/publish"
)

func TestDecidePatchRejectsStaleBeforeWithoutWipingSection(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	mgr := NewManager()
	slug := "patch_safety"
	orig := strings.Repeat("这是原始完整章节正文，包含核心实验结论与方法细节。", 20)
	_, err := mgr.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Sections = []SectionDoc{{ID: "sec1", Title: "5.1 机制分析", Order: 1, Content: orig, Status: "drafted"}}
		bb.Patches = []SectionPatch{{
			ID:           "p_stale",
			SectionID:    "sec1",
			SectionTitle: "5.1 机制分析",
			Before:       "这段文字早已不存在于最新正文中",
			After:        "简短替换片段",
			Status:       "pending",
		}}
		return nil
	})
	if err != nil {
		t.Fatalf("seed blackboard: %v", err)
	}
	_, err = mgr.DecidePatch(slug, "p_stale", "accept")
	if err == nil || !strings.Contains(err.Error(), "patch stale") {
		t.Fatalf("expected stale patch rejection error, got: %v", err)
	}
	bb, _ := LoadBlackboard(slug)
	if bb.Sections[0].Content != orig {
		t.Fatalf("section content was silently overwritten! len=%d", len(bb.Sections[0].Content))
	}
}

func TestBibTeXAutoImportAndActiveAttachmentRespectsMute(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	mgr := NewManager()
	slug := "bib_and_mute"

	bib := `@inproceedings{Xu2022AnomalyTransformer,
  title={Anomaly Transformer: Time Series Anomaly Detection with Association Discrepancy},
  author={Jiehui Xu and Haixu Wu and Jianmin Wang and Mingsheng Long},
  booktitle={ICLR},
  year={2022}
}`
	n := mgr.ImportBibTeXIntoBlackboard(slug, bib)
	if n != 1 {
		t.Fatalf("expected 1 imported bib entry, got %d", n)
	}
	bb, _ := LoadBlackboard(slug)
	if len(bb.PaperCards) != 1 || bb.PaperCards[0].CiteKey != "Xu2022AnomalyTransformer" {
		t.Fatalf("expected exact preserved CiteKey, got %+v", bb.PaperCards)
	}

	store := attach.NewStore(slug)
	a1, err := store.Add("notes.md", []byte("# Notes\n| Model | F1 |\n|---|---|\n| Ours | 0.91 |"))
	if err != nil {
		t.Fatalf("add a1: %v", err)
	}
	a2, err := store.Add("fig1.png", []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	if err != nil || a2.Status != "ready" {
		t.Fatalf("expected image upload ready, got status=%s err=%v", a2.Status, err)
	}
	mgr.SyncAttachments(slug)
	mgr.SetActiveAttachments(slug, []string{a1.ID})
	// Re-syncing must NOT override user's manual uncheck of a2
	mgr.SyncAttachments(slug)
	bb, _ = LoadBlackboard(slug)
	if len(bb.ActiveAttachments) != 1 || bb.ActiveAttachments[0] != a1.ID {
		t.Fatalf("SyncAttachments overrode manual uncheck: %v", bb.ActiveAttachments)
	}
}

func TestConsistencyAuditCatchesDirectionalInversionWithoutRegexNoise(t *testing.T) {
	raw := "SpecGate-Net 4.82 h; AnomalyTransformer 3.65 h; PatchTST-AD 1.42 h; VUS-PR 0.812 vs 0.764."
	sec := map[string]string{
		"exp_eff": "其离线训练耗时为 4.82 h，慢于 PatchTST-AD 的 1.42 h，仅快于 AnomalyTransformer 的 3.65 h。VUS-PR 达到 0.812。",
	}
	issues := publish.AuditNumericConsistency(sec, raw)
	foundInversion := false
	for _, it := range issues {
		if it.Severity == "error" && strings.Contains(it.Description, "方向错误") {
			foundInversion = true
		}
		if it.MetricHint == "812" || it.MetricHint == "ad" || it.MetricHint == "pr" {
			t.Fatalf("unexpected regex noise issue: %+v", it)
		}
	}
	if !foundInversion {
		t.Fatalf("expected directional inversion error to be caught, got %+v", issues)
	}
}
