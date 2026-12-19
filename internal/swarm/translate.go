package swarm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
)

// SectionSourceHash computes a short content fingerprint to detect when a translated
// section becomes stale after English manuscript edits or accepted patches.
func SectionSourceHash(title, content string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(title) + "\n---\n" + strings.TrimSpace(content)))
	return hex.EncodeToString(sum[:8])
}

// StaleTranslatedSections returns section IDs whose source text changed since last translation.
func StaleTranslatedSections(bb *Blackboard, lang string) []string {
	if bb == nil || bb.Translations == nil {
		return nil
	}
	mir, ok := bb.Translations[lang]
	if !ok {
		return nil
	}
	var stale []string
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		tr, exists := mir.Sections[s.ID]
		if !exists || tr.SourceHash != SectionSourceHash(s.Title, s.Content) {
			stale = append(stale, s.ID)
		}
	}
	return stale
}

func collectBaseGlossary(bb *Blackboard) map[string]string {
	out := map[string]string{}
	gp := profile.LoadGlobal()
	eff := profile.Merge(gp, bb.ProfileOverride)
	for k, v := range eff.TerminologyGlossary {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	if bb.ConstraintLedger != nil {
		for k, v := range bb.ConstraintLedger.TerminologyGlossary {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
				out[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	if bb.Translations != nil {
		if mir, ok := bb.Translations["zh"]; ok {
			for k, v := range mir.Glossary {
				if _, exists := out[k]; !exists && strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
					out[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
		}
	}
	return out
}

func buildTranslationContextDigest(bb *Blackboard) (digest string, note string) {
	var sb strings.Builder
	parts := []string{}
	if strings.TrimSpace(bb.Title) != "" {
		sb.WriteString("Paper Title: " + strings.TrimSpace(bb.Title) + "\n")
	}
	if strings.TrimSpace(bb.Metadata.TargetVenue) != "" {
		sb.WriteString("Target Venue: " + strings.TrimSpace(bb.Metadata.TargetVenue) + "\n")
	}
	if len(bb.Metadata.Keywords) > 0 {
		sb.WriteString("Keywords: " + strings.Join(bb.Metadata.Keywords, ", ") + "\n")
	}
	sb.WriteString("\n### Full Manuscript Outline & Section Summaries\n")
	for _, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		summary := ""
		if h, ok := bb.Handoffs[s.ID]; ok && strings.TrimSpace(h.Summary200) != "" {
			summary = h.Summary200
		} else {
			summary = firstRunes(strings.ReplaceAll(s.Content, "\n", " "), 180)
		}
		fmt.Fprintf(&sb, "- [%s] %s: %s\n", s.ID, s.Title, summary)
	}
	parts = append(parts, "全稿结构与章节摘要")
	if raw := strings.TrimSpace(bb.RawMaterials); raw != "" {
		sb.WriteString("\n### Domain & Experimental Grounding (Raw Materials Excerpt)\n")
		sb.WriteString(firstRunes(raw, 2600) + "\n")
		parts = append(parts, "原始实验材料")
	}
	if len(bb.Attachments) > 0 {
		var attLines []string
		for _, a := range bb.Attachments {
			pos := ""
			if a.Positioning != nil {
				pos = a.Positioning.Summary
			}
			desc := firstNonEmptyStr(pos, a.Summary)
			if desc != "" {
				attLines = append(attLines, fmt.Sprintf("- %s: %s", a.Name, firstRunes(desc, 160)))
			}
		}
		if len(attLines) > 0 {
			sb.WriteString("\n### Reference Attachments Context\n" + strings.Join(attLines, "\n") + "\n")
			parts = append(parts, fmt.Sprintf("%d 份参考附件定位", len(attLines)))
		}
	}
	if len(bb.PaperCards) > 0 {
		sb.WriteString("\n### Cited Literature Context\n")
		lim := len(bb.PaperCards)
		if lim > 24 {
			lim = 24
		}
		for _, c := range bb.PaperCards[:lim] {
			fmt.Fprintf(&sb, "- [cite:%s] %s (%d): %s\n", c.CiteKey, c.Title, c.Year, firstRunes(firstNonEmptyStr(c.KeyFindings, c.Abstract), 110))
		}
		parts = append(parts, fmt.Sprintf("%d 篇参考文献卡片", lim))
	}
	return sb.String(), strings.Join(parts, " + ")
}

func extractTranslationGlossary(
	ctx context.Context,
	bb *Blackboard,
	digest string,
	existing map[string]string,
	baseReq llm.CallRequest,
	model string,
) (zhTitle string, glossary map[string]string) {
	glossary = map[string]string{}
	for k, v := range existing {
		glossary[k] = v
	}
	req := baseReq
	if strings.TrimSpace(model) != "" {
		req.Model = model
	}
	req.SystemInput = `You are a senior bilingual academic translator and domain terminologist.
Given the paper's full outline, experimental context, and cited works, produce STRICT JSON:
{"zh_title": "精炼、符合中文顶刊习惯的论文中文标题", "glossary": {"English Domain Term": "统一规范的中文译名（必要时保留英文缩写，如：谱图小样本适应 (SGFA)）"}}
Extract 12-30 domain-critical terms, custom method names, metrics, and technical concepts so every section translates them identically. Keep standard acronyms (e.g. Dice, HD95, Transformer, GPU, AUC) concise and natural.`
	var userBuf strings.Builder
	userBuf.WriteString(digest)
	if len(existing) > 0 {
		b, _ := json.Marshal(existing)
		userBuf.WriteString("\nAlready locked terms (preserve these exact mappings):\n" + string(b))
	}
	req.UserInput = userBuf.String()
	req.MaxCompletionTokens = 2048
	req.Timeout = 90 * time.Second
	req.Node = "translation_glossary_lock"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return bb.Title, glossary
	}
	txt := stripThinkBlock(resp.Content)
	if s := strings.Index(txt, "{"); s >= 0 {
		if e := strings.LastIndex(txt, "}"); e > s {
			txt = txt[s : e+1]
		}
	}
	var parsed struct {
		ZHTitle  string            `json:"zh_title"`
		Glossary map[string]string `json:"glossary"`
	}
	if json.Unmarshal([]byte(txt), &parsed) == nil {
		zhTitle = strings.TrimSpace(parsed.ZHTitle)
		for k, v := range parsed.Glossary {
			tk, tv := strings.TrimSpace(k), strings.TrimSpace(v)
			if tk != "" && tv != "" {
				if _, locked := existing[tk]; !locked {
					glossary[tk] = tv
				}
			}
		}
	}
	if zhTitle == "" {
		zhTitle = bb.Title
	}
	return zhTitle, glossary
}

func formatGlossaryBlock(glossary map[string]string) string {
	if len(glossary) == 0 {
		return "(none)"
	}
	keys := make([]string, 0, len(glossary))
	for k := range glossary {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&sb, "- %s => %s\n", k, glossary[k])
	}
	return sb.String()
}

func buildTranslatorSystemPrompt(digest string, glossary map[string]string) string {
	return `You are a top-tier bilingual scientific paper translator translating an English research manuscript into fluent, publication-grade Simplified Chinese (简体中文学术论文风格) for author review.

### STRICT FIDELITY & FORMATTING RULES
1. **Domain-Accurate Academic Chinese**: Translate meaning accurately using the paper's full research context below (not mechanical word-for-word translation). Use natural Chinese scholarly prose matching《计算机学报》《自动化学报》/ Chinese Nature-style technical writing.
2. **Terminology Consistency (MANDATORY)**: Strictly follow the Locked Glossary below across all sentences.
3. **Preserve ALL Structural Markup & Scientific Tokens**:
   - Keep every LaTeX math expression ($...$, $$...$$, \(...\), \[...\]) 100% intact.
   - Keep every citation tag [cite:key] 100% intact in its exact logical position.
   - Keep every numeric value, metric, percentage, p-value, and table cell number 100% exact.
   - Keep Markdown headings (##, ###), GFM three-line tables (|...|), and image links ![caption](url) — translate table headers/text and figure captions into Chinese, NEVER modify the image URL inside (...).
4. **Output Format**: First line MUST be ` + "`TITLE: <translated section title>`" + `, followed by a blank line, then ONLY the translated Markdown body (no commentary or code fences).

### LOCKED TERMINOLOGY GLOSSARY
` + formatGlossaryBlock(glossary) + `
### FULL MANUSCRIPT & RESEARCH CONTEXT (for disambiguation and cross-section coherence)
` + digest
}

func stripThinkBlock(s string) string {
	out := strings.TrimSpace(s)
	if idx := strings.Index(out, "</think>"); idx >= 0 {
		out = strings.TrimSpace(out[idx+len("</think>"):])
	}
	return out
}

func parseTranslatedSectionOutput(raw, fallbackTitle string) (string, string) {
	txt := stripThinkBlock(raw)
	lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")
	title := fallbackTitle
	start := 0
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(t), "TITLE:") {
			if cand := strings.TrimSpace(t[len("TITLE:"):]); cand != "" {
				title = cand
			}
			start = i + 1
		}
		break
	}
	body := strings.TrimSpace(strings.Join(lines[start:], "\n"))
	if body == "" {
		body = txt
	}
	return title, body
}

// RunContextAwareTranslation translates the manuscript into Simplified Chinese using
// full project context (outline, handoffs, raw materials, attachments, PaperCards & locked glossary).
func (m *Manager) RunContextAwareTranslation(
	ctx context.Context,
	slug, targetLang string,
	sectionIDs []string,
	force bool,
	baseReq llm.CallRequest,
	workerModel string,
) (*TranslationMirror, error) {
	if strings.TrimSpace(targetLang) == "" {
		targetLang = "zh"
	}
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range sectionIDs {
		want[strings.TrimSpace(id)] = true
	}
	existingMir := TranslationMirror{TargetLang: targetLang, Sections: map[string]TranslatedSection{}}
	if bb.Translations != nil {
		if prev, ok := bb.Translations[targetLang]; ok {
			existingMir = prev
			if existingMir.Sections == nil {
				existingMir.Sections = map[string]TranslatedSection{}
			}
		}
	}
	var targets []int
	for i, s := range bb.Sections {
		if strings.TrimSpace(s.Content) == "" {
			continue
		}
		if len(want) > 0 && !want[s.ID] {
			continue
		}
		h := SectionSourceHash(s.Title, s.Content)
		if !force && len(want) == 0 {
			if prev, ok := existingMir.Sections[s.ID]; ok && prev.SourceHash == h && strings.TrimSpace(prev.Content) != "" {
				continue
			}
		}
		targets = append(targets, i)
	}
	if len(targets) == 0 {
		m.Events.Publish(events.Event{Project: slug, Type: "translation_done", Agent: "BilingualTranslator", Message: "中文对照本已是最新，无需重复翻译"})
		return &existingMir, nil
	}

	m.Events.Publish(events.Event{
		Project: slug, Type: "translation_progress", Agent: "BilingualTranslator",
		Message: fmt.Sprintf("正在基于全稿上下文锁定专业术语表，准备翻译 %d 个章节…", len(targets)),
	})
	digest, ctxNote := buildTranslationContextDigest(bb)
	baseGlossary := collectBaseGlossary(bb)
	zhTitle, glossary := extractTranslationGlossary(ctx, bb, digest, baseGlossary, baseReq, workerModel)
	sysPrompt := buildTranslatorSystemPrompt(digest, glossary)

	cfg := appcfg.Load()
	conc := cfg.Concurrency
	if conc < 1 {
		conc = 2
	}
	if conc > 4 {
		conc = 4
	}
	sem := make(chan struct{}, conc)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results = map[string]TranslatedSection{}
		firstEr error
	)
	for _, idx := range targets {
		sec := bb.Sections[idx]
		prevTitle, nextTitle := "", ""
		if idx > 0 {
			prevTitle = bb.Sections[idx-1].Title
		}
		if idx+1 < len(bb.Sections) {
			nextTitle = bb.Sections[idx+1].Title
		}
		wg.Add(1)
		go func(s SectionDoc, pTitle, nTitle string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			var u strings.Builder
			fmt.Fprintf(&u, "Target Section ID: %s\nSection Title: %s\n", s.ID, s.Title)
			if pTitle != "" || nTitle != "" {
				fmt.Fprintf(&u, "Neighboring Sections: Previous=%q | Next=%q (ensure smooth academic transition)\n", pTitle, nTitle)
			}
			u.WriteString("\n### Source Markdown to Translate into Simplified Chinese\n")
			u.WriteString(s.Content)

			req := baseReq
			if strings.TrimSpace(workerModel) != "" {
				req.Model = workerModel
			}
			req.SystemInput = sysPrompt
			req.UserInput = u.String()
			req.MaxCompletionTokens = maxIntLocal(cfg.MaxOutputTokens, 8192)
			req.Timeout = time.Duration(maxIntLocal(cfg.RequestTimeout, 120)) * time.Second
			req.Node = "bilingual_translator"
			resp, rerr := llm.CallLLM(ctx, req)
			if rerr != nil {
				mu.Lock()
				if firstEr == nil {
					firstEr = rerr
				}
				mu.Unlock()
				return
			}
			trTitle, trBody := parseTranslatedSectionOutput(resp.Content, s.Title)
			mu.Lock()
			results[s.ID] = TranslatedSection{
				SectionID:  s.ID,
				Title:      trTitle,
				Content:    trBody,
				SourceHash: SectionSourceHash(s.Title, s.Content),
				UpdatedAt:  nowISO(),
			}
			doneN := len(results)
			mu.Unlock()
			m.Events.Publish(events.Event{
				Project: slug, Type: "translation_progress", Agent: "BilingualTranslator",
				Message: fmt.Sprintf("已完成章节翻译（%d/%d）：%s", doneN, len(targets), trTitle),
			})
		}(sec, prevTitle, nextTitle)
	}
	wg.Wait()
	if len(results) == 0 && firstEr != nil {
		return nil, firstEr
	}

	var saved TranslationMirror
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		if cur.Translations == nil {
			cur.Translations = map[string]TranslationMirror{}
		}
		mir := cur.Translations[targetLang]
		if mir.Sections == nil {
			mir.Sections = map[string]TranslatedSection{}
		}
		mir.TargetLang = targetLang
		if strings.TrimSpace(zhTitle) != "" {
			mir.Title = zhTitle
		}
		mir.Glossary = glossary
		for id, tr := range results {
			mir.Sections[id] = tr
		}
		mir.Model = firstNonEmptyStr(workerModel, baseReq.Model)
		mir.ContextNotes = fmt.Sprintf("%s（锁定 %d 条术语）", ctxNote, len(glossary))
		mir.UpdatedAt = nowISO()
		cur.Translations[targetLang] = mir
		saved = mir
		return nil
	})
	if err != nil {
		return nil, err
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "translation_done", Agent: "BilingualTranslator",
		Message: fmt.Sprintf("全篇上下文感知中文对照本已生成（%d 节 · 锁定 %d 条术语）", len(results), len(glossary)),
		Data:    map[string]any{"target_lang": targetLang, "translated_count": len(results), "glossary_count": len(glossary)},
	})
	return &saved, nil
}

func maxIntLocal(a, b int) int {
	if a > b {
		return a
	}
	return b
}
