package swarm

import (
	"strings"
	"testing"

	"thesisloom/internal/attach"
)

func TestMeetingBriefIncludesAttachmentsAndAutonomousPanel(t *testing.T) {
	mgr, slug := newTestManager(t)
	store := attach.NewStore(slug)
	att, err := store.Add("exp_metrics.md", []byte("# Experiment Results\nAccuracy on Dataset-X improved from 84.1% to 91.7% with latency 4.2ms."))
	if err != nil {
		t.Fatalf("add attachment: %v", err)
	}
	mgr.SyncAttachments(slug)
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		t.Fatalf("load blackboard: %v", err)
	}
	brief := buildMeetingProjectBrief(slug, bb)
	if !strings.Contains(brief, "exp_metrics.md") || !strings.Contains(brief, "91.7%") {
		t.Fatalf("expected meeting brief to include full attachment text (%s), got:\n%s", att.ID, brief)
	}

	// Single-model fallback should assemble a 3-role panel
	panel, het := mgr.resolveAutonomousMeetingPanel(slug, RuntimeOverrides{Model: "DeepSeek-V4.1-Flash"})
	if het || len(panel) != 3 {
		t.Fatalf("expected 3-role panel fallback when single model, got het=%v len=%d", het, len(panel))
	}

	// Heterogeneous pool with 2 models should select both
	panel2, het2 := mgr.resolveAutonomousMeetingPanel(slug, RuntimeOverrides{
		MeetingParticipants: []MeetingParticipant{
			{Label: "DeepSeek", BaseURL: "https://api.deepseek.com", Model: "deepseek-reasoner"},
			{Label: "GLM", BaseURL: "https://agi.tongji.edu.cn/v1", Model: "glm-4.5"},
		},
	})
	if !het2 || len(panel2) != 2 {
		t.Fatalf("expected heterogeneous 2-model panel, got het=%v len=%d", het2, len(panel2))
	}
}
