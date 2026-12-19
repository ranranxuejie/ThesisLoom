package api

import (
	"net/http"
	"strings"

	"thesisloom/internal/swarm"
)

func handleV45ReviewFlowGET(w http.ResponseWriter, r *http.Request, p string) bool {
	slug := resolveProjectForRequest(r, r.URL.Query().Get("project"))
	switch p {
	case "/api/v4/translations":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{
			"ok":             true,
			"project":        slug,
			"translations":   bb.Translations,
			"stale_sections": swarm.StaleTranslatedSections(bb, "zh"),
		})
		return true

	case "/api/v4/annotations":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		anns := bb.Annotations
		if anns == nil {
			anns = []swarm.ManuscriptAnnotation{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "project": slug, "annotations": anns})
		return true
	}
	return false
}

func handleV45ReviewFlowPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	switch p {
	case "/api/v4/translate":
		lang := firstStr(strings.TrimSpace(asStr(payload["target_lang"])), "zh")
		force, _ := payload["force"].(bool)
		syncRun, _ := payload["sync"].(bool)
		var secIDs []string
		if raw, ok := payload["section_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					secIDs = append(secIDs, strings.TrimSpace(s))
				}
			}
		}
		if syncRun {
			_, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
			mir, err := swarm.DefaultManager.RunContextAwareTranslation(r.Context(), slug, lang, secIDs, force, baseReq, workerModel)
			if err != nil {
				writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			writeJSON(w, 200, map[string]any{"ok": true, "translation": mir})
			return true
		}
		swarm.DefaultManager.StartAsyncAction(slug, "translate", map[string]any{
			"target_lang": lang,
			"force":       force,
			"section_ids": payload["section_ids"],
		}, extractRuntimeOverrides(payload))
		writeJSON(w, 200, map[string]any{"ok": true, "started": true, "target_lang": lang})
		return true

	case "/api/v4/annotations/add":
		ann, err := swarm.DefaultManager.AddAnnotation(slug, swarm.ManuscriptAnnotation{
			SectionID:     strings.TrimSpace(asStr(payload["section_id"])),
			SectionTitle:  strings.TrimSpace(asStr(payload["section_title"])),
			BlockID:       strings.TrimSpace(asStr(payload["block_id"])),
			AnchorKind:    strings.TrimSpace(asStr(payload["anchor_kind"])),
			ViewLang:      strings.TrimSpace(asStr(payload["view_lang"])),
			SelectedText:  asStr(payload["selected_text"]),
			ContextBefore: asStr(payload["context_before"]),
			ContextAfter:  asStr(payload["context_after"]),
			Comment:       strings.TrimSpace(asStr(payload["comment"])),
		})
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "annotation": ann})
		return true

	case "/api/v4/annotations/update":
		id := strings.TrimSpace(asStr(payload["annotation_id"]))
		if id == "" {
			id = strings.TrimSpace(asStr(payload["id"]))
		}
		ann, err := swarm.DefaultManager.UpdateAnnotation(slug, id, asStr(payload["comment"]), asStr(payload["status"]))
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "annotation": ann})
		return true

	case "/api/v4/annotations/delete":
		id := strings.TrimSpace(asStr(payload["annotation_id"]))
		if id == "" {
			id = strings.TrimSpace(asStr(payload["id"]))
		}
		ok, err := swarm.DefaultManager.DeleteAnnotation(slug, id)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": ok})
		return true

	case "/api/v4/annotations/process":
		syncRun, _ := payload["sync"].(bool)
		var ids []string
		if raw, ok := payload["annotation_ids"].([]any); ok {
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					ids = append(ids, strings.TrimSpace(s))
				}
			}
		}
		if syncRun {
			leadModel, workerModel, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
			proc, patches, err := swarm.DefaultManager.RunProcessAnnotations(r.Context(), slug, ids, baseReq, leadModel, workerModel)
			if err != nil {
				writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
				return true
			}
			writeJSON(w, 200, map[string]any{"ok": true, "processed": proc, "patches": patches})
			return true
		}
		swarm.DefaultManager.StartAsyncAction(slug, "process_annotations", map[string]any{
			"annotation_ids": payload["annotation_ids"],
		}, extractRuntimeOverrides(payload))
		writeJSON(w, 200, map[string]any{"ok": true, "started": true})
		return true
	}
	return false
}
