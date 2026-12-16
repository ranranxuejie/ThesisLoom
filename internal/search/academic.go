package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"thesisloom/internal/httpclient"
)

func safeGetJSON(ctx context.Context, rawURL string, params map[string]string, headers map[string]string) (map[string]any, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	fullURL := u.String()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpclient.NewClient(fullURL, 30*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func extractOpenAlexAbstract(item map[string]any) string {
	if inv, ok := item["abstract_inverted_index"].(map[string]any); ok && len(inv) > 0 {
		posToWord := make(map[int]string)
		var keys []int
		for word, rawPositions := range inv {
			posList, ok := rawPositions.([]any)
			if !ok {
				continue
			}
			for _, rp := range posList {
				if fp, ok := rp.(float64); ok {
					pos := int(fp)
					posToWord[pos] = word
					keys = append(keys, pos)
				}
			}
		}
		if len(posToWord) > 0 {
			sort.Ints(keys)
			words := make([]string, 0, len(keys))
			prev := -1
			for _, k := range keys {
				if k == prev {
					continue
				}
				prev = k
				words = append(words, posToWord[k])
			}
			return strings.Join(words, " ")
		}
	}
	if rawAbs, ok := item["abstract"].(string); ok {
		return strings.TrimSpace(rawAbs)
	}
	return ""
}

func SearchSemanticScholar(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	if limit < 1 {
		limit = 8
	}
	data, err := safeGetJSON(ctx, "https://api.semanticscholar.org/graph/v1/paper/search", map[string]string{
		"query":  query,
		"limit":  strconv.Itoa(limit),
		"fields": "title,year,abstract,authors,url,venue",
	}, nil)
	if err != nil {
		return nil, err
	}
	items, _ := data["data"].([]any)
	papers := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		it, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		var authors []string
		if rawAuths, ok := it["authors"].([]any); ok {
			for _, ra := range rawAuths {
				if am, ok := ra.(map[string]any); ok {
					if nm, _ := am["name"].(string); nm != "" {
						authors = append(authors, nm)
					}
				}
			}
		}
		papers = append(papers, map[string]any{
			"title":    strVal(it["title"]),
			"authors":  strings.Join(authors, ", "),
			"year":     it["year"],
			"abstract": strVal(it["abstract"]),
			"source":   "Semantic Scholar",
			"url":      strVal(it["url"]),
			"venue":    strVal(it["venue"]),
		})
	}
	return papers, nil
}

func SearchOpenAlex(ctx context.Context, query string, limit int, apiKey string) ([]map[string]any, error) {
	if limit < 1 {
		limit = 8
	}
	params := map[string]string{
		"search":   query,
		"per-page": strconv.Itoa(limit),
		"sort":     "relevance_score:desc",
	}
	if strings.TrimSpace(apiKey) != "" {
		params["api_key"] = strings.TrimSpace(apiKey)
	}
	data, err := safeGetJSON(ctx, "https://api.openalex.org/works", params, nil)
	if err != nil {
		return nil, err
	}
	results, _ := data["results"].([]any)
	papers := make([]map[string]any, 0, len(results))
	for _, raw := range results {
		it, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		var authors []string
		if rawAuths, ok := it["authorships"].([]any); ok {
			for _, ra := range rawAuths {
				if am, ok := ra.(map[string]any); ok {
					if au, ok := am["author"].(map[string]any); ok {
						if nm, _ := au["display_name"].(string); nm != "" {
							authors = append(authors, nm)
						}
					}
				}
			}
		}
		venue := ""
		if hv, ok := it["host_venue"].(map[string]any); ok {
			venue = strVal(hv["display_name"])
		}
		papers = append(papers, map[string]any{
			"title":    strVal(it["title"]),
			"authors":  strings.Join(authors, ", "),
			"year":     it["publication_year"],
			"abstract": extractOpenAlexAbstract(it),
			"source":   "OpenAlex",
			"url":      strVal(it["id"]),
			"venue":    venue,
		})
	}
	return papers, nil
}

func SearchCORE(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	if limit < 1 {
		limit = 8
	}
	var headers map[string]string
	if k := strings.TrimSpace(os.Getenv("CORE_API_KEY")); k != "" {
		headers = map[string]string{"Authorization": "Bearer " + k}
	}
	data, err := safeGetJSON(ctx, "https://core.ac.uk/api-v2/articles/search", map[string]string{
		"q": query, "page": "1", "pageSize": strconv.Itoa(limit),
	}, headers)
	if err != nil {
		return nil, err
	}
	items, _ := data["data"].([]any)
	papers := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		it, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		var authors []string
		if rawA, ok := it["authors"].([]any); ok {
			for _, a := range rawA {
				if s := strVal(a); s != "" {
					authors = append(authors, s)
				}
			}
		}
		u := strVal(it["downloadUrl"])
		if u == "" {
			u = strVal(it["doi"])
		}
		papers = append(papers, map[string]any{
			"title":    strVal(it["title"]),
			"authors":  strings.Join(authors, ", "),
			"year":     it["yearPublished"],
			"abstract": strVal(it["abstract"]),
			"source":   "CORE",
			"url":      u,
			"venue":    strVal(it["publisher"]),
		})
	}
	return papers, nil
}

func IsValidPaperItem(paper map[string]any) bool {
	title := strings.TrimSpace(strVal(paper["title"]))
	u := strings.TrimSpace(strVal(paper["url"]))
	if title == "" || strings.EqualFold(title, "N/A") || u == "" {
		return false
	}
	return true
}

func FetchOpenAlexPapersByQueries(ctx context.Context, queries []string, totalLimit int, openalexKey string) []map[string]any {
	var merged []map[string]any
	seen := make(map[string]bool)
	for _, q := range queries {
		if len(merged) >= totalLimit {
			break
		}
		rem := totalLimit - len(merged)
		perQ := minInt(12, maxInt(3, rem))
		res, err := SearchOpenAlex(ctx, q, perQ, openalexKey)
		if err != nil {
			continue
		}
		for _, p := range res {
			if !IsValidPaperItem(p) {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(strVal(p["url"]))) + "||" + strings.ToLower(strings.TrimSpace(strVal(p["title"])))
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, p)
			if len(merged) >= totalLimit {
				break
			}
		}
	}
	return merged
}

func FormatRelatedWorksMarkdown(papers []map[string]any) string {
	lines := []string{"# Related Works", ""}
	if len(papers) == 0 {
		lines = append(lines, "未检索到可用文献，请手动补充。")
		return strings.Join(lines, "\n")
	}
	for idx, p := range papers {
		getOrNA := func(k string) string {
			v := strings.TrimSpace(strVal(p[k]))
			if v == "" || v == "<nil>" {
				return "N/A"
			}
			return v
		}
		lines = append(lines,
			fmt.Sprintf("## %d. %s", idx+1, getOrNA("title")),
			"- Authors: "+getOrNA("authors"),
			"- Year: "+getOrNA("year"),
			"- Source: "+getOrNA("source"),
			"- Venue: "+getOrNA("venue"),
			"- URL: "+getOrNA("url"),
			"- Abstract: "+getOrNA("abstract"),
			"",
		)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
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

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
