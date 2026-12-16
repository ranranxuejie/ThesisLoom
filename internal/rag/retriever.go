package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/httpclient"
	"thesisloom/internal/observability"
	"thesisloom/internal/paths"
)

type RetrievalHit struct {
	DocID            string  `json:"doc_id"`
	ParentID         string  `json:"parent_id"`
	ChunkID          string  `json:"chunk_id"`
	Title            string  `json:"title"`
	SourceType       string  `json:"source_type"`
	PageOrSection    string  `json:"page_or_section"`
	Year             *int    `json:"year"`
	URL              string  `json:"url"`
	Score            float64 `json:"score"`
	BM25Rank         *int    `json:"bm25_rank"`
	DenseRank        *int    `json:"dense_rank"`
	MatchedChildText string  `json:"matched_child_text"`
	ParentText       string  `json:"parent_text"`
}

type HybridRetriever struct {
	mu           sync.RWMutex
	Embedder     Embedder
	K1           float64
	B            float64
	RRFK         int
	RerankURL    string
	RerankAPIKey string
	RerankModel  string

	Parents     map[string]ParentChunk
	Children    []ChildChunk
	DocRegistry map[string]ChunkMetadata

	childTokens [][]string
	childTF     []map[string]int
	df          map[string]int
	avgDL       float64
	embeddings  [][]float32
	dirty       bool
}

func NewHybridRetriever(embedder Embedder) *HybridRetriever {
	if embedder == nil {
		embedder = NewAPIEmbedder("", "", "", 384)
	}
	rerankModel := strings.TrimSpace(os.Getenv("THESISLOOM_RERANK_MODEL"))
	if rerankModel == "" {
		rerankModel = "Qwen3-Reranker"
	}
	return &HybridRetriever{
		Embedder:     embedder,
		K1:           1.5,
		B:            0.75,
		RRFK:         60,
		RerankURL:    strings.TrimSpace(os.Getenv("THESISLOOM_RERANK_URL")),
		RerankAPIKey: strings.TrimSpace(os.Getenv("THESISLOOM_RERANK_KEY")),
		RerankModel:  rerankModel,
		Parents:      make(map[string]ParentChunk),
		DocRegistry:  make(map[string]ChunkMetadata),
		df:           make(map[string]int),
		avgDL:        1.0,
	}
}

func (r *HybridRetriever) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Parents = make(map[string]ParentChunk)
	r.Children = nil
	r.DocRegistry = make(map[string]ChunkMetadata)
	r.childTokens = nil
	r.childTF = nil
	r.df = make(map[string]int)
	r.avgDL = 1.0
	r.embeddings = nil
	r.dirty = false
}

func (r *HybridRetriever) AddDocument(text, docID, title, sourceType string, year *int, url, authors string) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.DocRegistry[docID]; exists {
		for k, v := range r.Parents {
			if v.Metadata.DocID == docID {
				delete(r.Parents, k)
			}
		}
		kept := r.Children[:0]
		for _, c := range r.Children {
			if c.Metadata.DocID != docID {
				kept = append(kept, c)
			}
		}
		r.Children = kept
	}
	parents, children := ChunkDocumentParentChild(text, docID, title, sourceType, year, url, authors, 1000, 250, 35)
	for _, p := range parents {
		r.Parents[p.ParentID] = p
	}
	r.Children = append(r.Children, children...)
	if len(parents) > 0 {
		r.DocRegistry[docID] = parents[0].Metadata
	}
	r.dirty = true
	return len(children)
}

func (r *HybridRetriever) AddPapers(papers []map[string]any) int {
	total := 0
	for idx, p := range papers {
		if p == nil {
			continue
		}
		title := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["title"], "")))
		abstract := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["abstract"], "")))
		if title == "" && abstract == "" {
			continue
		}
		urlStr := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["url"], "")))
		authors := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["authors"], "")))
		venue := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["venue"], "")))
		var yearPtr *int
		if yStr := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["year"], ""))); yStr != "" {
			if yVal, err := strconv.Atoi(yStr); err == nil {
				yearPtr = &yVal
			}
		}
		docID := strings.TrimSpace(fmt.Sprintf("%v", nonNil(p["doc_id"], "")))
		if docID == "" {
			key := urlStr
			if key == "" {
				key = title
			}
			docID = MakeDocID(fmt.Sprintf("paper%d", idx+1), key)
		}
		yearLabel := "N/A"
		if yearPtr != nil {
			yearLabel = strconv.Itoa(*yearPtr)
		}
		if title == "" {
			title = docID
		}
		body := fmt.Sprintf("# %s\nAuthors: %s\nYear: %s\nVenue: %s\nURL: %s\n\n%s", title, authors, yearLabel, venue, urlStr, abstract)
		total += r.AddDocument(body, docID, title, "paper", yearPtr, urlStr, authors)
	}
	return total
}

func nonNil(v, fb any) any {
	if v == nil {
		return fb
	}
	return v
}

func (r *HybridRetriever) rebuildIndicesLocked() {
	r.childTokens = make([][]string, len(r.Children))
	r.childTF = make([]map[string]int, len(r.Children))
	r.df = make(map[string]int)
	totalLen := 0
	texts := make([]string, len(r.Children))
	for i, ch := range r.Children {
		idxText := ch.Metadata.Title + " " + ch.Metadata.PageOrSection + " " + ch.Text
		toks := TokenizeMixed(idxText)
		r.childTokens[i] = toks
		totalLen += len(toks)
		tf := make(map[string]int)
		for _, t := range toks {
			tf[t]++
		}
		r.childTF[i] = tf
		for t := range tf {
			r.df[t]++
		}
		texts[i] = ch.Metadata.Title + "\n" + ch.Text
	}
	if len(r.Children) > 0 {
		r.avgDL = float64(totalLen) / float64(len(r.Children))
		r.embeddings = r.Embedder.EmbedTexts(texts)
	} else {
		r.avgDL = 1.0
		r.embeddings = nil
	}
	r.dirty = false
}

func matchesFilters(meta ChunkMetadata, filters map[string]any) bool {
	if len(filters) == 0 {
		return true
	}
	if st, ok := filters["source_type"].(string); ok && st != "" && !strings.EqualFold(meta.SourceType, st) {
		return false
	}
	if dids, ok := filters["doc_ids"].([]string); ok && len(dids) > 0 {
		found := false
		for _, d := range dids {
			if d == meta.DocID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if ymin, ok := asIntAny(filters["year_min"]); ok {
		if meta.Year == nil || *meta.Year < ymin {
			return false
		}
	}
	if ymax, ok := asIntAny(filters["year_max"]); ok {
		if meta.Year == nil || *meta.Year > ymax {
			return false
		}
	}
	return true
}

func asIntAny(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	default:
		return 0, false
	}
}

type idxScore struct {
	idx   int
	score float64
}

func (r *HybridRetriever) bm25ScoresLocked(query string, allowed []int) []idxScore {
	qToks := TokenizeMixed(query)
	if len(qToks) == 0 || len(allowed) == 0 {
		return nil
	}
	nDocs := float64(maxInt(1, len(r.Children)))
	var scored []idxScore
	for _, idx := range allowed {
		tfMap := r.childTF[idx]
		dl := float64(maxInt(1, len(r.childTokens[idx])))
		score := 0.0
		for _, t := range qToks {
			tf := float64(tfMap[t])
			if tf == 0 {
				continue
			}
			df := float64(r.df[t])
			idf := math.Log(1.0 + (nDocs-df+0.5)/(df+0.5))
			denom := tf + r.K1*(1.0-r.B+r.B*(dl/r.avgDL))
			if denom < 1e-9 {
				denom = 1e-9
			}
			score += idf * ((tf * (r.K1 + 1.0)) / denom)
		}
		if score > 0 {
			scored = append(scored, idxScore{idx, score})
		}
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
	return scored
}

func (r *HybridRetriever) denseScoresLocked(query string, allowed []int) []idxScore {
	if len(allowed) == 0 || len(r.embeddings) == 0 {
		return nil
	}
	qVec := r.Embedder.EmbedQuery(query)
	var scored []idxScore
	for _, idx := range allowed {
		if idx < len(r.embeddings) {
			sim := DotProduct(r.embeddings[idx], qVec)
			if sim > 0 {
				scored = append(scored, idxScore{idx, sim})
			}
		}
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
	return scored
}

func rerankBonus(query string, child ChildChunk) float64 {
	ql := strings.ToLower(strings.TrimSpace(query))
	hay := strings.ToLower(child.Metadata.Title + " " + child.Text)
	bonus := 0.0
	if len(ql) >= 4 && strings.Contains(hay, ql) {
		bonus += 0.015
	}
	qToks := toSet(TokenizeMixed(query))
	if len(qToks) > 0 {
		titleToks := toSet(TokenizeMixed(child.Metadata.Title))
		textToks := toSet(TokenizeMixed(child.Text))
		bonus += 0.010 * (float64(intersectCount(qToks, titleToks)) / float64(len(qToks)))
		bonus += 0.008 * (float64(intersectCount(qToks, textToks)) / float64(len(qToks)))
	}
	return bonus
}

func (r *HybridRetriever) callRemoteRerank(query string, docs []string) map[int]float64 {
	if r.RerankURL == "" || r.RerankAPIKey == "" || len(docs) == 0 {
		return nil
	}
	raw := strings.TrimRight(r.RerankURL, "/")
	urlStr := raw
	if !strings.HasSuffix(strings.ToLower(raw), "/rerank") {
		urlStr = httpclient.NormalizeV1BaseURL(raw) + "/rerank"
	}
	payload, _ := json.Marshal(map[string]any{
		"model": r.RerankModel, "query": query, "documents": docs, "top_n": len(docs),
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, urlStr, bytes.NewReader(payload))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", httpclient.AuthHeader(r.RerankAPIKey))
	resp, err := httpclient.NewClient(urlStr, 15*time.Second).Do(req)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	var parsed struct {
		Results []map[string]any `json:"results"`
		Data    []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	items := parsed.Results
	if len(items) == 0 {
		items = parsed.Data
	}
	out := make(map[int]float64)
	for _, it := range items {
		idx, ok1 := asIntAny(it["index"])
		sc, ok2 := it["relevance_score"].(float64)
		if !ok2 {
			sc, ok2 = it["score"].(float64)
		}
		if ok1 && ok2 {
			out[idx] = sc
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (r *HybridRetriever) Search(query string, topK int, filters map[string]any, mode string, rerank bool) []RetrievalHit {
	if topK < 1 {
		topK = 5
	}
	if mode == "" {
		mode = "hybrid"
	}
	qPreview := query
	if len(qPreview) > 120 {
		qPreview = qPreview[:120]
	}
	_, sp, endSpan := observability.StartSpan(context.Background(), "rag.search:"+mode, "rag", map[string]any{
		"query": qPreview,
		"top_k": topK,
	})
	r.mu.Lock()
	if r.dirty {
		r.rebuildIndicesLocked()
	}
	if len(r.Children) == 0 {
		r.mu.Unlock()
		endSpan(nil)
		return nil
	}
	var allowed []int
	for i, c := range r.Children {
		if matchesFilters(c.Metadata, filters) {
			allowed = append(allowed, i)
		}
	}
	if len(allowed) == 0 {
		r.mu.Unlock()
		endSpan(nil)
		return nil
	}
	var bm25List, denseList []idxScore
	if mode == "hybrid" || mode == "bm25" {
		bm25List = r.bm25ScoresLocked(query, allowed)
	}
	if mode == "hybrid" || mode == "dense" {
		denseList = r.denseScoresLocked(query, allowed)
	}
	bm25Rank := make(map[int]int, len(bm25List))
	for i, s := range bm25List {
		bm25Rank[s.idx] = i + 1
	}
	denseRank := make(map[int]int, len(denseList))
	for i, s := range denseList {
		denseRank[s.idx] = i + 1
	}
	candSet := make(map[int]bool)
	for k := range bm25Rank {
		candSet[k] = true
	}
	for k := range denseRank {
		candSet[k] = true
	}
	if len(candSet) == 0 {
		r.mu.Unlock()
		endSpan(nil)
		return nil
	}
	fused := make([]idxScore, 0, len(candSet))
	for idx := range candSet {
		sc := 0.0
		if rk, ok := bm25Rank[idx]; ok {
			sc += 1.0 / float64(r.RRFK+rk)
		}
		if rk, ok := denseRank[idx]; ok {
			sc += 1.0 / float64(r.RRFK+rk)
		}
		if rerank {
			sc += rerankBonus(query, r.Children[idx])
		}
		fused = append(fused, idxScore{idx, sc})
	}
	sort.Slice(fused, func(i, j int) bool { return fused[i].score > fused[j].score })

	if rerank && r.RerankURL != "" && r.RerankAPIKey != "" && len(fused) > 0 {
		nTop := minInt(20, len(fused))
		docs := make([]string, nTop)
		for i := 0; i < nTop; i++ {
			ch := r.Children[fused[i].idx]
			docs[i] = ch.Metadata.Title + "\n" + ch.Text
		}
		if remote := r.callRemoteRerank(query, docs); remote != nil {
			for i := 0; i < nTop; i++ {
				fused[i].score += 0.05 * remote[i]
			}
			sort.Slice(fused[:nTop], func(i, j int) bool { return fused[i].score > fused[j].score })
		}
	}
	hits := r.buildHitsLocked(fused, bm25Rank, denseRank, topK)
	r.mu.Unlock()
	sp.Attributes["hit_count"] = len(hits)
	endSpan(nil)
	return hits
}

func (r *HybridRetriever) buildHitsLocked(fused []idxScore, bm25Rank, denseRank map[int]int, topK int) []RetrievalHit {
	hits := make([]RetrievalHit, 0, topK)
	seenParents := make(map[string]bool)
	for _, f := range fused {
		ch := r.Children[f.idx]
		if seenParents[ch.ParentID] {
			continue
		}
		seenParents[ch.ParentID] = true
		pText := ch.Text
		if p, ok := r.Parents[ch.ParentID]; ok {
			pText = p.Text
		}
		var bPtr, dPtr *int
		if v, ok := bm25Rank[f.idx]; ok {
			vv := v
			bPtr = &vv
		}
		if v, ok := denseRank[f.idx]; ok {
			vv := v
			dPtr = &vv
		}
		hits = append(hits, RetrievalHit{
			DocID: ch.Metadata.DocID, ParentID: ch.ParentID, ChunkID: ch.ChunkID,
			Title: ch.Metadata.Title, SourceType: ch.Metadata.SourceType,
			PageOrSection: ch.Metadata.PageOrSection, Year: ch.Metadata.Year, URL: ch.Metadata.URL,
			Score: math.Round(f.score*1e6) / 1e6, BM25Rank: bPtr, DenseRank: dPtr,
			MatchedChildText: ch.Text, ParentText: pText,
		})
		if len(hits) >= topK {
			break
		}
	}
	return hits
}

func (r *HybridRetriever) HasDocID(docID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.DocRegistry[strings.TrimSpace(docID)]
	return ok
}

func (r *HybridRetriever) ListDocIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.DocRegistry))
	for k := range r.DocRegistry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (r *HybridRetriever) DocCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.DocRegistry)
}

func (r *HybridRetriever) ChunkCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.Children)
}

func (r *HybridRetriever) GetDocText(docID string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	did := strings.TrimSpace(docID)
	var parts []string
	for _, p := range r.Parents {
		if p.Metadata.DocID == did {
			parts = append(parts, p.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

func (r *HybridRetriever) SaveIndex(path string) error {
	r.mu.RLock()
	parents := make([]ParentChunk, 0, len(r.Parents))
	for _, p := range r.Parents {
		parents = append(parents, p)
	}
	children := append([]ChildChunk(nil), r.Children...)
	r.mu.RUnlock()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	b, err := json.MarshalIndent(map[string]any{"parents": parents, "children": children}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (r *HybridRetriever) LoadIndex(path string) bool {
	raw, err := paths.ReadFileText(path)
	if err != nil {
		return false
	}
	var payload struct {
		Parents  []ParentChunk `json:"parents"`
		Children []ChildChunk  `json:"children"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return false
	}
	r.Clear()
	r.mu.Lock()
	for _, p := range payload.Parents {
		r.Parents[p.ParentID] = p
		r.DocRegistry[p.Metadata.DocID] = p.Metadata
	}
	r.Children = append(r.Children, payload.Children...)
	r.dirty = true
	r.mu.Unlock()
	return true
}

func IndexProjectInputs(ret *HybridRetriever, projectRoot string, extraPapers []map[string]any) int {
	root := strings.TrimSpace(projectRoot)
	if root == "" {
		root = paths.GetActiveProjectRoot()
	}
	inputsDir := filepath.Join(root, "inputs")
	totalChunks := 0
	if entries, err := os.ReadDir(inputsDir); err == nil {
		var mds, pdfs []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			if strings.HasSuffix(low, ".md") {
				mds = append(mds, e.Name())
			} else if strings.HasSuffix(low, ".pdf") {
				pdfs = append(pdfs, e.Name())
			}
		}
		sort.Strings(mds)
		sort.Strings(pdfs)
		for _, name := range mds {
			text, err2 := paths.ReadFileText(filepath.Join(inputsDir, name))
			text = strings.TrimSpace(text)
			if err2 != nil || text == "" {
				continue
			}
			low := strings.ToLower(name)
			if low == "related_works.md" {
				if papers := ParseRelatedWorksMarkdown(text); len(papers) > 0 {
					totalChunks += ret.AddPapers(papers)
				} else {
					totalChunks += ret.AddDocument(text, "local_related_works", "Related Works", "paper", nil, "", "")
				}
			} else {
				srcType := "note"
				if strings.Contains(low, "material") {
					srcType = "material"
				}
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				totalChunks += ret.AddDocument(text, "local_"+stem, stem, srcType, nil, "", "")
			}
		}
		for _, name := range pdfs {
			txt := ExtractPDFText(filepath.Join(inputsDir, name))
			if txt != "" {
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				totalChunks += ret.AddDocument(txt, MakeDocID("pdf", stem), stem, "pdf", nil, "", "")
			}
		}
	}
	if len(extraPapers) > 0 {
		totalChunks += ret.AddPapers(extraPapers)
	}
	_ = ret.SaveIndex(filepath.Join(root, "completed_history", "rag_index.json"))
	return totalChunks
}

func GetProjectRetriever(projectRoot string, forceReindex bool) *HybridRetriever {
	root := strings.TrimSpace(projectRoot)
	if root == "" {
		root = paths.GetActiveProjectRoot()
	}
	indexPath := filepath.Join(root, "completed_history", "rag_index.json")
	ret := NewHybridRetriever(nil)
	if !forceReindex && ret.LoadIndex(indexPath) && ret.ChunkCount() > 0 {
		return ret
	}
	IndexProjectInputs(ret, root, nil)
	return ret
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

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

func intersectCount(a, b map[string]bool) int {
	c := 0
	for k := range a {
		if b[k] {
			c++
		}
	}
	return c
}
