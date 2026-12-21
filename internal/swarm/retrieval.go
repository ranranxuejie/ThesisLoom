package swarm

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"thesisloom/internal/events"
	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
	"thesisloom/internal/research"
)

// retrieval.go —— 检索机制。
// 复用 internal/rag 的父子分块 + BM25/Dense 混合检索 + RRF 融合，并按项目缓存索引；
// 同时提供确定性引用核验（幽灵引用 / 不忠实断言）。

type cachedRetriever struct {
	ret        *rag.HybridRetriever
	paperCount int
}

var (
	retrieverMu    sync.Mutex
	retrieverCache = map[string]*cachedRetriever{}
)

func paperCardBody(c research.PaperCard) string {
	parts := []string{c.Title}
	for _, seg := range []string{c.Abstract, c.Problem, c.Method, c.KeyFindings, c.Limitations} {
		if strings.TrimSpace(seg) != "" {
			parts = append(parts, strings.TrimSpace(seg))
		}
	}
	return strings.Join(parts, "\n")
}

func papersAsMaps(cards []research.PaperCard) []map[string]any {
	out := make([]map[string]any, 0, len(cards))
	for _, c := range cards {
		out = append(out, map[string]any{
			// 用 cite_key 作为 doc_id，保证正文里 [cite:key] 能被确定性核验命中
			"doc_id":   c.CiteKey,
			"title":    c.Title,
			"abstract": paperCardBody(c),
			"authors":  c.Authors,
			"year":     c.Year,
			"venue":    c.Venue,
			"url":      c.URL,
		})
	}
	return out
}

// projectRoot 解析项目根目录（优先注册路径，回退到 projects/<slug>）。
func (m *Manager) projectRoot(slug string) string {
	safe := paths.SafeProjectName(slug)
	if root := paths.GetProjectRootByName(safe); strings.TrimSpace(root) != "" {
		return root
	}
	return filepath.Join(paths.ProjectsDir(), safe)
}

// projectRetriever 返回项目级混合检索器（进程内缓存，PaperCard 数量变化时重建）。
func (m *Manager) projectRetriever(slug string, bb *Blackboard) *rag.HybridRetriever {
	safe := paths.SafeProjectName(slug)
	root := m.projectRoot(safe)
	var papers []research.PaperCard
	if bb != nil {
		papers = bb.PaperCards
	}

	retrieverMu.Lock()
	defer retrieverMu.Unlock()
	if c := retrieverCache[safe]; c != nil && c.paperCount == len(papers) {
		return c.ret
	}
	ret := rag.NewHybridRetriever(nil)
	indexPath := filepath.Join(root, "completed_history", "rag_index.json")
	loaded := ret.LoadIndex(indexPath) && ret.ChunkCount() > 0
	if !loaded {
		rag.IndexProjectInputs(ret, root, papersAsMaps(papers))
	} else if len(papers) > 0 {
		ret.AddPapers(papersAsMaps(papers))
	}
	retrieverCache[safe] = &cachedRetriever{ret: ret, paperCount: len(papers)}
	return ret
}

func (m *Manager) indexedChunkCount(slug string, bb *Blackboard) int {
	return m.projectRetriever(slug, bb).ChunkCount()
}

// retrieveEvidence 做一次混合检索并推送 retrieval 事件（前端可展示召回证据）。
func (m *Manager) retrieveEvidence(slug string, bb *Blackboard, query string, topK int) []rag.RetrievalHit {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	if topK <= 0 {
		topK = 5
	}
	ret := m.projectRetriever(slug, bb)
	if ret.ChunkCount() == 0 {
		return nil
	}
	hits := ret.Search(q, topK, nil, "hybrid", true)
	m.Events.Publish(events.Event{
		Project: slug, Type: "retrieval", Agent: "HybridRAG",
		Message: fmt.Sprintf("检索命中 %d 条证据", len(hits)),
		Data:    map[string]any{"query": q, "count": len(hits), "hits": hitsToMaps(hits)},
	})
	return hits
}

// hitsToMaps 把检索结果转成前端/工具可消费的紧凑结构。
func hitsToMaps(hits []rag.RetrievalHit) []map[string]any {
	rows := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		rows = append(rows, map[string]any{
			"doc_id":      h.DocID,
			"title":       h.Title,
			"source_type": h.SourceType,
			"score":       h.Score,
			"preview":     clipText(h.MatchedChildText, 140),
		})
	}
	return rows
}

func renderEvidenceBlock(hits []rag.RetrievalHit) string {
	if len(hits) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Retrieved_Evidence>\n")
	for _, h := range hits {
		sb.WriteString(fmt.Sprintf("- doc_id=%s | %s | score=%.3f\n  %s\n",
			h.DocID, clipText(h.Title, 80), h.Score, clipText(h.MatchedChildText, 360)))
	}
	sb.WriteString("</Retrieved_Evidence>")
	return sb.String()
}

// verifySectionCitations 对章节正文做确定性引用核验，并落盘到黑板。
func (m *Manager) verifySectionCitations(slug string, bb *Blackboard, sectionID, content string) *CitationReport {
	if bb == nil || strings.TrimSpace(content) == "" {
		return nil
	}
	ret := m.projectRetriever(slug, bb)
	valid := make(map[string]string, len(bb.PaperCards))
	for _, c := range bb.PaperCards {
		valid[c.CiteKey] = paperCardBody(c)
	}
	verifier := rag.NewCitationVerifier(ret, valid, 0.12, nil)
	rep := verifier.VerifyText(content, sectionID, true)

	unfaithful := make([]string, 0, len(rep.UnfaithfulClaims))
	for i, uf := range rep.UnfaithfulClaims {
		if i >= 8 {
			break
		}
		unfaithful = append(unfaithful, clipText(uf.Sentence+" <- "+uf.Reason, 200))
	}
	out := CitationReport{
		SectionID:         sectionID,
		TotalCitations:    rep.TotalCitations,
		ValidCitations:    rep.ValidCitations,
		GhostCitations:    rep.GhostCitations,
		UnfaithfulClaims:  unfaithful,
		GroundingRate:     rep.GroundingRate,
		HallucinationRate: rep.HallucinationRate,
		Passed:            rep.Passed,
		CheckedAt:         nowISO(),
	}
	if out.GhostCitations == nil {
		out.GhostCitations = []string{}
	}

	_, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		replaced := false
		for i := range cur.CitationReports {
			if cur.CitationReports[i].SectionID == sectionID {
				cur.CitationReports[i] = out
				replaced = true
				break
			}
		}
		if !replaced {
			cur.CitationReports = append(cur.CitationReports, out)
		}
		return nil
	})
	if err == nil {
		m.Events.Publish(events.Event{
			Project: slug, Type: "audit_done", Agent: "CitationVerifier",
			Message: fmt.Sprintf("引用核验 %s：落地率 %.1f%%%s", sectionID, out.GroundingRate*100,
				map[bool]string{true: "", false: "（存在幽灵引用）"}[out.Passed]),
			Data: map[string]any{"report": out},
		})
	}
	return &out
}

// VerifyAllCitations 重新核验所有已撰写章节的引用（画布「重新核验」按钮与导出前调用）。
func (m *Manager) VerifyAllCitations(slug string) []CitationReport {
	// 重新核验时顺便重建声明图，避免旧版切句器留下的碎片声明继续污染指标。
	if _, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		rebuildClaimsAndAudit(cur)
		return nil
	}); err != nil {
		return nil
	}
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return nil
	}
	reports := make([]CitationReport, 0, len(bb.Sections))
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		if rep := m.verifySectionCitations(slug, bb, s.ID, s.Content); rep != nil {
			reports = append(reports, *rep)
		}
	}
	return reports
}

// ---------- 领域检索单元（DSH 没有的三类检索） ----------

// searchClaims 在论点-证据图上检索，而不是在文本块上检索。
func (m *Manager) searchClaims(bb *Blackboard, query string, limit int) []map[string]any {
	if bb == nil {
		return nil
	}
	if limit <= 0 {
		limit = 5
	}
	type scored struct {
		row   map[string]any
		score float64
	}
	var rows []scored
	for _, c := range bb.ClaimGraph.Claims {
		score := jaccardSimilarity(query, c.Statement)
		if score <= 0 {
			continue
		}
		rows = append(rows, scored{score: score, row: map[string]any{
			"id": c.ID, "section_id": c.SectionID, "statement": clipText(c.Statement, 220),
			"claim_type": c.ClaimType, "status": c.Status, "citations": c.Citations,
		}})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].score > rows[j].score })
	out := make([]map[string]any, 0, limit)
	for i, r := range rows {
		if i >= limit {
			break
		}
		r.row["score"] = r.score
		out = append(out, r.row)
	}
	return out
}

// searchPastDecisions 检索情景记忆 + 历史对话 + 任务板结果。
func (m *Manager) searchPastDecisions(slug string, bb *Blackboard, query string, limit int) []map[string]any {
	if bb == nil {
		return nil
	}
	if limit <= 0 {
		limit = 5
	}
	type scored struct {
		row   map[string]any
		score float64
	}
	var rows []scored
	for _, e := range bb.EpisodicMemory {
		score := jaccardSimilarity(query, e.Summary+" "+e.Feedback)
		if score <= 0 {
			continue
		}
		rows = append(rows, scored{score: score, row: map[string]any{
			"kind": "episodic", "sub_kind": e.Kind, "summary": clipText(e.Summary, 200),
			"feedback": clipText(e.Feedback, 160), "section_id": e.SectionID, "timestamp": e.Timestamp,
		}})
	}
	for _, msg := range bb.ChatHistory {
		score := jaccardSimilarity(query, msg.Content)
		if score < 0.15 {
			continue
		}
		rows = append(rows, scored{score: score * 0.9, row: map[string]any{
			"kind": "chat", "role": msg.Role, "summary": clipText(msg.Content, 200), "timestamp": msg.Timestamp,
		}})
	}
	for _, t := range bb.Board {
		if strings.TrimSpace(t.Result) == "" {
			continue
		}
		score := jaccardSimilarity(query, t.Subject+" "+t.Result)
		if score <= 0 {
			continue
		}
		rows = append(rows, scored{score: score * 0.85, row: map[string]any{
			"kind": "board", "task_id": t.ID, "subject": t.Subject, "result": clipText(t.Result, 200),
		}})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].score > rows[j].score })
	out := make([]map[string]any, 0, limit)
	for i, r := range rows {
		if i >= limit {
			break
		}
		r.row["score"] = r.score
		out = append(out, r.row)
	}
	return out
}

// searchMemory 检索长期规则与项目级记忆。
func (m *Manager) searchMemory(slug, query string, limit int) []map[string]any {
	if limit <= 0 {
		limit = 5
	}
	type scored struct {
		row   map[string]any
		score float64
	}
	var rows []scored
	for _, r := range longTermStore().ListRules("") {
		text := asStrLocal(r["rule_text"])
		score := jaccardSimilarity(query, text)
		if score <= 0 {
			continue
		}
		rows = append(rows, scored{score: score, row: map[string]any{
			"layer": "user", "category": r["category"], "topic": r["topic_key"],
			"text": clipText(text, 200), "updated_at": r["updated_at"],
		}})
	}
	if txt, err := paths.ReadFileText(m.projectMemoryPath(slug)); err == nil {
		for _, ln := range strings.Split(txt, "\n") {
			line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "-"))
			if len([]rune(line)) < 8 {
				continue
			}
			score := jaccardSimilarity(query, line)
			if score <= 0 {
				continue
			}
			rows = append(rows, scored{score: score * 0.95, row: map[string]any{
				"layer": "project", "text": clipText(line, 200),
			}})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].score > rows[j].score })
	out := make([]map[string]any, 0, limit)
	for i, r := range rows {
		if i >= limit {
			break
		}
		r.row["score"] = r.score
		out = append(out, r.row)
	}
	return out
}
