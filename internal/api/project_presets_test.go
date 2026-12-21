package api

import (
	"encoding/json"
	"testing"
)

func TestProjectPresetControlsSkeletonLanguageAndTemplate(t *testing.T) {
	t.Setenv("THESISLOOM_WORKSPACE_ROOT", t.TempDir())
	h := NewHandler()

	rec := postJSON(t, h, "/api/project/open", `{"project_name":"zh_paper","preset":"zh_thesis"}`)
	if rec.Code != 200 {
		t.Fatalf("open preset project failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v3/workspace?project=zh_paper")
	if rec.Code != 200 {
		t.Fatalf("workspace failed: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Blackboard struct {
			Sections []struct {
				Title string `json:"title"`
			} `json:"sections"`
			ProfileOverride struct {
				Language string `json:"language"`
			} `json:"profile_override"`
			Metadata struct {
				SelectedTemplateID string `json:"selected_template_id"`
			} `json:"metadata"`
		} `json:"blackboard"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode workspace: %v", err)
	}
	if len(body.Blackboard.Sections) == 0 || body.Blackboard.Sections[0].Title != "摘要" {
		t.Fatalf("expected Chinese thesis skeleton, got %+v", body.Blackboard.Sections)
	}
	if body.Blackboard.ProfileOverride.Language != "Chinese" {
		t.Fatalf("expected Chinese profile language, got %q", body.Blackboard.ProfileOverride.Language)
	}
	if body.Blackboard.Metadata.SelectedTemplateID != "tpl_cn_journal" {
		t.Fatalf("expected Chinese export template, got %q", body.Blackboard.Metadata.SelectedTemplateID)
	}

	rec = postJSON(t, h, "/api/project/open", `{"project_name":"en_paper","preset":"en_ieee"}`)
	if rec.Code != 200 {
		t.Fatalf("open IEEE preset failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = getJSON(t, h, "/api/v3/workspace?project=en_paper")
	if rec.Code != 200 {
		t.Fatalf("IEEE workspace failed: %d %s", rec.Code, rec.Body.String())
	}
	body = struct {
		Blackboard struct {
			Sections []struct {
				Title string `json:"title"`
			} `json:"sections"`
			ProfileOverride struct {
				Language string `json:"language"`
			} `json:"profile_override"`
			Metadata struct {
				SelectedTemplateID string `json:"selected_template_id"`
			} `json:"metadata"`
		} `json:"blackboard"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode IEEE workspace: %v", err)
	}
	if len(body.Blackboard.Sections) == 0 || body.Blackboard.Sections[0].Title != "Abstract" {
		t.Fatalf("expected English IEEE skeleton, got %+v", body.Blackboard.Sections)
	}
	if body.Blackboard.ProfileOverride.Language != "English" || body.Blackboard.Metadata.SelectedTemplateID != "tpl_ieee_trans" {
		t.Fatalf("unexpected IEEE preset defaults: %+v", body.Blackboard)
	}
}
