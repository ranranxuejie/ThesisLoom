package swarm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/profile"
	"thesisloom/internal/rag"
)

// prompt.go —— 分节、可增量提交的系统提示（对齐 DSH 的 dsh-system-prompt 语义）。
//
//  1. 每段有固定 order 与稳定 name；同名段按作用域覆盖。
//  2. 未变化的段不再重复发送，只追加变化段（DSH「每个 Session 只接收新增或变化的系统文本」）。
//  3. 压缩发生（epoch 变化）或首次组装时发送完整重建，等价 DSH 的 system head 重建。
//  4. Pin 段（身份/规范/红线/台账/手稿状态/记忆/契约）是领域确定性的载体，
//     它们在语义上不允许被压缩或裁剪。

const (
	orderIdentity   = -1000
	orderPersona    = 0
	orderModePolicy = 100
	orderFidelity   = 200
	orderAttach     = 250
	orderStandards  = 260
	orderLedger     = 300
	orderManuscript = 400
	orderMemory     = 500
	orderEpisodic   = 600
	orderEvidence   = 700
	orderToolGuide  = 800
	orderContract   = 9000
)

type promptSection struct {
	Name  string
	Order int
	Pin   bool
	Text  string
}

type promptAssembly struct {
	Full     string
	Delta    string
	Digest   string
	Changed  []string
	Sections []promptSection
	Rebuilt  bool
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// toolGuidance 是"随工具可见性出现/消失"的提示段（对齐 DSH 的 tool guidance 语义）。
var toolGuidance = map[string]string{
	"run_deep_research":       "先想清楚研究缺口再检索；结果按标题去重，不要重复检索同一主题。",
	"query_knowledge_base":    "任何文献结论在写进正文前必须先检索；引用只能使用返回的 doc_id 写 `[cite:doc_id]`。",
	"read_draft_section":      "需要与已定稿章节逐字对齐时读取原文，不要凭记忆复述。",
	"draft_sections":          "只派发确有必要的章节；每节写完后会生成结构化 handoff，你只会收到摘要。",
	"propose_section_patch":   "改稿优先产出可审阅 Diff；before 必须是正文中的精确片段。",
	"run_peer_review":         "在正文基本完整后再发起；每轮只做一次，避免空转。",
	"audit_consistency":       "涉及数字的章节写完后必须审计一次。",
	"generate_figure":         "先确认图要表达的核心机制，再描述组件与数据流。",
	"search_claims":           "需要复用或避免重复既有论点时检索论点图。",
	"search_past_decisions":   "改稿前检索历史决策与用户反馈，避免推翻已确认的选择。",
	"search_memory":           "需要确认用户长期偏好或避坑规则时检索记忆。",
	"save_writing_preference": "用户说「记住/以后都…」时立即调用；只保存可长期复用的规则。",
	"write_paper":             "正文一律通过它写进文档树；goal 用你自己的话描述本次写作要达成什么，不要复述固定章节模板。",
	"read_document":           "改稿前先读目标块；outline 模式能拿到全部 block_id。",
	"edit_document":           "结构性修改（插入标题/新增章节/删除块/改名）用它，标题层级可以随时调整。",
	"detect_structure":        "没有结构或用户要求重排时调用；apply=true 才会写进画布。",
	"list_attachments":        "先看附件定位描述，再决定本次任务带哪些附件（set_active_attachments）。",
	"read_attachment":         "引用附件里的数字/结论前必须读取原文片段，不要凭印象写。",
	"describe_attachment":     "附件缺少定位描述或描述过旧时刷新它。",
	"set_active_attachments":  "把本轮真正需要的附件设为 active，避免无关文件挤占上下文。",
	"list_standards":          "需要确认写作规范/审稿口径时先列出来。",
	"read_standard":           "规范正文被截断时读取全文。",
}

// buildPromptSections 组装本轮的提示段。
func (m *Manager) buildPromptSections(
	bb *Blackboard,
	eff profile.WritingProfile,
	mode PaperMode,
	ledger *ctxeng.ConstraintLedger,
	memoryBlock, projectMemory, episodicBlock string,
	attachmentBlock, standardsBlock string,
	evidence []rag.RetrievalHit,
	visibleTools []string,
) []promptSection {
	secs := []promptSection{
		{
			Name: "identity", Order: orderIdentity, Pin: true,
			Text: fmt.Sprintf(`You are ThesisLoom Lead Architect — an agentic academic-writing coordinator.
Project: %s | Paper: %s | Mode: %s
You orchestrate research, drafting, verification and review through tools; you never invent experimental numbers.
The manuscript is a live document TREE: headings are detected from the text and can be restructured at any time.
Write prose through write_paper / edit_document, never by pasting whole sections into chat.`,
				bb.ProjectSlug, bb.Title, bb.Mode),
		},
		{
			Name: "persona", Order: orderPersona, Pin: true,
			Text: profile.FormatPromptBlock(eff),
		},
		{
			Name: "mode_policy", Order: orderModePolicy, Pin: true,
			Text: modeGuideFor(mode),
		},
		{
			Name: "fidelity", Order: orderFidelity, Pin: true,
			Text: "## Immutable user materials (facts; never alter, never extrapolate)\n" +
				renderMaterialsBlock(bb.RawMaterials, 24000) +
				"\nRule: any number you write must appear verbatim in the block above; otherwise mark it 【待补充】 and say so.",
		},
	}
	if strings.TrimSpace(attachmentBlock) != "" {
		secs = append(secs, promptSection{Name: "attachments", Order: orderAttach, Pin: true, Text: attachmentBlock})
	}
	if strings.TrimSpace(standardsBlock) != "" {
		secs = append(secs, promptSection{Name: "standards", Order: orderStandards, Pin: true, Text: standardsBlock})
	}
	if ledger != nil {
		secs = append(secs, promptSection{Name: "ledger", Order: orderLedger, Pin: true, Text: ledger.RenderPinnedBlock()})
	}
	secs = append(secs, promptSection{
		Name: "manuscript", Order: orderManuscript, Pin: true,
		Text: renderManuscriptState(bb),
	})
	if strings.TrimSpace(memoryBlock) != "" || strings.TrimSpace(projectMemory) != "" {
		secs = append(secs, promptSection{
			Name: "memory", Order: orderMemory, Pin: true,
			Text: strings.TrimSpace(strings.Join([]string{memoryBlock, projectMemory}, "\n\n")),
		})
	}
	if strings.TrimSpace(episodicBlock) != "" {
		secs = append(secs, promptSection{Name: "episodic", Order: orderEpisodic, Text: episodicBlock})
	}
	if block := renderEvidenceBlock(evidence); block != "" {
		secs = append(secs, promptSection{Name: "evidence", Order: orderEvidence, Text: block})
	}
	if guide := renderToolGuidance(visibleTools); guide != "" {
		secs = append(secs, promptSection{Name: "tool_guidance", Order: orderToolGuide, Text: guide})
	}
	secs = append(secs, promptSection{
		Name: "contract", Order: orderContract, Pin: true,
		Text: `## Output contract
1. Cite only doc_ids that appear in Retrieved_Evidence or verified PaperCards, using [cite:doc_id].
2. Never change, round or extrapolate experimental numbers; if a value is missing, mark 【待补充】.
3. For edits prefer propose_section_patch (reviewable Diff) over rewriting whole sections.
4. Reply in the user's language; keep answers concise and actionable.`,
	})
	return secs
}

func renderToolGuidance(visible []string) string {
	if len(visible) == 0 {
		return ""
	}
	var lines []string
	seen := map[string]bool{}
	for _, name := range visible {
		if seen[name] {
			continue
		}
		seen[name] = true
		if g, ok := toolGuidance[name]; ok {
			lines = append(lines, "- "+name+": "+g)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	sort.Strings(lines)
	return "## Tool usage\n" + strings.Join(lines, "\n")
}

// renderMaterialsBlock 完整注入用户材料（上限 24k 字），并在被截断时明确告知，
// 避免模型因为看不到数字清单而拒绝动笔。
func renderMaterialsBlock(raw string, limit int) string {
	total := len([]rune(raw))
	body := truncateRaw(raw, limit)
	if total <= limit {
		return body
	}
	return body + fmt.Sprintf("\n[... 材料共 %d 字，上面是前 %d 字；剩余部分请用 query_knowledge_base 或 read_attachment 读取 ...]", total, limit)
}

// renderManuscriptState 只给章节状态与 handoff 摘要，绝不塞正文全文。
func renderManuscriptState(bb *Blackboard) string {
	var sb strings.Builder
	sb.WriteString("## Manuscript state (summaries only — call read_draft_section for exact text)\n")
	sb.WriteString(fmt.Sprintf("Sections: %d | PaperCards: %d | Pending patches: %d | Review rounds: %d\n",
		len(bb.Sections), len(bb.PaperCards), countPendingPatches(bb.Patches), len(bb.ReviewRounds)))
	for _, s := range bb.Sections {
		line := fmt.Sprintf("- [%s] %s | %s | %d 字", s.ID, s.Title, s.Status, s.WordCount)
		if h, ok := bb.Handoffs[s.ID]; ok {
			if strings.TrimSpace(h.Summary200) != "" {
				line += " | 摘要: " + clipText(h.Summary200, 160)
			}
			if len(h.Citations) > 0 {
				line += fmt.Sprintf(" | 引用 %d", len(h.Citations))
			}
			if len(h.OpenQuestions) > 0 {
				line += " | 待办: " + clipText(strings.Join(h.OpenQuestions, "；"), 120)
			}
		}
		sb.WriteString(line + "\n")
	}
	if len(bb.CitationReports) > 0 {
		sb.WriteString("Citation grounding: ")
		parts := make([]string, 0, len(bb.CitationReports))
		for _, r := range bb.CitationReports {
			parts = append(parts, fmt.Sprintf("%s=%.0f%%%s", r.SectionID, r.GroundingRate*100, map[bool]string{true: "", false: "(有幽灵引用)"}[r.Passed]))
		}
		sb.WriteString(strings.Join(parts, " · ") + "\n")
	}
	if len(bb.ConsistencyIssues) > 0 {
		sb.WriteString(fmt.Sprintf("Numeric audit: %d 处待确认\n", len(bb.ConsistencyIssues)))
	}
	return strings.TrimRight(sb.String(), "\n")
}

func renderFullPrompt(secs []promptSection) string {
	ordered := append([]promptSection(nil), secs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Order != ordered[j].Order {
			return ordered[i].Order < ordered[j].Order
		}
		return ordered[i].Name < ordered[j].Name
	})
	parts := make([]string, 0, len(ordered))
	for _, s := range ordered {
		if strings.TrimSpace(s.Text) == "" {
			continue
		}
		parts = append(parts, strings.TrimSpace(s.Text))
	}
	return strings.Join(parts, "\n\n")
}

// assemblePrompt 计算增量或全量提示，并持久化提交指纹。
func (m *Manager) assemblePrompt(slug string, bb *Blackboard, secs []promptSection, rebuild bool) promptAssembly {
	cur := make(map[string]PromptSectionState, len(secs))
	digests := make(map[string]string, len(secs))
	byName := make(map[string]promptSection, len(secs))
	for _, s := range secs {
		d := digestOf(s.Text)
		digests[s.Name] = d
		byName[s.Name] = s
		cur[s.Name] = PromptSectionState{Digest: d, Order: s.Order, Pin: s.Pin}
	}

	prev := bb.PromptCommit
	full := renderFullPrompt(secs)
	assembly := promptAssembly{Full: full, Digest: digestOf(full), Sections: secs}

	if prev == nil || rebuild || len(prev.Sections) == 0 {
		assembly.Rebuilt = true
		for _, s := range secs {
			assembly.Changed = append(assembly.Changed, s.Name)
		}
	} else {
		for name, st := range cur {
			old, ok := prev.Sections[name]
			if !ok || old.Digest != st.Digest {
				assembly.Changed = append(assembly.Changed, name)
			}
		}
		for name := range prev.Sections {
			if _, ok := cur[name]; !ok {
				assembly.Changed = append(assembly.Changed, name+"（已移除）")
			}
		}
		sort.Strings(assembly.Changed)
		// 材料 / 规范 / 附件 / 台账变化时必须整段重建系统提示：
		// 只追加 delta 会让旧材料全文永久驻留，用户更正材料后模型仍按旧内容写。
		for _, name := range assembly.Changed {
			switch strings.TrimSuffix(name, "（已移除）") {
			case "fidelity", "standards", "attachments", "ledger", "persona", "mode_policy", "identity":
				assembly.Rebuilt = true
			}
		}
		if len(assembly.Changed) > 0 {
			var parts []string
			for _, name := range assembly.Changed {
				s := byName[strings.TrimSuffix(name, "（已移除）")]
				if strings.TrimSpace(s.Text) != "" {
					parts = append(parts, "### 更新："+s.Name+"\n"+strings.TrimSpace(s.Text))
				}
			}
			if len(parts) > 0 {
				assembly.Delta = "系统提示更新（仅变化段，其余段沿用历史中的版本）：\n\n" + strings.Join(parts, "\n\n")
			}
		}
	}

	epoch := 0
	if prev != nil {
		epoch = prev.Epoch
	}
	commit := &PromptCommit{
		Digest: assembly.Digest, Sections: cur, Epoch: epoch,
		CommittedAt: nowISO(), LastDeltaNames: assembly.Changed,
	}
	_, _ = m.WithBlackboard(slug, func(cb *Blackboard) error {
		cb.PromptCommit = commit
		return nil
	})
	return assembly
}

// bumpPromptEpoch 在压缩发生后调用：下一轮强制全量重建系统头。
func (m *Manager) bumpPromptEpoch(slug string) {
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		if bb.PromptCommit == nil {
			bb.PromptCommit = &PromptCommit{Sections: map[string]PromptSectionState{}}
		}
		bb.PromptCommit.Epoch++
		// 清空段指纹：下一次 assemblePrompt 视为需要重建（等价 DSH 的 system head 重建）
		bb.PromptCommit.Sections = map[string]PromptSectionState{}
		bb.PromptCommit.CommittedAt = nowISO()
		return nil
	})
}
