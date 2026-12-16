package ctxeng

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/paths"
	"thesisloom/internal/rag"
)

var (
	allowedMemCategories = map[string]bool{
		"programmatic_preference": true,
		"semantic_preference":     true,
		"pitfall_rule":            true,
	}
	speculationMarkers = []string{
		"maybe", "perhaps", "might be", "unverified", "guess", "draft speculation",
		"可能", "猜测", "未经证实", "待核实", "草稿假设",
	}
	topicKeyRe = regexp.MustCompile(`[^a-zA-Z0-9_\-\p{Han}]+`)
)

type MemoryRule struct {
	RuleID        string `json:"rule_id"`
	Category      string `json:"category"`
	TopicKey      string `json:"topic_key"`
	RuleText      string `json:"rule_text"`
	ConfirmedBy   string `json:"confirmed_by"`
	UpdatedAt     string `json:"updated_at"`
	SourceProject string `json:"source_project"`
}

type LongTermMemoryStore struct {
	StorePath         string
	ConflictThreshold float64
}

func NewLongTermMemoryStore(storePath string, conflictThreshold float64) *LongTermMemoryStore {
	p := strings.TrimSpace(storePath)
	if p == "" {
		p = filepath.Join(paths.ProjectsDir(), ".long_term_memory.json")
	}
	if conflictThreshold <= 0 {
		conflictThreshold = 0.55
	}
	return &LongTermMemoryStore{StorePath: p, ConflictThreshold: conflictThreshold}
}

func jaccardSimilarity(a, b string) float64 {
	ta := make(map[string]bool)
	for _, t := range rag.TokenizeMixed(a) {
		ta[t] = true
	}
	tb := make(map[string]bool)
	for _, t := range rag.TokenizeMixed(b) {
		tb[t] = true
	}
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	union := len(tb)
	for k := range ta {
		if tb[k] {
			inter++
		} else {
			union++
		}
	}
	return float64(inter) / float64(union)
}

func (s *LongTermMemoryStore) loadAll() []MemoryRule {
	raw, err := paths.ReadFileText(s.StorePath)
	if err != nil {
		return nil
	}
	var rows []MemoryRule
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	out := make([]MemoryRule, 0, len(rows))
	for _, r := range rows {
		if strings.TrimSpace(r.RuleText) != "" {
			out = append(out, r)
		}
	}
	return out
}

func (s *LongTermMemoryStore) saveAll(rules []MemoryRule) {
	_ = os.MkdirAll(filepath.Dir(s.StorePath), 0o755)
	if b, err := json.MarshalIndent(rules, "", "  "); err == nil {
		_ = os.WriteFile(s.StorePath, append(b, '\n'), 0o644)
	}
}

func (s *LongTermMemoryStore) UpsertConfirmedRule(ruleText, category, topicKey string, confirmed bool, confirmedBy, sourceProject string) map[string]any {
	if !confirmed {
		return map[string]any{
			"ok": false, "rejected": true,
			"reason": "Unconfirmed rule rejected: only user-confirmed preferences/pitfalls may persist.",
		}
	}
	cleaned := strings.Join(strings.Fields(ruleText), " ")
	if len([]rune(cleaned)) < 4 {
		return map[string]any{"ok": false, "rejected": true, "reason": "Rule text too short."}
	}
	lower := strings.ToLower(cleaned)
	for _, marker := range speculationMarkers {
		if strings.Contains(lower, marker) {
			return map[string]any{
				"ok": false, "rejected": true,
				"reason": "Draft speculation detected; unverified claims cannot enter long-term memory.",
			}
		}
	}
	cat := strings.ToLower(strings.TrimSpace(category))
	if !allowedMemCategories[cat] {
		cat = "semantic_preference"
	}
	tkey := strings.ToLower(strings.Trim(topicKeyRe.ReplaceAllString(strings.TrimSpace(topicKey), "_"), "_"))
	if tkey == "" {
		tkey = "general"
	}
	if strings.TrimSpace(confirmedBy) == "" {
		confirmedBy = "user"
	}

	rules := s.loadAll()
	replacedIDs := []string{}
	kept := make([]MemoryRule, 0, len(rules)+1)
	for _, ex := range rules {
		sameKey := ex.Category == cat && ex.TopicKey == tkey
		sim := jaccardSimilarity(ex.RuleText, cleaned)
		if (sameKey && tkey != "general") || sim >= s.ConflictThreshold {
			replacedIDs = append(replacedIDs, ex.RuleID)
			continue
		}
		kept = append(kept, ex)
	}
	buf := make([]byte, 5)
	_, _ = rand.Read(buf)
	newRule := MemoryRule{
		RuleID:        "mem_" + hex.EncodeToString(buf),
		Category:      cat,
		TopicKey:      tkey,
		RuleText:      cleaned,
		ConfirmedBy:   confirmedBy,
		UpdatedAt:     time.Now().Format("2006-01-02 15:04:05"),
		SourceProject: sourceProject,
	}
	kept = append(kept, newRule)
	s.saveAll(kept)
	return map[string]any{
		"ok": true, "rule": newRule, "resolved_conflicts": replacedIDs, "total_rules": len(kept),
	}
}

// DeleteRule 删除一条长期记忆规则，返回是否命中。
func (s *LongTermMemoryStore) DeleteRule(ruleID string) bool {
	id := strings.TrimSpace(ruleID)
	if id == "" {
		return false
	}
	rules := s.loadAll()
	kept := make([]MemoryRule, 0, len(rules))
	removed := false
	for _, r := range rules {
		if r.RuleID == id {
			removed = true
			continue
		}
		kept = append(kept, r)
	}
	if removed {
		s.saveAll(kept)
	}
	return removed
}

func (s *LongTermMemoryStore) ListRules(category string) []map[string]any {
	rules := s.loadAll()
	out := []map[string]any{}
	for _, r := range rules {
		if category != "" && r.Category != category {
			continue
		}
		b, _ := json.Marshal(r)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		out = append(out, m)
	}
	return out
}

func (s *LongTermMemoryStore) RenderPromptBlock(limit int) string {
	if limit <= 0 {
		limit = 12
	}
	rules := s.loadAll()
	if len(rules) == 0 {
		return ""
	}
	if len(rules) > limit {
		rules = rules[len(rules)-limit:]
	}
	lines := []string{"<Long_Term_Confirmed_Preferences>"}
	for _, r := range rules {
		lines = append(lines, fmt.Sprintf("- [%s/%s] %s", r.Category, r.TopicKey, r.RuleText))
	}
	lines = append(lines, "</Long_Term_Confirmed_Preferences>")
	return strings.Join(lines, "\n")
}
