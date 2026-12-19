package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestV45MetadataTemplatesAndLibraryEndpoints(t *testing.T) {
	mux := newV4TestHandler(t)
	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}

	// 1. Save & reload paper metadata
	w := post("/api/v4/metadata", map[string]any{
		"project": "demo_v45",
		"metadata": map[string]any{
			"target_venue": "IEEE TMI",
			"keywords":     []string{"Medical AI", "Graph Learning"},
			"funding":      "NSFC Grant No. 62500001",
			"authors": []map[string]any{
				{"name": "Wei Zhang", "email": "wei@univ.edu", "orcid": "0000-0001-2345-6789", "affiliation_id": "1", "corresponding": true},
			},
			"affiliations": []map[string]any{
				{"id": "1", "institution": "Tongji University", "department": "College of AI", "city": "Shanghai", "country": "China"},
			},
			"competing_interests": "The authors declare no competing interests.",
		},
	})
	if w.Code != 200 {
		t.Fatalf("save metadata status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. List templates & render HTML containing real author + funding
	wTpl := get("/api/v4/templates?project=demo_v45")
	if wTpl.Code != 200 || !strings.Contains(wTpl.Body.String(), "tpl_ieee_trans") {
		t.Fatalf("list templates failed: %d %s", wTpl.Code, wTpl.Body.String())
	}
	wRender := get("/api/v4/templates/render?project=demo_v45&template_id=tpl_ieee_trans")
	if wRender.Code != 200 || !strings.Contains(wRender.Body.String(), "Wei Zhang") || !strings.Contains(wRender.Body.String(), "NSFC Grant No. 62500001") {
		t.Fatalf("render template missing metadata: %d", wRender.Code)
	}

	// 3. Execute Python figure endpoint directly & serve resulting PNG
	pyCode := "import os, editorial_theme as et, matplotlib.pyplot as plt\net.apply_editorial_style()\nfig, ax = plt.subplots(figsize=(3.4, 2.2))\nax.bar(['A','B'], [0.78, 0.91], color=[et.PALETTE['slate'], et.PALETTE['cobalt']])\net.clean_axes(ax)\net.save_publication_figure(fig, os.environ['OUT_STEM'])\n"
	wFig := post("/api/v4/figures/generate", map[string]any{
		"project":    "demo_v45",
		"figure_id":  "fig1_perf",
		"title":      "Performance Comparison",
		"caption":    "Fig. 1. Method comparison.",
		"section_id": "experiments",
		"code":       pyCode,
	})
	if wFig.Code != 200 || !strings.Contains(wFig.Body.String(), `"ok":true`) {
		t.Fatalf("generate python figure failed: %d %s", wFig.Code, wFig.Body.String())
	}
	wImg := get("/api/v4/figures/file?project=demo_v45&name=fig1_perf.png")
	if wImg.Code != 200 || wImg.Header().Get("Content-Type") != "image/png" || wImg.Body.Len() < 1000 {
		t.Fatalf("serve figure png failed: status=%d ct=%s bytes=%d", wImg.Code, wImg.Header().Get("Content-Type"), wImg.Body.Len())
	}

	// 4. Library endpoints
	wLib := get("/api/v4/library/papers")
	if wLib.Code != 200 || !strings.Contains(wLib.Body.String(), `"ok":true`) {
		t.Fatalf("library list failed: %d %s", wLib.Code, wLib.Body.String())
	}

	// 5. Interactive Annotations CRUD & Translations query
	wAdd := post("/api/v4/annotations/add", map[string]any{
		"project":        "demo_v45",
		"section_id":     "method",
		"anchor_kind":    "selection",
		"view_lang":      "zh",
		"selected_text":  "normalized Laplacian",
		"context_before": "Given a ",
		"context_after":  ", our kernel",
		"comment":        "把符号定义和全文实验部分对齐",
	})
	if wAdd.Code != 200 || !strings.Contains(wAdd.Body.String(), `"ok":true`) {
		t.Fatalf("add annotation failed: %d %s", wAdd.Code, wAdd.Body.String())
	}
	wAnns := get("/api/v4/annotations?project=demo_v45")
	if wAnns.Code != 200 || !strings.Contains(wAnns.Body.String(), "把符号定义和全文实验部分对齐") {
		t.Fatalf("list annotations failed: %d %s", wAnns.Code, wAnns.Body.String())
	}
	wTr := get("/api/v4/translations?project=demo_v45")
	if wTr.Code != 200 || !strings.Contains(wTr.Body.String(), `"ok":true`) {
		t.Fatalf("list translations failed: %d %s", wTr.Code, wTr.Body.String())
	}
}
