package research

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/llm"
)

type PaperCard struct {
	CiteKey     string   `json:"cite_key"`
	Title       string   `json:"title"`
	Authors     string   `json:"authors"`
	Year        int      `json:"year"`
	Venue       string   `json:"venue"`
	DOI         string   `json:"doi,omitempty"`
	URL         string   `json:"url"`
	Abstract    string   `json:"abstract"`
	Problem     string   `json:"problem"`
	Method      string   `json:"method"`
	Datasets    []string `json:"datasets,omitempty"`
	Metrics     []string `json:"metrics,omitempty"`
	KeyFindings string   `json:"key_findings"`
	Limitations string   `json:"limitations"`
	BibTeX      string   `json:"bibtex"`
	Source      string   `json:"source"`
}

var nonAlphaNumRe = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func MakeCiteKey(authors string, year int, title string) string {
	last := "paper"
	if strings.TrimSpace(authors) != "" {
		firstAuthor := strings.Split(authors, ",")[0]
		toks := strings.Fields(firstAuthor)
		if len(toks) > 0 {
			last = strings.ToLower(nonAlphaNumRe.ReplaceAllString(toks[len(toks)-1], ""))
		}
	}
	if last == "" {
		last = "ref"
	}
	word := ""
	for _, w := range strings.Fields(strings.ToLower(title)) {
		clean := nonAlphaNumRe.ReplaceAllString(w, "")
		if len(clean) >= 4 && clean != "with" && clean != "from" && clean != "using" {
			word = clean
			break
		}
	}
	yr := "nd"
	if year > 1900 {
		yr = fmt.Sprintf("%d", year)
	}
	return fmt.Sprintf("%s%s%s", last, yr, word)
}

func BuildBibTeX(c PaperCard) string {
	yr := "2024"
	if c.Year > 1900 {
		yr = fmt.Sprintf("%d", c.Year)
	}
	venue := strings.TrimSpace(c.Venue)
	if venue == "" {
		venue = strings.TrimSpace(c.Source)
	}
	if venue == "" {
		venue = "arXiv"
	}
	auth := strings.TrimSpace(c.Authors)
	if auth == "" {
		auth = "Anonymous"
	}
	return fmt.Sprintf("@article{%s,\n  title={%s},\n  author={%s},\n  journal={%s},\n  year={%s},\n  url={%s}\n}",
		c.CiteKey, c.Title, auth, venue, yr, c.URL)
}

func fallbackCardFromRaw(r RawPaper) PaperCard {
	abs := strings.TrimSpace(r.Abstract)
	summary := abs
	if len(summary) > 260 {
		summary = summary[:260] + "..."
	}
	card := PaperCard{
		CiteKey:     MakeCiteKey(r.Authors, r.Year, r.Title),
		Title:       r.Title,
		Authors:     r.Authors,
		Year:        r.Year,
		Venue:       r.Venue,
		DOI:         r.DOI,
		URL:         r.URL,
		Abstract:    abs,
		Problem:     "Extracted from paper metadata/abstract.",
		Method:      summary,
		KeyFindings: summary,
		Limitations: "Abstract-only inspection; verify full-text metrics before strong claims.",
		Source:      r.Source,
	}
	card.BibTeX = BuildBibTeX(card)
	return card
}

func ExtractPaperCardsParallel(ctx context.Context, raws []RawPaper, model string, concurrency int, llmCfg ...llm.CallRequest) []PaperCard {
	if len(raws) == 0 {
		return nil
	}
	if concurrency < 1 {
		concurrency = 3
	}
	out := make([]PaperCard, len(raws))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var baseCfg llm.CallRequest
	if len(llmCfg) > 0 {
		baseCfg = llmCfg[0]
	}

	for i, r := range raws {
		wg.Add(1)
		go func(idx int, item RawPaper) {
			defer wg.Done()
			card := fallbackCardFromRaw(item)
			if strings.TrimSpace(model) == "" || strings.TrimSpace(item.Abstract) == "" {
				out[idx] = card
				return
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				out[idx] = card
				return
			}
			sys := "You are an academic paper reader. Extract concise structured fields strictly from the given title and abstract. Never invent datasets, numbers, or claims. Return strict JSON with keys: problem, method, datasets (string array), metrics (string array), key_findings, limitations."
			usr := fmt.Sprintf("Title: %s\nAuthors: %s\nYear: %d\nAbstract: %s", item.Title, item.Authors, item.Year, item.Abstract)
			req := baseCfg
			req.SystemInput = sys
			req.UserInput = usr
			req.Model = model
			req.MaxCompletionTokens = 700
			req.Timeout = 40 * time.Second
			req.Node = "paper_reader_worker"
			if resp, err := llm.CallLLM(ctx, req); err == nil {
				var parsed struct {
					Problem     string   `json:"problem"`
					Method      string   `json:"method"`
					Datasets    []string `json:"datasets"`
					Metrics     []string `json:"metrics"`
					KeyFindings string   `json:"key_findings"`
					Limitations string   `json:"limitations"`
				}
				rawJSON := extractJSONObject(resp.Content)
				if json.Unmarshal([]byte(rawJSON), &parsed) == nil {
					if strings.TrimSpace(parsed.Problem) != "" {
						card.Problem = parsed.Problem
					}
					if strings.TrimSpace(parsed.Method) != "" {
						card.Method = parsed.Method
					}
					if len(parsed.Datasets) > 0 {
						card.Datasets = parsed.Datasets
					}
					if len(parsed.Metrics) > 0 {
						card.Metrics = parsed.Metrics
					}
					if strings.TrimSpace(parsed.KeyFindings) != "" {
						card.KeyFindings = parsed.KeyFindings
					}
					if strings.TrimSpace(parsed.Limitations) != "" {
						card.Limitations = parsed.Limitations
					}
				}
			}
			out[idx] = card
		}(i, r)
	}
	wg.Wait()
	return out
}

func extractJSONObject(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
