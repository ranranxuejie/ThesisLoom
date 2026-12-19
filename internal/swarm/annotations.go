package swarm

import (
	"fmt"
	"strings"

	"thesisloom/internal/events"
)

// AddAnnotation persists a human selection- or cursor-anchored review comment on the blackboard.
func (m *Manager) AddAnnotation(slug string, in ManuscriptAnnotation) (ManuscriptAnnotation, error) {
	if strings.TrimSpace(in.Comment) == "" {
		return ManuscriptAnnotation{}, fmt.Errorf("批注内容不能为空")
	}
	now := nowISO()
	in.ID = shortID("ann")
	if in.AnchorKind != "cursor" {
		in.AnchorKind = "selection"
	}
	if strings.TrimSpace(in.ViewLang) == "" {
		in.ViewLang = "original"
	}
	in.Status = "open"
	in.CreatedAt = now
	in.UpdatedAt = now
	var saved ManuscriptAnnotation
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		if in.SectionTitle == "" && in.SectionID != "" {
			for _, s := range bb.Sections {
				if s.ID == in.SectionID {
					in.SectionTitle = s.Title
					break
				}
			}
		}
		if in.SectionID == "" && len(bb.Sections) > 0 {
			in.SectionID = bb.Sections[0].ID
			in.SectionTitle = bb.Sections[0].Title
		}
		bb.Annotations = append(bb.Annotations, in)
		saved = in
		return nil
	})
	if err != nil {
		return ManuscriptAnnotation{}, err
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "annotations_updated", Agent: "HumanReviewer",
		Message: fmt.Sprintf("新增批注（%s）：%s", saved.SectionTitle, firstRunes(saved.Comment, 40)),
		Data:    map[string]any{"annotation_id": saved.ID},
	})
	return saved, nil
}

// UpdateAnnotation edits an annotation's comment or status.
func (m *Manager) UpdateAnnotation(slug, id, comment, status string) (*ManuscriptAnnotation, error) {
	var updated *ManuscriptAnnotation
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		for i := range bb.Annotations {
			if bb.Annotations[i].ID != id {
				continue
			}
			if strings.TrimSpace(comment) != "" {
				bb.Annotations[i].Comment = strings.TrimSpace(comment)
			}
			if strings.TrimSpace(status) != "" {
				bb.Annotations[i].Status = strings.TrimSpace(status)
			}
			bb.Annotations[i].UpdatedAt = nowISO()
			cp := bb.Annotations[i]
			updated = &cp
			return nil
		}
		return fmt.Errorf("annotation %s not found", id)
	})
	if err != nil {
		return nil, err
	}
	m.Events.Publish(events.Event{Project: slug, Type: "annotations_updated", Message: "已更新批注状态"})
	return updated, nil
}

// DeleteAnnotation removes an annotation by ID.
func (m *Manager) DeleteAnnotation(slug, id string) (bool, error) {
	removed := false
	_, err := m.WithBlackboard(slug, func(bb *Blackboard) error {
		next := make([]ManuscriptAnnotation, 0, len(bb.Annotations))
		for _, a := range bb.Annotations {
			if a.ID == id {
				removed = true
				continue
			}
			next = append(next, a)
		}
		bb.Annotations = next
		return nil
	})
	if err == nil && removed {
		m.Events.Publish(events.Event{Project: slug, Type: "annotations_updated", Message: "已删除批注"})
	}
	return removed, err
}

func markAnnotationResolvedIfDone(bb *Blackboard, annID string) {
	pendingForAnn := 0
	for _, p := range bb.Patches {
		if p.AnnotationID == annID && p.Status == "pending" {
			pendingForAnn++
		}
	}
	if pendingForAnn > 0 {
		return
	}
	for i := range bb.Annotations {
		if bb.Annotations[i].ID == annID {
			bb.Annotations[i].Status = "resolved"
			bb.Annotations[i].UpdatedAt = nowISO()
			return
		}
	}
}

var broadContextCues = []string{
	"全文", "前文", "后文", "摘要", "引言", "结论", "方法", "实验", "符号", "术语",
	"一致", "逻辑", "重写", "重构", "扩写", "补充", "对齐", "联系", "删减", "合并", "大改",
	"abstract", "intro", "conclusion", "method", "experiment", "notation", "symbol",
	"align", "consistent", "rewrite", "restructure", "expand", "earlier", "later", "throughout",
}

// needsBroadContextPreload detects when an annotation is likely non-trivial so we
// proactively preload wider context (neighbors + raw materials) right away while
// still letting the LLM pull arbitrary deeper context on demand.
func needsBroadContextPreload(ann ManuscriptAnnotation, openBatchCount int) bool {
	if len([]rune(ann.SelectedText)) >= 320 || openBatchCount >= 3 {
		return true
	}
	low := strings.ToLower(ann.Comment)
	for _, cue := range broadContextCues {
		if strings.Contains(low, cue) {
			return true
		}
	}
	return false
}

func findSectionIndex(bb *Blackboard, sectionID string) int {
	for i, s := range bb.Sections {
		if s.ID == sectionID || strings.EqualFold(s.Title, sectionID) {
			return i
		}
	}
	return -1
}

func buildAnnotationInitialContext(bb *Blackboard, ann ManuscriptAnnotation, preloadBroad bool) (prompt string, initialScopes []string, initialDepth string) {
	var sb strings.Builder
	initialDepth = "local"
	idx := findSectionIndex(bb, ann.SectionID)

	fmt.Fprintf(&sb, "## Human Review Annotation to Address\n")
	fmt.Fprintf(&sb, "- Annotation ID: %s\n- Target Section: [%s] %s\n- Anchor Kind: %s\n- Annotated View Language: %s\n",
		ann.ID, ann.SectionID, ann.SectionTitle, ann.AnchorKind, ann.ViewLang)
	if strings.TrimSpace(ann.SelectedText) != "" {
		fmt.Fprintf(&sb, "- Selected Text:\n\"\"\"\n%s\n\"\"\"\n", ann.SelectedText)
	} else {
		sb.WriteString("- Selected Text: (cursor-point annotation — use Context Before/After below to pinpoint the exact location)\n")
	}
	if strings.TrimSpace(ann.ContextBefore) != "" {
		fmt.Fprintf(&sb, "- Context Immediately Before: %q\n", ann.ContextBefore)
	}
	if strings.TrimSpace(ann.ContextAfter) != "" {
		fmt.Fprintf(&sb, "- Context Immediately After: %q\n", ann.ContextAfter)
	}
	fmt.Fprintf(&sb, "- **Reviewer Comment / Instruction**: %s\n\n", ann.Comment)

	if idx >= 0 {
		sec := bb.Sections[idx]
		initialScopes = append(initialScopes, sec.ID)
		fmt.Fprintf(&sb, "## Target Section Full Verbatim Text ([%s] %s)\n%s\n\n", sec.ID, sec.Title, sec.Content)
		if ann.ViewLang == "zh" && bb.Translations != nil {
			if mir, ok := bb.Translations["zh"]; ok {
				if tr, ok2 := mir.Sections[sec.ID]; ok2 && strings.TrimSpace(tr.Content) != "" {
					fmt.Fprintf(&sb, "## Chinese Mirror of Target Section (for mapping user's Chinese selection back to exact English verbatim text)\n%s\n\n", tr.Content)
				}
			}
		}
	}

	sb.WriteString("## Global Manuscript Map (Outline & Handoff Summaries)\n")
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		sum := ""
		if h, ok := bb.Handoffs[s.ID]; ok && strings.TrimSpace(h.Summary200) != "" {
			sum = h.Summary200
		} else {
			sum = firstRunes(strings.ReplaceAll(s.Content, "\n", " "), 160)
		}
		fmt.Fprintf(&sb, "- [%s] %s (%d chars): %s\n", s.ID, s.Title, s.WordCount, sum)
	}
	if bb.ConstraintLedger != nil && len(bb.ConstraintLedger.TerminologyGlossary) > 0 {
		sb.WriteString("\n## Locked Terminology & Constraints\n")
		sb.WriteString(formatGlossaryBlock(bb.ConstraintLedger.TerminologyGlossary))
	}
	if len(bb.PaperCards) > 0 {
		sb.WriteString("\n## Available PaperCards (call read_manuscript_context(scope=\"citations\") for full abstracts)\n")
		lim := len(bb.PaperCards)
		if lim > 20 {
			lim = 20
		}
		for _, c := range bb.PaperCards[:lim] {
			fmt.Fprintf(&sb, "- [cite:%s] %s (%d)\n", c.CiteKey, c.Title, c.Year)
		}
	}

	if preloadBroad {
		initialDepth = "neighbors"
		sb.WriteString("\n## [AUTO-PRELOADED WIDER CONTEXT — Large/Cross-Section Revision Detected]\n")
		sb.WriteString("Because this annotation spans substantial text or signals structural/cross-section alignment, neighboring sections and experimental grounding have been preloaded. If other distant sections (e.g., Abstract, Method, Experiments, Conclusion) could also be impacted, call `read_manuscript_context` BEFORE proposing patches!\n\n")
		for _, nIdx := range []int{idx - 1, idx + 1} {
			if nIdx >= 0 && nIdx < len(bb.Sections) && strings.TrimSpace(bb.Sections[nIdx].Content) != "" {
				ns := bb.Sections[nIdx]
				initialScopes = mergeStr(initialScopes, ns.ID)
				fmt.Fprintf(&sb, "### Neighbor Section [%s] %s\n%s\n\n", ns.ID, ns.Title, firstRunes(ns.Content, 5000))
			}
		}
		if raw := strings.TrimSpace(bb.RawMaterials); raw != "" {
			initialScopes = mergeStr(initialScopes, "raw_materials")
			fmt.Fprintf(&sb, "### Raw Experimental Grounding Excerpt\n%s\n\n", firstRunes(raw, 4000))
		}
	}
	return sb.String(), initialScopes, initialDepth
}

func execReadManuscriptContext(bb *Blackboard, ann ManuscriptAnnotation, scope string, sectionIDs []string) (content string, addedScopes []string, depth string) {
	sc := strings.ToLower(strings.TrimSpace(scope))
	var sb strings.Builder
	switch sc {
	case "neighbors":
		idx := findSectionIndex(bb, ann.SectionID)
		for _, nIdx := range []int{idx - 1, idx + 1} {
			if nIdx >= 0 && nIdx < len(bb.Sections) && strings.TrimSpace(bb.Sections[nIdx].Content) != "" {
				s := bb.Sections[nIdx]
				addedScopes = append(addedScopes, s.ID)
				fmt.Fprintf(&sb, "### [%s] %s\n%s\n\n", s.ID, s.Title, s.Content)
			}
		}
		depth = "neighbors"
	case "sections":
		want := map[string]bool{}
		for _, id := range sectionIDs {
			want[strings.TrimSpace(id)] = true
		}
		for _, s := range bb.Sections {
			if want[s.ID] || want[strings.ToLower(s.ID)] {
				addedScopes = append(addedScopes, s.ID)
				fmt.Fprintf(&sb, "### [%s] %s\n%s\n\n", s.ID, s.Title, s.Content)
			}
		}
		depth = "cross_section"
	case "full_manuscript":
		budget := 38000
		for _, s := range bb.Sections {
			if strings.TrimSpace(s.Content) == "" {
				continue
			}
			addedScopes = append(addedScopes, s.ID)
			chunk := fmt.Sprintf("### [%s] %s\n%s\n\n", s.ID, s.Title, s.Content)
			if sb.Len()+len(chunk) > budget {
				sb.WriteString(firstRunes(chunk, maxIntLocal(budget-sb.Len(), 500)))
				break
			}
			sb.WriteString(chunk)
		}
		depth = "full_manuscript"
	case "raw_materials":
		combined := CombinedGroundTruthMaterials(bb.ProjectSlug, bb, 22000)
		sb.WriteString(combined)
		addedScopes = []string{"raw_materials"}
		depth = "cross_section"
	case "citations":
		for _, c := range bb.PaperCards {
			fmt.Fprintf(&sb, "- [cite:%s] %s (%s, %d, %s)\n  Findings: %s\n  Abstract: %s\n",
				c.CiteKey, c.Title, c.Authors, c.Year, c.Venue, c.KeyFindings, firstRunes(c.Abstract, 320))
		}
		addedScopes = []string{"citations"}
		depth = "cross_section"
	default:
		sb.WriteString("Unsupported scope. Use one of: neighbors, sections, full_manuscript, raw_materials, citations.")
	}
	out := strings.TrimSpace(sb.String())
	if out == "" {
		out = "(No additional text available for requested scope.)"
	}
	return out, addedScopes, depth
}
