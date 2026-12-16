package ctxeng

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"thesisloom/internal/rag"
)

var (
	negPatZH = regexp.MustCompile(`(?:不要|严禁|禁止|不得|避免|切忌)[^\n。；;]{2,80}`)
	negPatEN = regexp.MustCompile(`(?i)(?:do not|never|must not|avoid|forbid|prohibit)[^\n.;]{2,100}`)
	termPat  = regexp.MustCompile(`\b([A-Z][A-Za-z0-9\-]{2,16})\s*\(([^()]{3,60})\)`)
	termRev  = regexp.MustCompile(`([A-Za-z][A-Za-z\s\-]{3,50})\s*\(([A-Z][A-Za-z0-9\-]{2,12})\)`)
)

type ConstraintLedger struct {
	CoreThesis                string            `json:"core_thesis"`
	TerminologyGlossary       map[string]string `json:"terminology_glossary"`
	NegativeConstraints       []string          `json:"negative_constraints"`
	OutlineAnchors            []string          `json:"outline_anchors"`
	CompletedSectionSummaries map[string]string `json:"completed_section_summaries"`
	LockedCitationIDs         []string          `json:"locked_citation_ids"`
}

func NewConstraintLedger() *ConstraintLedger {
	return &ConstraintLedger{
		TerminologyGlossary:       make(map[string]string),
		NegativeConstraints:       []string{},
		OutlineAnchors:            []string{},
		CompletedSectionSummaries: make(map[string]string),
		LockedCitationIDs:         []string{},
	}
}

func ConstraintLedgerFromMap(raw any) *ConstraintLedger {
	if cl, ok := raw.(*ConstraintLedger); ok && cl != nil {
		return cl
	}
	cl := NewConstraintLedger()
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return cl
	}
	cl.CoreThesis = strings.TrimSpace(asString(m["core_thesis"], ""))
	if tg, ok := m["terminology_glossary"].(map[string]any); ok {
		for k, v := range tg {
			cl.TerminologyGlossary[k] = asString(v, "")
		}
	} else if tg2, ok := m["terminology_glossary"].(map[string]string); ok {
		for k, v := range tg2 {
			cl.TerminologyGlossary[k] = v
		}
	}
	cl.NegativeConstraints = toStringSlice(m["negative_constraints"])
	cl.OutlineAnchors = toStringSlice(m["outline_anchors"])
	cl.LockedCitationIDs = toStringSlice(m["locked_citation_ids"])
	if cs, ok := m["completed_section_summaries"].(map[string]any); ok {
		for k, v := range cs {
			cl.CompletedSectionSummaries[k] = asString(v, "")
		}
	} else if cs2, ok := m["completed_section_summaries"].(map[string]string); ok {
		for k, v := range cs2 {
			cl.CompletedSectionSummaries[k] = v
		}
	}
	return cl
}

func (l *ConstraintLedger) ToMap() map[string]any {
	b, _ := json.Marshal(l)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func (l *ConstraintLedger) AddNegativeConstraint(rule string) {
	cleaned := strings.Join(strings.Fields(rule), " ")
	if cleaned == "" {
		return
	}
	for _, r := range l.NegativeConstraints {
		if r == cleaned {
			return
		}
	}
	l.NegativeConstraints = append(l.NegativeConstraints, cleaned)
}

func (l *ConstraintLedger) RegisterTerm(symbol, defn string) {
	sym := strings.TrimSpace(symbol)
	df := strings.TrimSpace(defn)
	if sym == "" || df == "" {
		return
	}
	if _, exists := l.TerminologyGlossary[sym]; !exists {
		l.TerminologyGlossary[sym] = df
	}
}

func (l *ConstraintLedger) LockCitation(docID string) {
	did := strings.TrimSpace(docID)
	if did == "" {
		return
	}
	for _, existing := range l.LockedCitationIDs {
		if existing == did {
			return
		}
	}
	l.LockedCitationIDs = append(l.LockedCitationIDs, did)
}

func (l *ConstraintLedger) UpdateSectionSummary(sectionID, summary string) {
	sid := strings.TrimSpace(sectionID)
	sum := strings.TrimSpace(summary)
	if sid == "" || sum == "" {
		return
	}
	if len(sum) > 280 {
		sum = sum[:280]
	}
	l.CompletedSectionSummaries[sid] = sum
}

func (l *ConstraintLedger) IngestTextConstraints(text string) map[string]int {
	added := map[string]int{"constraints": 0, "terms": 0, "citations": 0}
	for _, re := range []*regexp.Regexp{negPatZH, negPatEN} {
		for _, m := range re.FindAllString(text, -1) {
			before := len(l.NegativeConstraints)
			l.AddNegativeConstraint(m)
			if len(l.NegativeConstraints) > before {
				added["constraints"]++
			}
		}
	}
	for _, m := range termPat.FindAllStringSubmatch(text, -1) {
		before := len(l.TerminologyGlossary)
		l.RegisterTerm(m[1], m[2])
		if len(l.TerminologyGlossary) > before {
			added["terms"]++
		}
	}
	for _, m := range termRev.FindAllStringSubmatch(text, -1) {
		before := len(l.TerminologyGlossary)
		l.RegisterTerm(m[2], m[1])
		if len(l.TerminologyGlossary) > before {
			added["terms"]++
		}
	}
	for _, did := range rag.ExtractCitations(text) {
		before := len(l.LockedCitationIDs)
		l.LockCitation(did)
		if len(l.LockedCitationIDs) > before {
			added["citations"]++
		}
	}
	return added
}

func (l *ConstraintLedger) RenderPinnedBlock() string {
	anchors := l.OutlineAnchors
	if len(anchors) > 20 {
		anchors = anchors[:20]
	}
	cites := l.LockedCitationIDs
	if len(cites) > 60 {
		cites = cites[:60]
	}
	payload := map[string]any{
		"core_thesis":                 l.CoreThesis,
		"terminology_glossary":        l.TerminologyGlossary,
		"negative_constraints":        l.NegativeConstraints,
		"outline_anchors":             anchors,
		"locked_citation_ids":         cites,
		"completed_section_summaries": l.CompletedSectionSummaries,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return "<Constraint_Ledger_Pinned>\n" + string(b) + "\n</Constraint_Ledger_Pinned>"
}

type ContextCompactor struct {
	MaxContextTokens   int
	WatermarkRatio     float64
	KeepRecentMessages int
	Summarizer         func(middleText string) (string, error)
}

func NewContextCompactor(maxTokens int, watermark float64, keepRecent int, summarizer func(string) (string, error)) *ContextCompactor {
	if maxTokens < 200 {
		maxTokens = 16000
	}
	if watermark <= 0 {
		watermark = 0.65
	}
	if watermark < 0.30 {
		watermark = 0.30
	}
	if watermark > 0.95 {
		watermark = 0.95
	}
	if keepRecent < 2 {
		keepRecent = 4
	}
	return &ContextCompactor{
		MaxContextTokens:   maxTokens,
		WatermarkRatio:     watermark,
		KeepRecentMessages: keepRecent,
		Summarizer:         summarizer,
	}
}

func (c *ContextCompactor) EstimateMessagesTokens(messages []map[string]any) int {
	total := 0
	for _, m := range messages {
		if m == nil {
			continue
		}
		total += rag.EstimateTokens(asString(m["content"], "")) + 6
		if tc := m["tool_calls"]; tc != nil {
			if b, err := json.Marshal(tc); err == nil {
				total += rag.EstimateTokens(string(b))
			}
		}
	}
	return total
}

func (c *ContextCompactor) NeedsCompaction(messages []map[string]any) bool {
	threshold := int(float64(c.MaxContextTokens) * c.WatermarkRatio)
	return c.EstimateMessagesTokens(messages) >= threshold
}

func (c *ContextCompactor) deterministicSummary(dropped []map[string]any) string {
	var bullets []string
	for idx, m := range dropped {
		if idx >= 20 {
			break
		}
		role := asString(m["role"], "msg")
		name := asString(m["name"], "")
		content := strings.Join(strings.Fields(asString(m["content"], "")), " ")
		if len(content) > 180 {
			content = content[:180] + "..."
		}
		prefix := role
		if name != "" {
			prefix = fmt.Sprintf("%s(%s)", role, name)
		}
		bullets = append(bullets, fmt.Sprintf("- Turn %d [%s]: %s", idx+1, prefix, content))
	}
	return "[Compacted Trajectory Summary]\n" + strings.Join(bullets, "\n")
}

func (c *ContextCompactor) Compact(messages []map[string]any, ledger *ConstraintLedger, force bool) ([]map[string]any, map[string]any) {
	beforeTok := c.EstimateMessagesTokens(messages)
	if !force && !c.NeedsCompaction(messages) {
		return messages, map[string]any{"compacted": false, "before_tokens": beforeTok, "after_tokens": beforeTok, "backfilled": []string{}}
	}
	var sysMsgs, nonSys []map[string]any
	for _, m := range messages {
		if asString(m["role"], "") == "system" {
			sysMsgs = append(sysMsgs, m)
		} else {
			nonSys = append(nonSys, m)
		}
	}
	if len(nonSys) <= c.KeepRecentMessages+1 {
		return messages, map[string]any{"compacted": false, "before_tokens": beforeTok, "after_tokens": beforeTok, "backfilled": []string{}}
	}
	splitIdx := len(nonSys) - c.KeepRecentMessages
	middle := nonSys[:splitIdx]
	recent := nonSys[splitIdx:]

	var midParts []string
	for _, m := range middle {
		midParts = append(midParts, asString(m["content"], ""))
	}
	midText := strings.Join(midParts, "\n")
	ledger.IngestTextConstraints(midText)

	expectedCites := make(map[string]bool)
	for _, cid := range rag.ExtractCitations(midText) {
		expectedCites[cid] = true
	}
	for _, cid := range ledger.LockedCitationIDs {
		expectedCites[cid] = true
	}
	expectedTerms := make(map[string]bool)
	for k := range ledger.TerminologyGlossary {
		if strings.Contains(midText, k) {
			expectedTerms[k] = true
		}
	}
	sumText := ""
	if c.Summarizer != nil {
		if s, err := c.Summarizer(midText); err == nil {
			sumText = strings.TrimSpace(s)
		}
	}
	if sumText == "" {
		sumText = c.deterministicSummary(middle)
	}
	var recentParts []string
	for _, m := range recent {
		recentParts = append(recentParts, asString(m["content"], ""))
	}
	retained := sumText + "\n" + strings.Join(recentParts, "\n")
	sumText, backfilled := backfillLostEntities(sumText, retained, expectedCites, expectedTerms, ledger)

	pinned := map[string]any{"role": "system", "content": ledger.RenderPinnedBlock()}
	var newMsgs []map[string]any
	for _, m := range sysMsgs {
		if !strings.Contains(asString(m["content"], ""), "<Constraint_Ledger_Pinned>") {
			newMsgs = append(newMsgs, m)
		}
	}
	newMsgs = append(newMsgs, pinned, map[string]any{"role": "assistant", "content": sumText})
	newMsgs = append(newMsgs, recent...)
	afterTok := c.EstimateMessagesTokens(newMsgs)
	saved := beforeTok - afterTok
	if saved < 0 {
		saved = 0
	}
	return newMsgs, map[string]any{
		"compacted": true, "before_tokens": beforeTok, "after_tokens": afterTok,
		"saved_tokens": saved, "backfilled": backfilled,
	}
}

func backfillLostEntities(sumText, retained string, expectedCites, expectedTerms map[string]bool, ledger *ConstraintLedger) (string, []string) {
	var missingCites, missingTerms []string
	for c := range expectedCites {
		if !strings.Contains(retained, c) {
			missingCites = append(missingCites, c)
		}
	}
	for t := range expectedTerms {
		if !strings.Contains(retained, t) {
			missingTerms = append(missingTerms, t)
		}
	}
	sort.Strings(missingCites)
	sort.Strings(missingTerms)
	backfilled := []string{}
	if len(missingCites) == 0 && len(missingTerms) == 0 {
		return sumText, backfilled
	}
	lines := []string{"\n[Backfilled Verified Entities — Anti-Loss Guard]"}
	if len(missingCites) > 0 {
		n := len(missingCites)
		if n > 40 {
			n = 40
		}
		var tags []string
		for _, c := range missingCites[:n] {
			tags = append(tags, fmt.Sprintf("[cite:%s]", c))
			backfilled = append(backfilled, c)
		}
		lines = append(lines, "- Preserved Citations: "+strings.Join(tags, ", "))
	}
	if len(missingTerms) > 0 {
		n := len(missingTerms)
		if n > 25 {
			n = 25
		}
		var pairs []string
		for _, t := range missingTerms[:n] {
			pairs = append(pairs, fmt.Sprintf("%s=%s", t, ledger.TerminologyGlossary[t]))
			backfilled = append(backfilled, t)
		}
		lines = append(lines, "- Preserved Terms: "+strings.Join(pairs, ", "))
	}
	return sumText + "\n" + strings.Join(lines, "\n"), backfilled
}

func asString(v any, fb string) string {
	if v == nil {
		return fb
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func toStringSlice(raw any) []string {
	out := []string{}
	switch xs := raw.(type) {
	case []string:
		for _, s := range xs {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
	case []any:
		for _, item := range xs {
			if t := strings.TrimSpace(asString(item, "")); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}
