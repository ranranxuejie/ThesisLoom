package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"thesisloom/internal/paths"
	"thesisloom/internal/publish"
	"thesisloom/internal/swarm"
)

func projectDirAPI(slug string) string {
	return filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(slug))
}

func handleV45GET(w http.ResponseWriter, r *http.Request, p string) bool {
	if handleV45LibraryGET(w, r, p) || handleV45ReviewFlowGET(w, r, p) {
		return true
	}
	q := r.URL.Query()
	slug := resolveProjectForRequest(r, q.Get("project"))

	switch p {
	case "/api/v4/figures/file":
		name := filepath.Base(strings.TrimSpace(q.Get("name")))
		if name == "" || name == "." || name == "/" || strings.Contains(name, "..") {
			http.Error(w, "invalid figure file", http.StatusBadRequest)
			return true
		}
		ext := strings.ToLower(filepath.Ext(name))
		ct := ""
		switch ext {
		case ".png":
			ct = "image/png"
		case ".svg":
			ct = "image/svg+xml"
		case ".pdf":
			ct = "application/pdf"
		case ".jpg", ".jpeg":
			ct = "image/jpeg"
		default:
			http.Error(w, "unsupported figure format", http.StatusBadRequest)
			return true
		}
		full := filepath.Join(projectDirAPI(slug), "figures", name)
		data, err := os.ReadFile(full)
		if err != nil {
			http.Error(w, "figure not found", http.StatusNotFound)
			return true
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
		return true

	case "/api/v4/figures":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "figures": bb.Figures})
		return true

	case "/api/v4/metadata":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "metadata": bb.Metadata})
		return true

	case "/api/v4/templates":
		bb, _ := swarm.LoadBlackboard(slug)
		sel := ""
		if bb != nil {
			sel = bb.Metadata.SelectedTemplateID
		}
		items := publish.ListVenueTemplates(projectDirAPI(slug))
		writeJSON(w, 200, map[string]any{"ok": true, "templates": items, "selected_template_id": sel})
		return true

	case "/api/v4/templates/render":
		return handleTemplateRenderGET(w, r, slug)
	}
	return false
}

func handleTemplateRenderGET(w http.ResponseWriter, r *http.Request, slug string) bool {
	q := r.URL.Query()
	bb, err := swarm.LoadBlackboard(slug)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return true
	}
	tplID := strings.TrimSpace(q.Get("template_id"))
	if tplID == "" {
		tplID = bb.Metadata.SelectedTemplateID
	}
	templates := publish.ListVenueTemplates(projectDirAPI(slug))
	chosen := templates[0]
	for _, t := range templates {
		if t.ID == tplID {
			chosen = t
			break
		}
	}
	secs := make([]publish.ExportSection, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		secs = append(secs, publish.ExportSection{
			ID: s.ID, Title: s.Title, Order: s.Order, Content: s.Content,
		})
	}
	htmlDoc, latexDoc := publish.RenderWithVenueTemplate(chosen, bb.Title, bb.Metadata, secs, bb.PaperCards)
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format == "pdf" {
		data, err := publish.ExportTemplatePDF(chosen, bb.Title, bb.Metadata, secs, bb.PaperCards, paths.WorkspaceRoot())
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		sendDownload(w, fmt.Sprintf("%s_%s.pdf", slug, chosen.ID), "application/pdf", data)
		return true
	}
	if format == "tex" || format == "latex" {
		w.Header().Set("Content-Type", "application/x-tex; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_%s.tex"`, slug, chosen.ID))
		_, _ = w.Write([]byte(latexDoc))
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(htmlDoc))
	return true
}

func handleV45POST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	if handleV45LibraryPOST(w, r, p, payload) ||
		handleV45ReviewFlowPOST(w, r, p, payload) ||
		handleV45ClarificationPOST(w, r, p, payload) ||
		handleV45MeetingPOST(w, r, p, payload) {
		return true
	}
	slug := resolveProjectForRequest(r, asStr(payload["project"]))

	switch p {
	case "/api/v4/metadata":
		rawMeta := payload["metadata"]
		if rawMeta == nil {
			rawMeta = payload
		}
		b, _ := json.Marshal(rawMeta)
		var meta publish.PaperMetadata
		if err := json.Unmarshal(b, &meta); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "元数据格式无效: " + err.Error()})
			return true
		}
		var saved publish.PaperMetadata
		_, err := swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
			bb.Metadata = meta
			saved = bb.Metadata
			return nil
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "metadata": saved})
		return true

	case "/api/v4/templates/build":
		venue := strings.TrimSpace(asStr(payload["venue_name"]))
		reqs := strings.TrimSpace(asStr(payload["requirements"]))
		if venue == "" {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "请填写目标期刊或会议名称"})
			return true
		}
		leadModel, _, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
		tmpl, err := publish.BuildDynamicVenueTemplate(r.Context(), venue, reqs, baseReq, leadModel)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		saved, err := publish.SaveVenueTemplate(projectDirAPI(slug), tmpl)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		selectDef := true
		if v, ok := payload["select_as_default"].(bool); ok {
			selectDef = v
		}
		if selectDef {
			_, _ = swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
				bb.Metadata.SelectedTemplateID = saved.ID
				if strings.TrimSpace(bb.Metadata.TargetVenue) == "" {
					bb.Metadata.TargetVenue = venue
				}
				return nil
			})
		}
		writeJSON(w, 200, map[string]any{"ok": true, "template": saved})
		return true

	case "/api/v4/figures/generate":
		figID := firstStr(strings.TrimSpace(asStr(payload["figure_id"])), "fig_custom")
		title := firstStr(strings.TrimSpace(asStr(payload["title"])), figID)
		caption := firstStr(strings.TrimSpace(asStr(payload["caption"])), title)
		secID := firstStr(strings.TrimSpace(asStr(payload["section_id"])), "experiments")
		chartType := firstStr(strings.TrimSpace(asStr(payload["chart_type"])), "custom")
		code := strings.TrimSpace(asStr(payload["code"]))
		instruction := strings.TrimSpace(asStr(payload["instruction"]))
		autoEmbed := true
		if v, ok := payload["auto_embed"].(bool); ok {
			autoEmbed = v
		}
		if code != "" && instruction == "" {
			fig, res, err := swarm.DefaultManager.ExecuteAndRegisterPythonFigure(r.Context(), slug, figID, title, caption, secID, chartType, code, autoEmbed)
			if err != nil {
				writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error(), "stdout": res.Stdout, "stderr": res.Stderr})
				return true
			}
			writeJSON(w, 200, map[string]any{"ok": true, "figure": fig, "duration_ms": res.DurationMS})
			return true
		}
		leadModel, _, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
		fig, res, err := swarm.DefaultManager.GeneratePythonFigureWithAI(r.Context(), slug, figID, title, caption, secID, chartType, instruction, code, autoEmbed, baseReq, leadModel)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error(), "stdout": res.Stdout, "stderr": res.Stderr})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "figure": fig, "duration_ms": res.DurationMS})
		return true
	}
	return false
}
