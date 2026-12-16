package swarm

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"thesisloom/internal/events"
	"thesisloom/internal/rag"
)

// handoff.go —— worker → Lead 的结构化交接。
//
// 对齐 DSH「父级只收完成通知」的隔离原则：章节全文留在黑板/artifact，
// Lead 上下文只拿摘要 + 引用 + 论点 + 待办，从结构上防止上下文爆炸。

var (
	openQuestionRe = regexp.MustCompile(`(【待补充】|\[待补充\]|TODO|TBD|待核实|待确认|\?\?)`)
	sentenceSplit  = regexp.MustCompile(`[。；;.\n]+`)
)

func summarizeForHandoff(content string, maxRunes int) string {
	var lines []string
	for _, ln := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") {
			continue
		}
		lines = append(lines, t)
	}
	joined := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	r := []rune(joined)
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}

func extractClaimSentences(content string, limit int) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range sentenceSplit.Split(content, -1) {
		s := strings.TrimSpace(raw)
		if len([]rune(s)) < 8 {
			continue
		}
		hasNumber := regexp.MustCompile(`\d`).MatchString(s)
		hasCite := strings.Contains(s, "[cite:")
		if !hasNumber && !hasCite {
			continue
		}
		clip := clipText(s, 160)
		if seen[clip] {
			continue
		}
		seen[clip] = true
		out = append(out, clip)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func extractOpenQuestions(content string, limit int) []string {
	r := []rune(content)
	var out []string
	for _, m := range openQuestionRe.FindAllStringIndex(content, -1) {
		// FindAllStringIndex 返回字节偏移，这里换算成 rune 偏移再切片
		runeStart := len([]rune(content[:m[0]]))
		runeEnd := len([]rune(content[:m[1]]))
		start := runeStart - 40
		if start < 0 {
			start = 0
		}
		end := runeEnd + 60
		if end > len(r) {
			end = len(r)
		}
		if start >= len(r) {
			continue
		}
		frag := clipText(string(r[start:end]), 120)
		dup := false
		for _, ex := range out {
			if ex == frag {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, frag)
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// BuildHandoff 从章节正文生成结构化交接。
func BuildHandoff(section SectionDoc, content string) SectionHandoff {
	cleaned := strings.TrimSpace(content)
	cites := rag.ExtractCitations(cleaned)
	if cites == nil {
		cites = []string{}
	}
	claims := extractClaimSentences(cleaned, 6)
	if claims == nil {
		claims = []string{}
	}
	open := extractOpenQuestions(cleaned, 5)
	if open == nil {
		open = []string{}
	}
	return SectionHandoff{
		SectionID:     section.ID,
		Title:         section.Title,
		Summary200:    summarizeForHandoff(cleaned, 200),
		Citations:     cites,
		Claims:        claims,
		OpenQuestions: open,
		CharCount:     len([]rune(cleaned)),
		UpdatedAt:     nowISO(),
	}
}

// SaveHandoff 持久化交接并广播。
func (m *Manager) SaveHandoff(slug string, h SectionHandoff) {
	if strings.TrimSpace(h.SectionID) == "" {
		return
	}
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		if cur.Handoffs == nil {
			cur.Handoffs = map[string]SectionHandoff{}
		}
		cur.Handoffs[h.SectionID] = h
		cur.ContextState.HandoffCount = len(cur.Handoffs)
		return nil
	})
	if err != nil || bb == nil {
		return
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "handoff_update", Agent: "Handoff",
		Message: fmt.Sprintf("章节交接：%s（%d 字，引用 %d，待办 %d）", h.Title, h.CharCount, len(h.Citations), len(h.OpenQuestions)),
		Data:    map[string]any{"handoff": h, "handoffs": bb.Handoffs},
	})
}

// refreshHandoff 用黑板里的最新正文重建某章节交接。
func (m *Manager) refreshHandoff(slug, sectionID string) (SectionHandoff, bool) {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return SectionHandoff{}, false
	}
	for _, s := range bb.Sections {
		if s.ID != sectionID {
			continue
		}
		h := BuildHandoff(s, s.Content)
		if art, ok := bb.Handoffs[sectionID]; ok && art.ArtifactRef != "" {
			h.ArtifactRef = art.ArtifactRef
		}
		m.SaveHandoff(slug, h)
		return h, true
	}
	return SectionHandoff{}, false
}

// renderHandoffBlock 把交接渲染成紧凑文本（用于提示或工具返回）。
func renderHandoffBlock(handoffs map[string]SectionHandoff) string {
	if len(handoffs) == 0 {
		return ""
	}
	keys := make([]string, 0, len(handoffs))
	for k := range handoffs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString("<Section_Handoffs>\n")
	for _, k := range keys {
		h := handoffs[k]
		sb.WriteString(fmt.Sprintf("- [%s] %s | %d 字 | 引用 %d\n  %s\n", h.SectionID, h.Title, h.CharCount, len(h.Citations), h.Summary200))
		if len(h.OpenQuestions) > 0 {
			sb.WriteString("  待办: " + clipText(strings.Join(h.OpenQuestions, "；"), 200) + "\n")
		}
	}
	sb.WriteString("</Section_Handoffs>")
	return sb.String()
}
