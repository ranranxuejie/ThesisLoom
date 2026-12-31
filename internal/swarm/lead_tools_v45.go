package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/paths"
	"thesisloom/internal/publish"
	"thesisloom/internal/pyexec"
)

func projectDirOf(slug string) string {
	return filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug))
}

func leadArchitectV45Tools(fn func(name, desc string, props map[string]any, req []string) map[string]any) []map[string]any {
	return []map[string]any{
		fn("run_python_script",
			"Execute a short Python script on demand for non-trivial statistical verification (p-values, confidence intervals, Kruskal-Wallis/t-test, matrix math, unit conversions) or data processing. Use ONLY when genuinely needed — never stall on trivial arithmetic.",
			map[string]any{
				"purpose": map[string]any{"type": "string", "description": "Short reason why Python calculation is needed."},
				"code":    map[string]any{"type": "string", "description": "Complete self-contained Python 3 script. Print key results clearly to stdout."},
			}, []string{"purpose", "code"}),
		fn("generate_python_figure",
			"Execute a publication-grade matplotlib/numpy Python script to draw or redraw/beautify an academic result figure (PNG 300dpi + SVG) using the built-in `editorial_theme` & `kde_helpers` style library, then auto-register and embed it into the manuscript.\n"+pyexec.EditorialGuidePrompt(),
			map[string]any{
				"figure_id":  map[string]any{"type": "string", "description": "Figure identifier, e.g. fig1_main_comparison or Fig. 2."},
				"title":      map[string]any{"type": "string", "description": "Concise figure title."},
				"caption":    map[string]any{"type": "string", "description": "Academic figure caption to display under the figure."},
				"section_id": map[string]any{"type": "string", "description": "Target manuscript section id (e.g. experiments, method) where the figure belongs."},
				"chart_type": map[string]any{"type": "string", "description": "Chart family, e.g. raincloud, cleveland_dot_range, lollipop, diverging_heatmap, radar, line_band, bar_ci, custom."},
				"code":       map[string]any{"type": "string", "description": "Complete Python script using `import editorial_theme as et` and `et.save_publication_figure(fig, os.environ['OUT_STEM'])`."},
				"auto_embed": map[string]any{"type": "boolean", "description": "Default true: automatically insert Markdown image link into target section (replacing matching placeholder if any)."},
			}, []string{"figure_id", "title", "code"}),
		fn("update_paper_metadata",
			"Update structured publication metadata and front/back matter on the manuscript: authors, affiliations, corresponding author/email/ORCID, keywords, funding, acknowledgements, CRediT author contributions, competing interests, data/code availability, ethics statement, target venue, or selected template id.",
			map[string]any{
				"target_venue":         map[string]any{"type": "string"},
				"short_title":          map[string]any{"type": "string"},
				"selected_template_id": map[string]any{"type": "string"},
				"keywords":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"authors": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name":           map[string]any{"type": "string"},
							"email":          map[string]any{"type": "string"},
							"orcid":          map[string]any{"type": "string"},
							"affiliation_id": map[string]any{"type": "string"},
							"corresponding":  map[string]any{"type": "boolean"},
							"equal_contrib":  map[string]any{"type": "boolean"},
						},
					},
				},
				"affiliations": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id":          map[string]any{"type": "string"},
							"institution": map[string]any{"type": "string"},
							"department":  map[string]any{"type": "string"},
							"city":        map[string]any{"type": "string"},
							"country":     map[string]any{"type": "string"},
						},
					},
				},
				"funding":              map[string]any{"type": "string"},
				"acknowledgements":     map[string]any{"type": "string"},
				"author_contributions": map[string]any{"type": "string"},
				"competing_interests":  map[string]any{"type": "string"},
				"data_availability":    map[string]any{"type": "string"},
				"ethics_statement":     map[string]any{"type": "string"},
			}, nil),
		fn("build_venue_template",
			"Dynamically generate and save a reusable HTML+Print CSS & LaTeX rendering template tailored to any target journal/conference (e.g. IEEE TMI, Nature Communications, NeurIPS, CVPR, ACM CHI, 中国科学) with parameterized slots for authors, affiliations, funding, declarations, and citations.",
			map[string]any{
				"venue_name":        map[string]any{"type": "string", "description": "Target journal or conference name."},
				"requirements":      map[string]any{"type": "string", "description": "Specific formatting rules: columns, citation style, front/back matter order, margins, fonts."},
				"select_as_default": map[string]any{"type": "boolean", "description": "If true (default), bind this template as the project's active export template."},
			}, []string{"venue_name"}),
		fn("translate_manuscript",
			"Translate the English manuscript into a context-aware Simplified Chinese mirror (locking global domain terminology from the full outline, raw materials, attachments & PaperCards, while preserving LaTeX math, tables, images & [cite:key]).",
			map[string]any{
				"section_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional specific sections to translate; empty = all untranslated or stale sections."},
				"force":       map[string]any{"type": "boolean", "description": "If true, re-translate all sections even if unchanged."},
			}, nil),
		fn("process_annotations",
			"Process human inline selection/cursor annotations on the manuscript ONE BY ONE using adaptive long-range context escalation (inspecting distant sections/raw materials/citations whenever changes are broad) and propose pending Diff patches.",
			map[string]any{
				"annotation_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional subset of annotation IDs; empty = process all open annotations."},
			}, nil),
		fn("ask_user_clarification",
			"Present an interactive decision window whenever the user's preference is needed: ambiguous requirements, multiple viable directions, or choices that materially affect the paper's scope, structure, experiments, argument, writing style, revision approach, or submission strategy. Never decide for the user when a real choice exists. Use single-select or multi-select questions with concise options and a custom write-in; the UI pauses the turn until the user confirms. This is a consultation window, NOT a quiz: do not include correct answers, scoring, or knowledge-check questions. For a new paper, ask about language, target venue, scope, figure strategy, style/emphasis, and hard constraints. If the user explicitly authorizes you to decide or says to start directly, skip the questions.",
			map[string]any{
				"intro": map[string]any{"type": "string", "description": "Brief, confident summary of what you understood from the user's request/attachments, inviting them to confirm key choices below."},
				"questions": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id":                 map[string]any{"type": "string", "description": "Stable semantic id such as language, target_venue, scope, figure_strategy, style_focus, special_notes."},
							"title":              map[string]any{"type": "string", "description": "Clear concise question title."},
							"type":               map[string]any{"type": "string", "enum": []string{"single", "multi"}},
							"default_values":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Recommended option labels/values shown as a recommendation only; the user still has to choose explicitly."},
							"custom_placeholder": map[string]any{"type": "string"},
							"options": map[string]any{
								"type": "array",
								"items": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"value": map[string]any{"type": "string"},
										"label": map[string]any{"type": "string"},
										"desc":  map[string]any{"type": "string"},
									},
									"required": []string{"label"},
								},
							},
						},
						"required": []string{"id", "title", "type", "options"},
					},
				},
			}, []string{"intro", "questions"}),
		fn("run_model_meeting",
			"Autonomously convene a multi-model (or multi-perspective expert panel) roundtable meeting with full paper & attachment context, executing independent proposals, cross-discussion, voting, and chair consensus. Proactively invoke this when facing non-trivial academic framing, structural restructuring of a half-finished/full draft, methodology/ablation trade-offs, or competing revision strategies where multiple perspectives reduce blind spots.",
			map[string]any{
				"topic":           map[string]any{"type": "string", "description": "Clear, focused academic/structural question or trade-off for the panel to debate and vote on."},
				"rounds":          map[string]any{"type": "integer", "description": "Discussion rounds: 1 (proposals only) or 2 (proposals + cross-critique, default 2)."},
				"vote":            map[string]any{"type": "boolean", "description": "Whether to run voting and chair consensus resolution (default true)."},
				"include_context": map[string]any{"type": "boolean", "description": "Whether to attach full project materials, attachments, draft sections & chat context (default true)."},
			}, []string{"topic"}),
	}
}

func (m *Manager) execV45LeadTool(
	ctx context.Context,
	slug string,
	name string,
	args map[string]any,
	strArg func(k, def string) string,
	baseReq llm.CallRequest,
	workerModel string,
	ov RuntimeOverrides,
) (bool, string) {
	switch name {
	case "run_python_script":
		purpose := strArg("purpose", "computation")
		code := strArg("code", "")
		if code == "" {
			return true, `{"ok":false,"error":"code is required"}`
		}
		res := pyexec.RunScript(ctx, projectDirOf(slug), code, 45*time.Second)
		if !res.OK {
			out, _ := json.Marshal(map[string]any{"ok": false, "purpose": purpose, "exit_code": res.ExitCode, "stdout": res.Stdout, "stderr": res.Stderr, "duration_ms": res.DurationMS})
			return true, string(out)
		}
		m.Events.Publish(events.Event{Project: slug, Type: "python_exec", Agent: "LeadArchitect", Message: fmt.Sprintf("Python 验算完成：%s（%dms）", purpose, res.DurationMS)})
		out, _ := json.Marshal(map[string]any{
			"ok": res.OK, "purpose": purpose, "exit_code": res.ExitCode,
			"duration_ms": res.DurationMS, "stdout": res.Stdout, "stderr": res.Stderr,
		})
		return true, string(out)

	case "generate_python_figure":
		figID := strArg("figure_id", "fig_"+shortID("py"))
		title := strArg("title", figID)
		caption := strArg("caption", title)
		secID := strArg("section_id", "experiments")
		chartType := strArg("chart_type", "custom")
		code := strArg("code", "")
		autoEmbed := true
		if v, ok := args["auto_embed"].(bool); ok {
			autoEmbed = v
		}
		if code == "" {
			return true, `{"ok":false,"error":"code is required"}`
		}
		fig, res, err := m.ExecuteAndRegisterPythonFigure(ctx, slug, figID, title, caption, secID, chartType, code, autoEmbed)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error(), "stdout": res.Stdout, "stderr": res.Stderr})
			return true, string(out)
		}
		out, _ := json.Marshal(map[string]any{
			"ok": true, "figure": fig, "duration_ms": res.DurationMS,
			"stdout": res.Stdout, "embedded": autoEmbed,
		})
		return true, string(out)

	case "update_paper_metadata":
		return true, m.execUpdatePaperMetadata(slug, args)

	case "build_venue_template":
		venueName := strArg("venue_name", "")
		if venueName == "" {
			return true, `{"ok":false,"error":"venue_name is required"}`
		}
		reqs := strArg("requirements", "")
		selectDef := true
		if v, ok := args["select_as_default"].(bool); ok {
			selectDef = v
		}
		leadModel := baseReq.Model
		if strings.TrimSpace(leadModel) == "" {
			leadModel = workerModel
		}
		tmpl, err := publish.BuildDynamicVenueTemplate(ctx, venueName, reqs, baseReq, leadModel)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return true, string(out)
		}
		saved, err := publish.SaveVenueTemplate(projectDirOf(slug), tmpl)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return true, string(out)
		}
		if selectDef {
			_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
				bb.Metadata.SelectedTemplateID = saved.ID
				if strings.TrimSpace(bb.Metadata.TargetVenue) == "" {
					bb.Metadata.TargetVenue = venueName
				}
				return nil
			})
		}
		m.Events.Publish(events.Event{Project: slug, Type: "template_built", Agent: "LeadArchitect", Message: "已构建期刊模板：" + saved.Name})
		out, _ := json.Marshal(map[string]any{"ok": true, "template": saved, "selected": selectDef})
		return true, string(out)

	case "translate_manuscript":
		var secIDs []string
		if raw, ok := args["section_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					secIDs = append(secIDs, strings.TrimSpace(s))
				}
			}
		}
		force, _ := args["force"].(bool)
		mir, err := m.RunContextAwareTranslation(ctx, slug, "zh", secIDs, force, baseReq, workerModel)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return true, string(out)
		}
		out, _ := json.Marshal(map[string]any{
			"ok": true, "target_lang": "zh", "translated_sections": len(mir.Sections),
			"glossary_terms": len(mir.Glossary), "context_notes": mir.ContextNotes,
		})
		return true, string(out)

	case "process_annotations":
		var ids []string
		if raw, ok := args["annotation_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					ids = append(ids, strings.TrimSpace(s))
				}
			}
		}
		proc, patches, err := m.RunProcessAnnotations(ctx, slug, ids, baseReq, baseReq.Model, workerModel)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return true, string(out)
		}
		out, _ := json.Marshal(map[string]any{"ok": true, "processed": proc, "patches_proposed": patches})
		return true, string(out)

	case "ask_user_clarification":
		intro := strArg("intro", "在继续之前，请先确认以下关键选择：")
		var qs []ClarificationQuestion
		if rawQ, ok := args["questions"]; ok {
			b, _ := json.Marshal(rawQ)
			_ = json.Unmarshal(b, &qs)
		}
		for i := range qs {
			if strings.TrimSpace(qs[i].ID) == "" {
				qs[i].ID = fmt.Sprintf("q_%d", i+1)
			}
			if qs[i].Type != "multi" {
				qs[i].Type = "single"
			}
			qs[i].AllowCustom = true
			if strings.TrimSpace(qs[i].CustomPlaceholder) == "" {
				qs[i].CustomPlaceholder = "其他 / 我来说明…"
			}
		}
		if len(qs) == 0 {
			return true, `{"ok":false,"error":"questions must not be empty"}`
		}
		req := &ClarificationRequest{
			ID:        shortID("clar"),
			Intro:     intro,
			Questions: qs,
			Status:    "pending",
			CreatedAt: nowISO(),
			UpdatedAt: nowISO(),
		}
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			bb.PendingClarification = req
			return nil
		})
		m.Events.Publish(events.Event{
			Project: slug, Type: "clarification_required", Agent: "LeadArchitect",
			Message: intro,
			Data:    map[string]any{"clarification": req},
		})
		out, _ := json.Marshal(map[string]any{"ok": true, "clarification_id": req.ID, "status": "pending", "intro": intro})
		return true, string(out)

	case "run_model_meeting":
		topic := strArg("topic", "")
		rounds := intArg(args["rounds"], 2)
		vote := true
		if v, ok := args["vote"].(bool); ok {
			vote = v
		}
		incCtx := true
		if v, ok := args["include_context"].(bool); ok {
			incCtx = v
		}
		return true, m.ExecuteMeetingForTool(ctx, slug, topic, rounds, vote, incCtx, ov)

	}
	return false, ""
}
