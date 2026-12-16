package research

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/httpclient"
	"thesisloom/internal/search"
)

func SnowballOpenAlex(ctx context.Context, workURL string, limit int) ([]RawPaper, error) {
	if limit < 1 {
		limit = 5
	}
	id := strings.TrimSpace(workURL)
	if !strings.Contains(id, "openalex.org/") {
		return nil, nil
	}
	shortID := strings.TrimPrefix(id, "https://openalex.org/")
	shortID = strings.TrimPrefix(shortID, "http://openalex.org/")
	apiURL := "https://api.openalex.org/works/" + url.PathEscape(shortID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpclient.NewClient(apiURL, 20*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openalex snowball HTTP %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	var work map[string]any
	if err := json.Unmarshal(raw, &work); err != nil {
		return nil, err
	}
	var ids []string
	if refs, ok := work["referenced_works"].([]any); ok {
		for _, r := range refs {
			if s, ok2 := r.(string); ok2 && s != "" {
				s = strings.TrimPrefix(s, "https://openalex.org/")
				ids = append(ids, s)
				if len(ids) >= limit {
					break
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	filterURL := "https://api.openalex.org/works?filter=openalex_id:" + url.QueryEscape(strings.Join(ids, "|")) + "&per-page=" + strconv.Itoa(limit)
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, filterURL, nil)
	if err != nil {
		return nil, err
	}
	resp2, err := httpclient.NewClient(filterURL, 20*time.Second).Do(req2)
	if err != nil {
		return nil, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode < 200 || resp2.StatusCode >= 300 {
		return nil, nil
	}
	var res map[string]any
	raw2, _ := io.ReadAll(io.LimitReader(resp2.Body, 4*1024*1024))
	if err := json.Unmarshal(raw2, &res); err != nil {
		return nil, nil
	}
	return openAlexItemsToRaw(res["results"]), nil
}

func openAlexItemsToRaw(rawResults any) []RawPaper {
	items, _ := rawResults.([]any)
	var out []RawPaper
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		var authors []string
		if auths, ok := m["authorships"].([]any); ok {
			for _, ra := range auths {
				if am, ok := ra.(map[string]any); ok {
					if au, ok := am["author"].(map[string]any); ok {
						if nm, _ := au["display_name"].(string); nm != "" {
							authors = append(authors, nm)
						}
					}
				}
			}
		}
		yr := toYear(m["publication_year"])
		title := collapseSpaces(strVal(m["title"]))
		if title == "" {
			continue
		}
		out = append(out, RawPaper{
			ID:       strVal(m["id"]),
			Title:    title,
			Authors:  strings.Join(authors, ", "),
			Year:     yr,
			Abstract: reconstructInvAbstract(m["abstract_inverted_index"]),
			URL:      strVal(m["id"]),
			DOI:      strings.TrimPrefix(strVal(m["doi"]), "https://doi.org/"),
			Venue:    extractHostVenue(m),
			Source:   "openalex_snowball",
		})
	}
	return out
}

func DeepSearchPapers(ctx context.Context, query string, limit int, snowball bool) []RawPaper {
	if limit < 1 {
		limit = 8
	}
	var mu sync.Mutex
	var collected []RawPaper
	var wg sync.WaitGroup

	addMaps := func(items []map[string]any, source string) {
		mu.Lock()
		defer mu.Unlock()
		for _, it := range items {
			title := collapseSpaces(strVal(it["title"]))
			if title == "" {
				continue
			}
			collected = append(collected, RawPaper{
				ID:       strVal(it["url"]),
				Title:    title,
				Authors:  strVal(it["authors"]),
				Year:     toYear(it["year"]),
				Abstract: collapseSpaces(strVal(it["abstract"])),
				URL:      strVal(it["url"]),
				Venue:    strVal(it["venue"]),
				Source:   source,
			})
		}
	}

	wg.Add(3)
	go func() {
		defer wg.Done()
		if res, err := SearchArxiv(ctx, query, limit); err == nil {
			mu.Lock()
			collected = append(collected, res...)
			mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		oaKey := strings.TrimSpace(os.Getenv("OPENALEX_API_KEY"))
		if res, err := search.SearchOpenAlex(ctx, query, limit, oaKey); err == nil {
			addMaps(res, "openalex")
		}
	}()
	go func() {
		defer wg.Done()
		if res, err := search.SearchSemanticScholar(ctx, query, limit); err == nil {
			addMaps(res, "s2")
		}
	}()
	wg.Wait()

	if snowball {
		var seedURL string
		for _, p := range collected {
			if strings.Contains(p.URL, "openalex.org/") {
				seedURL = p.URL
				break
			}
		}
		if seedURL != "" {
			if extra, err := SnowballOpenAlex(ctx, seedURL, 5); err == nil {
				collected = append(collected, extra...)
			}
		}
	}
	return DeduplicateRawPapers(collected, limit*2)
}

func DeduplicateRawPapers(papers []RawPaper, capLimit int) []RawPaper {
	seen := make(map[string]bool)
	var out []RawPaper
	for _, p := range papers {
		norm := strings.ToLower(collapseSpaces(p.Title))
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, p)
		if capLimit > 0 && len(out) >= capLimit {
			break
		}
	}
	return out
}

func reconstructInvAbstract(raw any) string {
	inv, ok := raw.(map[string]any)
	if !ok || len(inv) == 0 {
		return ""
	}
	maxPos := 0
	wordsByPos := make(map[int]string)
	for w, rp := range inv {
		arr, ok := rp.([]any)
		if !ok {
			continue
		}
		for _, x := range arr {
			if f, ok := x.(float64); ok {
				pos := int(f)
				wordsByPos[pos] = w
				if pos > maxPos {
					maxPos = pos
				}
			}
		}
	}
	var parts []string
	for i := 0; i <= maxPos; i++ {
		if w, ok := wordsByPos[i]; ok {
			parts = append(parts, w)
		}
	}
	return strings.Join(parts, " ")
}

func extractHostVenue(m map[string]any) string {
	if hv, ok := m["host_venue"].(map[string]any); ok {
		return strVal(hv["display_name"])
	}
	return ""
}

func toYear(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	case string:
		y, _ := strconv.Atoi(strings.TrimSpace(x))
		return y
	default:
		return 0
	}
}

func strVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}
