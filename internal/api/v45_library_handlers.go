package api

import (
	"fmt"
	"net/http"
	"strings"

	"thesisloom/internal/library"
	"thesisloom/internal/research"
	"thesisloom/internal/standards"
	"thesisloom/internal/swarm"
)

func handleV45LibraryGET(w http.ResponseWriter, r *http.Request, p string) bool {
	if p != "/api/v4/library/papers" {
		return false
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items := library.NewStore().ListPapers(q)
	writeJSON(w, 200, map[string]any{"ok": true, "papers": items, "count": len(items)})
	return true
}

func handleV45LibraryPOST(w http.ResponseWriter, r *http.Request, p string, payload map[string]any) bool {
	slug := resolveProjectForRequest(r, asStr(payload["project"]))
	store := library.NewStore()

	switch p {
	case "/api/v4/library/sync":
		bb, err := swarm.LoadBlackboard(slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		added, total, err := store.UpsertCards(bb.PaperCards, slug)
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{
			"ok": true, "added": added, "total": total,
		})
		return true

	case "/api/v4/library/import":
		var want map[string]bool
		if raw, ok := payload["cite_keys"].([]any); ok && len(raw) > 0 {
			want = map[string]bool{}
			for _, x := range raw {
				if s, ok2 := x.(string); ok2 && strings.TrimSpace(s) != "" {
					want[strings.ToLower(strings.TrimSpace(s))] = true
				}
			}
		}
		all := store.ListPapers("")
		var picked []research.PaperCard
		for _, lp := range all {
			if want == nil || want[strings.ToLower(strings.TrimSpace(lp.CiteKey))] {
				picked = append(picked, lp.PaperCard)
			}
		}
		added := 0
		_, err := swarm.DefaultManager.WithBlackboard(slug, func(bb *swarm.Blackboard) error {
			seen := map[string]bool{}
			for _, c := range bb.PaperCards {
				seen[strings.ToLower(strings.TrimSpace(c.CiteKey))] = true
			}
			for _, c := range picked {
				k := strings.ToLower(strings.TrimSpace(c.CiteKey))
				if k == "" || seen[k] {
					continue
				}
				bb.PaperCards = append(bb.PaperCards, c)
				seen[k] = true
				added++
			}
			return nil
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		writeJSON(w, 200, map[string]any{"ok": true, "imported": added})
		return true

	case "/api/v4/library/delete":
		key := strings.TrimSpace(asStr(payload["cite_key"]))
		ok := store.DeletePaper(key)
		writeJSON(w, 200, map[string]any{"ok": ok, "cite_key": key})
		return true

	case "/api/v4/library/extract-style":
		sample := asStr(payload["sample_text"])
		label := firstStr(strings.TrimSpace(asStr(payload["author_label"])), "个人代表作风格")
		saveStd := true
		if v, ok := payload["save_as_standard"].(bool); ok {
			saveStd = v
		}
		leadModel, _, baseReq, _ := swarm.DefaultManager.ResolveModelRoles(slug, extractRuntimeOverrides(payload))
		md, err := library.ExtractWritingStyle(r.Context(), sample, label, baseReq, leadModel)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
			return true
		}
		var savedStd any
		if saveStd {
			st := standards.NewStore()
			item, serr := st.Upsert(standards.Standard{
				Name:     fmt.Sprintf("个人风格 · %s", label),
				Category: "style",
				Enabled:  true,
				Source:   "style_extractor",
				Summary:  "从过往代表作自动提炼的个人学术写作风格指纹",
				Content:  md,
			})
			if serr == nil {
				savedStd = item
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "style_markdown": md, "standard": savedStd})
		return true
	}
	return false
}
