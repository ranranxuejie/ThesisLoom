package research

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thesisloom/internal/httpclient"
)

type RawPaper struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Authors  string `json:"authors"`
	Year     int    `json:"year"`
	Abstract string `json:"abstract"`
	URL      string `json:"url"`
	DOI      string `json:"doi,omitempty"`
	Venue    string `json:"venue"`
	Source   string `json:"source"`
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID        string       `xml:"id"`
	Title     string       `xml:"title"`
	Summary   string       `xml:"summary"`
	Published string       `xml:"published"`
	Authors   []atomAuthor `xml:"author"`
	DOI       string       `xml:"doi"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

func SearchArxiv(ctx context.Context, query string, limit int) ([]RawPaper, error) {
	if limit < 1 {
		limit = 6
	}
	if limit > 25 {
		limit = 25
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	u, _ := url.Parse("https://export.arxiv.org/api/query")
	params := u.Query()
	params.Set("search_query", "all:"+q)
	params.Set("start", "0")
	params.Set("max_results", strconv.Itoa(limit))
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ThesisLoom/3.0")
	resp, err := httpclient.NewClient(u.String(), 25*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("arXiv HTTP %d", resp.StatusCode)
	}
	return ParseArxivAtomXML(body)
}

func ParseArxivAtomXML(body []byte) ([]RawPaper, error) {
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, err
	}
	out := make([]RawPaper, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		title := collapseSpaces(e.Title)
		if title == "" {
			continue
		}
		var names []string
		for _, a := range e.Authors {
			if nm := strings.TrimSpace(a.Name); nm != "" {
				names = append(names, nm)
			}
		}
		yr := 0
		if len(e.Published) >= 4 {
			yr, _ = strconv.Atoi(e.Published[:4])
		}
		out = append(out, RawPaper{
			ID:       strings.TrimSpace(e.ID),
			Title:    title,
			Authors:  strings.Join(names, ", "),
			Year:     yr,
			Abstract: collapseSpaces(e.Summary),
			URL:      strings.TrimSpace(e.ID),
			DOI:      strings.TrimSpace(e.DOI),
			Venue:    "arXiv",
			Source:   "arxiv",
		})
	}
	return out, nil
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}
