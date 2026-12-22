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
			"Before starting a new full-paper draft or major writing task when key publishing specs are not yet confirmed, present an interactive questionnaire (single-select or multi-select choices, each automatically offering a custom write-in input) to align with the user on language, target journal/conference venue (auto-triggers dynamic venue template library lookup/build), scope (default full paper), figure strategy, writing style/emphasis, and special constraints. Calling this tool gracefully pauses the current turn until the user submits.",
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
							"default_values":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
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
		fn("ask_user_quiz",
			"Render an interactive multiple-choice quiz directly inside the chat. Use this whenever the user asks for interactive questions, practice questions, a quiz, a knowledge check, or asks you to test them. Do NOT write the questions and A/B/C/D options as plain text. Each question is single-choice with 2-6 options; `answer` must exactly match one option's `value`; `explanation` is required and shown after submission. The UI pauses the current turn, grades answers on the server, and shows per-question feedback. Keep the answer key out of the intro and normal reply text.",
			map[string]any{
				"title": map[string]any{"type": "string", "description": "Short quiz title shown at the top of the card, e.g. 论文写作规范自测."},
				"intro": map[string]any{"type": "string", "description": "One concise sentence shown above the card. Do not include questions, options, or answers here."},
				"questions": map[string]any{
					"type": "array", "minItems": 1, "maxItems": 12,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id":    map[string]any{"type": "string", "description": "Stable short id such as q1, q2."},
							"title": map[string]any{"type": "string", "description": "The complete question stem."},
							"options": map[string]any{
								"type": "array", "minItems": 2, "maxItems": 6,
								"items": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"value": map[string]any{"type": "string", "description": "Short stable value such as A, B, C, D. `answer` must equal this value."},
										"label": map[string]any{"type": "string", "description": "Option text shown to the user."},
										"desc":  map[string]any{"type": "string", "description": "Optional short explanation or clarification under the option."},
									},
									"required": []string{"value", "label"},
								},
							},
							"answer":      map[string]any{"type": "string", "description": "Correct option's value exactly as provided in options[].value."},
							"explanation": map[string]any{"type": "string", "description": "Why the answer is correct; shown after submission."},
						},
						"required": []string{"title", "options", "answer", "explanation"},
					},
				},
			}, []string{"questions"}),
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
		intro := strArg("intro", "在正式动笔前，请先确认以下几项关键写作与投稿设定：")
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
				qs[i].CustomPlaceholder = "其他 / 手写补充要求…"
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

	case "ask_user_quiz":
		title := clipText(strArg("title", "随堂自测"), 120)
		if title == "" {
			title = "随堂自测"
		}
		intro := clipText(strArg("intro", "我准备了一组交互式选择题，请直接在下方选择并提交："), 1200)
		questions, err := parseQuizQuestions(args["questions"])
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			return true, string(out)
		}
		now := nowISO()
		req := QuizRequest{
			ID: shortID("quiz"), Title: title, Intro: intro, Questions: questions,
			Status: "pending", Total: len(questions), CreatedAt: now, UpdatedAt: now,
		}
		_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
			for i := range bb.Quizzes {
				if bb.Quizzes[i].Status == "pending" {
					bb.Quizzes[i].Status = "skipped"
					bb.Quizzes[i].UpdatedAt = now
				}
			}
			bb.Quizzes = append(bb.Quizzes, req)
			if len(bb.Quizzes) > 20 {
				bb.Quizzes = bb.Quizzes[len(bb.Quizzes)-20:]
			}
			return nil
		})
		m.Events.Publish(events.Event{
			Project: slug, Type: "quiz_required", Agent: "LeadArchitect",
			Message: intro,
			Data:    map[string]any{"quiz": req},
		})
		out, _ := json.Marshal(map[string]any{
			"ok": true, "quiz_id": req.ID, "status": "pending",
			"question_count": len(questions), "intro": intro, "title": title,
		})
		return true, string(out)
	}
	return false, ""
}
