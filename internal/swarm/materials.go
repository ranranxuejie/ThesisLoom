package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/attach"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/research"
	"thesisloom/internal/standards"
	"thesisloom/internal/verify"
)

// materials.go —— v4 附件库与写作规范的桥接层。

// SyncAttachments 把附件索引同步进黑板，工作区接口与前端卡片都读黑板。
// 新上传的可用附件自动纳入本轮上下文，同时严格尊重用户手动取消勾选的 MutedAttachments。
func (m *Manager) SyncAttachments(slug string) []attach.Attachment {
	items := attach.NewStore(slug).List()
	for i := range items {
		if items[i].Tags == nil {
			items[i].Tags = []string{}
		}
		if items[i].UsedBy == nil {
			items[i].UsedBy = []string{}
		}
	}
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.Attachments = items
		muted := make(map[string]bool, len(bb.MutedAttachments))
		for _, id := range bb.MutedAttachments {
			muted[id] = true
		}
		validSet := make(map[string]bool, len(items))
		next := make([]string, 0, len(items))
		for _, a := range items {
			validSet[a.ID] = true
			if (a.Status == "ready" || a.Status == "partial" || a.HasText()) && !muted[a.ID] {
				next = append(next, a.ID)
			}
		}
		// 清理已被删除的 muted id
		var keptMuted []string
		for _, id := range bb.MutedAttachments {
			if validSet[id] {
				keptMuted = append(keptMuted, id)
			}
		}
		bb.MutedAttachments = keptMuted
		bb.ActiveAttachments = next
		return nil
	})
	return items
}

// CombinedGroundTruthMaterials 统一合并旧版 RawMaterials 与所有启用中的 v4 附件正文，
// 供结构识别、约束台账、论点图谱、数值审计、补丁与盲审面板共享同一事实基座。
func CombinedGroundTruthMaterials(slug string, bb *Blackboard, maxChars int) string {
	var parts []string
	if bb != nil && strings.TrimSpace(bb.RawMaterials) != "" {
		parts = append(parts, strings.TrimSpace(bb.RawMaterials))
	}
	if strings.TrimSpace(slug) != "" {
		store := attach.NewStore(slug)
		items := store.List()
		activeSet := map[string]bool{}
		if bb != nil && len(bb.ActiveAttachments) > 0 {
			for _, id := range bb.ActiveAttachments {
				activeSet[id] = true
			}
		}
		for _, a := range items {
			if len(activeSet) > 0 && !activeSet[a.ID] {
				continue
			}
			if a.Kind == "bib" {
				continue
			}
			txt := strings.TrimSpace(store.ReadText(a))
			if txt == "" {
				continue
			}
			parts = append(parts, fmt.Sprintf("### [Attachment: %s]\n%s", a.Name, txt))
		}
	}
	joined := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if maxChars > 0 {
		return firstRunes(joined, maxChars)
	}
	return joined
}

// BuildProjectFactSheet 为指定项目构建确定性实验事实审计表（表格重叠、协议差异、图清单、BibTeX 键）。
func BuildProjectFactSheet(slug string, bb *Blackboard) verify.FactSheet {
	mat := CombinedGroundTruthMaterials(slug, bb, 80000)
	var bibKeys []string
	if bb != nil {
		for _, c := range bb.PaperCards {
			if strings.TrimSpace(c.CiteKey) != "" {
				bibKeys = append(bibKeys, c.CiteKey)
			}
		}
	}
	var imgs []string
	if strings.TrimSpace(slug) != "" {
		for _, a := range attach.NewStore(slug).List() {
			if a.Kind == "image" {
				imgs = append(imgs, a.Name)
			}
		}
	}
	return verify.BuildExperimentFactSheet(mat, bibKeys, imgs)
}

// ImportBibTeXIntoBlackboard 解析上传的 .bib 文件并原样保留 CiteKey 写入 bb.PaperCards。
func (m *Manager) ImportBibTeXIntoBlackboard(slug, bibText string) int {
	entries := attach.ParseBibTeX(bibText)
	if len(entries) == 0 {
		return 0
	}
	added := 0
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		seen := make(map[string]bool, len(bb.PaperCards))
		for _, c := range bb.PaperCards {
			seen[strings.ToLower(strings.TrimSpace(c.CiteKey))] = true
		}
		for _, e := range entries {
			lk := strings.ToLower(strings.TrimSpace(e.CiteKey))
			if lk == "" || seen[lk] {
				continue
			}
			seen[lk] = true
			card := research.PaperCard{
				CiteKey:     e.CiteKey,
				Title:       e.Title,
				Authors:     e.Authors,
				Year:        e.Year,
				Venue:       e.Venue,
				URL:         e.URL,
				Abstract:    e.Abstract,
				KeyFindings: e.Abstract,
				BibTeX:      e.RawBib,
				Source:      "bibtex",
			}
			if strings.TrimSpace(card.BibTeX) == "" {
				card.BibTeX = research.BuildBibTeX(card)
			}
			bb.PaperCards = append(bb.PaperCards, card)
			added++
		}
		return nil
	})
	if added > 0 {
		m.Events.Publish(events.Event{
			Project: slug, Type: "papers_imported", Agent: "AttachmentLibrarian",
			Message: fmt.Sprintf("已从 BibTeX 自动导入 %d 篇参考文献（保留原始 cite_key）", added),
		})
	}
	return added
}

// DescribeAttachment 为附件生成/刷新「模型定位描述」。
func (m *Manager) DescribeAttachment(ctx context.Context, slug, id string, baseReq llm.CallRequest, workerModel string) (attach.Attachment, error) {
	store := attach.NewStore(slug)
	a, ok := store.Get(id)
	if !ok {
		return attach.Attachment{}, fmt.Errorf("附件不存在: %s", id)
	}
	model := strings.TrimSpace(workerModel)
	if model == "" {
		model = baseReq.Model
	}
	// 没有可用文本（扫描版 PDF / 图片 / 抽取失败）时也生成确定性定位描述，
	// 保证附件卡片永远有信息可用；这里不返回错误，避免上传流程被打断。
	p := store.Describe(ctx, a, baseReq, model)
	if err := store.SetPositioning(a, p); err != nil {
		return a, err
	}
	a.Positioning = &p
	if len(p.Tags) > 0 {
		a.Tags = p.Tags
	}
	m.SyncAttachments(slug)
	m.Events.Publish(events.Event{
		Project: slug, Type: "attachment_described", Agent: "AttachmentLibrarian",
		Message: "已生成附件定位描述：" + a.Name,
		Data:    map[string]any{"attachment_id": a.ID, "summary": p.Summary},
	})
	return a, nil
}

// renderAttachmentContext 把选中的附件正文渲染成写作提示段：
// 每个附件带「名称 / 类型 / 字数 / 摘要 / 定位 / 标签」，正文截断到 maxChars 字。
// 没有可用附件时返回空串（调用方据此决定是否追加 Selected attachments 段）。
func (m *Manager) renderAttachmentContext(slug string, ids []string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	store := attach.NewStore(slug)
	all := store.List()
	if len(all) == 0 {
		return ""
	}
	byID := make(map[string]attach.Attachment, len(all))
	for _, a := range all {
		byID[a.ID] = a
	}
	// 默认自动纳入全部可用附件，不强迫用户手工勾选
	if len(ids) == 0 {
		for _, a := range all {
			if a.Status == "ready" || a.Status == "partial" || a.HasText() {
				ids = append(ids, a.ID)
			}
		}
	}
	if len(ids) == 0 {
		return ""
	}
	var sb strings.Builder
	included := 0
	for _, id := range ids {
		a, ok := byID[strings.TrimSpace(id)]
		if !ok {
			continue
		}
		text, ok := store.TextByID(a.ID)
		if !ok {
			continue
		}
		sb.WriteString(fmt.Sprintf("\n### %s（%s，%d 字，id=%s）\n", a.Name, a.Kind, a.Chars, a.ID))
		if a.Positioning != nil {
			if s := strings.TrimSpace(a.Positioning.Summary); s != "" {
				sb.WriteString("摘要: " + s + "\n")
			}
			if len(a.Positioning.UseFor) > 0 {
				sb.WriteString("可用于: " + strings.Join(a.Positioning.UseFor, "；") + "\n")
			}
		}
		if len(a.Tags) > 0 {
			sb.WriteString("标签: " + strings.Join(a.Tags, "、") + "\n")
		}
		sb.WriteString("正文（已截断）:\n" + firstRunes(text, maxChars) + "\n")
		included++
	}
	if included == 0 {
		return ""
	}
	return strings.TrimSpace(sb.String())
}

// markAttachmentsUsed 记录附件被哪个任务/章节用过（附件卡片的 used_by 字段）。
func (m *Manager) markAttachmentsUsed(slug string, ids []string, ref string) {
	if len(ids) == 0 {
		return
	}
	store := attach.NewStore(slug)
	changed := false
	for _, id := range ids {
		if store.MarkUsed(id, ref) {
			changed = true
		}
	}
	if changed {
		m.SyncAttachments(slug)
	}
}

// SetActiveAttachments 设置「本轮任务要带的附件」，并记录被手动取消的条目以防刷新回弹。
func (m *Manager) SetActiveAttachments(slug string, ids []string) []string {
	clean := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	all := attach.NewStore(slug).List()
	var muted []string
	for _, a := range all {
		if !seen[a.ID] {
			muted = append(muted, a.ID)
		}
	}
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.ActiveAttachments = clean
		bb.MutedAttachments = muted
		return nil
	})
	m.Events.Publish(events.Event{
		Project: slug, Type: "attachments_updated", Agent: "AttachmentLibrarian",
		Message: fmt.Sprintf("本轮附件：%d 个", len(clean)),
		Data:    map[string]any{"ids": clean},
	})
	return clean
}

// attachmentToolResult 渲染附件列表工具输出（给 Lead / Writer 决策用）。
func attachmentToolResult(items []attach.Attachment) string {
	rows := make([]map[string]any, 0, len(items))
	for _, a := range items {
		row := map[string]any{
			"id": a.ID, "name": a.Name, "kind": a.Kind, "chars": a.Chars,
			"status": a.Status, "pages": a.Pages, "tags": a.Tags, "used_by": a.UsedBy,
		}
		if a.Positioning != nil {
			row["summary"] = a.Positioning.Summary
			row["use_for"] = a.Positioning.UseFor
			row["locators"] = a.Positioning.Locators
		}
		rows = append(rows, row)
	}
	payload, _ := json.Marshal(rows)
	return fmt.Sprintf(`{"ok":true,"count":%d,"attachments":%s}`, len(rows), string(payload))
}

// standardsToolResult 渲染规范列表工具输出。
func standardsToolResult() string {
	items := standards.NewStore().List()
	rows := make([]map[string]any, 0, len(items))
	for _, it := range items {
		rows = append(rows, map[string]any{
			"id": it.ID, "name": it.Name, "category": it.Category,
			"enabled": it.Enabled, "chars": it.Chars, "summary": it.Summary,
		})
	}
	payload, _ := json.Marshal(rows)
	return fmt.Sprintf(`{"ok":true,"count":%d,"standards":%s}`, len(rows), string(payload))
}
