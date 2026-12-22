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

// Static-First 排序（最大化 KV Cache 命中率）：
// 静态不变段（身份/契约/工具指引/写作规范/长期记忆/材料基座）全部钉在最前，
// 每次写作/对话都会变化的动态段（台账/手稿状态/情景记忆/本轮证据）统一放在末尾。
const (
	orderIdentity   = -1000
	orderContract   = -900
	orderToolGuide  = -800
	orderPersona    = -500
	orderStandards  = -300
	orderMemory     = -200
	orderFidelity   = 100
	orderAttach     = 200
	orderModePolicy = 300
	orderLedger     = 600
	orderManuscript = 700
	orderQuiz       = 750
	orderEpisodic   = 800
	orderEvidence   = 900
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
	"run_deep_research":         "先想清楚研究缺口再检索；结果按标题去重，不要重复检索同一主题。",
	"query_knowledge_base":      "任何文献结论在写进正文前必须先检索；引用只能使用返回的 doc_id 写 `[cite:doc_id]`。",
	"read_draft_section":        "需要与已定稿章节逐字对齐时读取原文，不要凭记忆复述。",
	"draft_sections":            "只派发确有必要的章节；每节写完后会生成结构化 handoff，你只会收到摘要。",
	"propose_section_patch":     "改稿优先产出可审阅 Diff；before 必须是正文中的精确片段。",
	"run_peer_review":           "在正文基本完整后再发起；每轮只做一次，避免空转。",
	"audit_consistency":         "全文初稿完成后可选调用一次检查方向倒置与严重冲突；切勿因为正常推算的差值/倍数/百分比而反复删改或陷入防御性空转。",
	"run_python_script":         "【按需动态校验工具】仅当你确实需要做精确数值计算、统计检验（p-value / CI）、复杂表格交叉核对或批量检查公式符号时，自主编写短小 Python 脚本执行；正常流畅写作不需要动辄调用。",
	"generate_python_figure":    "【AI 自主触发的顶刊科研绘图工具】在撰写或审改实验/结果章节时，凡是属于定量数据图（折线/误差衰减曲线、对比柱状图、消融实验、缩放 Pareto、能谱图、热力图、分布图等，而非概念架构示意图），由你主动判断并直接调用本工具编写 `editorial_theme` matplotlib 脚本生成 300 DPI PNG+SVG+PDF 并嵌入对应章节，无需等待用户手动触发。",
	"build_venue_template":      "【动态期刊模板构建】当用户指定目标投稿期刊/会议时，根据期刊排版、作者机构栏、基金与文末声明要求实时生成参数化 HTML/LaTeX 模板并保存，随后自动填入论文元数据与正文。",
	"update_paper_metadata":     "【对话式出版元数据采集】用户在对话中随时提及作者、单位、通讯邮箱、关键词、基金项目、致谢、利益冲突或数据可用性声明时，立即调用本工具写入出版元数据；且在完成一轮完整初稿撰写后，必须在总结回复中主动提示用户补充作者、机构、基金与文末声明（可直接回复或前往「导出」页核对）。",
	"insert_figure_placeholder": "仅对难以用 Python 数据绘图的复杂概念架构图（如 Figure 1 总体框架/流程示意图），调用 insert_figure_placeholder 留出结构化占位符与 AI 绘图提示词；所有可用 Python 直接绘制的定量结果图一律优先调用 generate_python_figure 直接出图。",
	"ask_user_clarification":    "【动笔前交互式需求确认】当用户首次发起「写一篇新论文 / 生成初稿 / 从零撰写」且尚未明确语言、目标投稿期刊/会议、生成范围或特殊约束时，**不要直接盲目动笔**！先快速阅读已有附件/需求，然后调用 ask_user_clarification 抛出 4–6 道精炼的交互式选择题（你自主判断单选 single 或多选 multi，每题末尾前端会自动附带手写补充栏）：① 论文语言（中文/英文/双语）；② 目标投稿期刊或会议（id 用 target_venue，选定后系统会自动查全局模板库或后台生成新期刊模板）；③ 本次生成范围（默认选中「生成完整全文」，也可选指定章节或大纲先行）；④ 定量图表与架构图策略；⑤ 论证侧重与写作风格；⑥ 特殊硬约束（如字数、匿名评审要求、必引文献、作者基金等）。如果用户本轮已经通过问卷确认过或明确要求「直接开始写不要提问」，则不再重复提问。本工具只用于写作/投稿设定，不要用它出知识测验。",
	"ask_user_quiz":             "【对话内交互式选择题】只要用户要求「出几道选择题 / 交互式题目 / 随堂测验 / 考考我 / 自测」，或你主动安排知识检查，**必须调用 ask_user_quiz**，绝不能只在正文里写题干、A/B/C/D 和答案。为每题提供 title、options（value 用 A/B/C/D 等短值、label 为选项文本、desc 可选）、answer（必须等于某个 option.value）和 explanation；题目、选项与解析使用用户语言。intro 只写一句引导语，不要泄露答案或解析；提交后由卡片即时判分并展示解析。若用户要的是普通解释/建议而非作答，才使用纯文本。",
	"set_paper_title":           "论文题目不要在写稿前草率定死；必须在完成全文核心章节撰写后，根据最终的方法创新与实验发现调用 set_paper_title 拟定/修订最精准的论文题目，并自动写入论文画布。",
	"spawn_custom_subagent":     "你不受固定子智能体角色限制！当遇到复杂任务（如代码到数学公式推导、跨基准实验叙事提炼、文献矩阵对比、专门的文体去AI味润色等），可自主设计 role 与 system_prompt 并调用 spawn_custom_subagent 派发特定专家子智能体协同完成。",
	"search_claims":             "需要复用或避免重复既有论点时检索论点图。",
	"search_past_decisions":     "改稿前检索历史决策与用户反馈，避免推翻已确认的选择。",
	"search_memory":             "需要确认用户长期偏好或避坑规则时检索记忆。",
	"save_writing_preference":   "用户说「记住/以后都…」时立即调用；只保存可长期复用的规则。",
	"write_paper":               "正文一律通过它写进文档树；goal 用你自己的话描述本次写作要达成什么，不要复述固定章节模板。",
	"read_document":             "改稿前先读目标块；outline 模式能拿到全部 block_id。",
	"edit_document":             "结构性修改（插入标题/新增章节/删除块/改名）用它，标题层级可以随时调整。",
	"detect_structure":          "没有结构或用户要求重排时调用；apply=true 才会写进画布。",
	"list_attachments":          "先看附件定位描述，再决定本次任务带哪些附件（set_active_attachments）。",
	"read_attachment":           "引用附件里的数字/结论前必须读取原文片段，不要凭印象写。",
	"describe_attachment":       "附件缺少定位描述或描述过旧时刷新它。",
	"set_active_attachments":    "把本轮真正需要的附件设为 active，避免无关文件挤占上下文。",
	"list_standards":            "需要确认写作规范/审稿口径时先列出来。",
	"read_standard":             "规范正文被截断时读取全文。",
	"update_plan":               "【强制先全局规划再逐步执行】接到写作/研究任务后的第一步，必须先调用 update_plan 一次性列出接下来大致要做的全部阶段（通常 5–7 步，如：① 全量解析附件/代码与实验数据 → ② 联网检索相关文献与研究定位 → ③ 设计完整论文架构与章节大纲 → ④ 分章撰写正文并嵌入缺失图的占位符与 AI 绘图提示词 → ⑤ 全文数值一致性审计与审稿自检 → ⑥ 基于全文成果拟定/修订最终论文题目并写入画布），把第 1 步设为 running、其余设为 pending；每完成一阶段后再更新状态推进下一步，绝不要只做一步短期规划。",
	"list_local_files":          "当用户提供本地代码目录或实验路径时，先调用它扫描完整目录结构，识别模型定义、训练脚本与实验结果文件。",
	"read_local_file":           "逐文件精读核心源码（模型架构、损失函数、超参数）与实验汇总（指标、消融、图表清单），确保论文中的方法公式、模块名称与实验数据 100% 忠实于代码实现。",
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
			Text: fmt.Sprintf(`You are ThesisLoom Thesis Architect — an agentic academic-writing coordinator.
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
			Text: "## Ground-Truth Experimental Materials\n" +
				renderMaterialsBlock(bb.RawMaterials, 24000) +
				"\nWriting fluency & honesty rule: base primary metrics on the materials above, and feel free to compute straightforward derived deltas, ratios, or percentage changes directly (if complex statistics like p-values are needed, optionally run `run_python_script`). Do NOT behave defensively by re-verifying hashes or deleting valid derived comparisons.",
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
	if quizBlock := renderQuizContext(bb); quizBlock != "" {
		secs = append(secs, promptSection{Name: "quizzes", Order: orderQuiz, Text: quizBlock})
	}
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
2. Be faithful to experimental results without paranoia: never fabricate metrics, while freely stating valid derived deltas/ratios and writing fluent, decisive academic prose.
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
	if missing := missingFigureNumbers(bb); len(missing) > 0 {
		sb.WriteString(fmt.Sprintf("Figures: %d registered | Missing referenced figures: %v (use generate_python_figure or insert_figure_placeholder)\n", len(bb.Figures), missing))
	} else {
		sb.WriteString(fmt.Sprintf("Figures: %d registered\n", len(bb.Figures)))
	}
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
