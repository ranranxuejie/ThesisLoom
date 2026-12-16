package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesisloom/internal/attach"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/standards"
)

// materials.go —— v4 附件库与写作规范的桥接层。

// SyncAttachments 把附件索引同步进黑板，工作区接口与前端卡片都读黑板。
func (m *Manager) SyncAttachments(slug string) []attach.Attachment {
	items := attach.NewStore(slug).List()
	// 保证 JSON 里 tags / used_by 始终是数组（前端不必处理 null）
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
		// 清理已删除附件在 active 列表中的残留
		alive := make(map[string]bool, len(items))
		for _, a := range items {
			alive[a.ID] = true
		}
		next := make([]string, 0, len(bb.ActiveAttachments))
		for _, id := range bb.ActiveAttachments {
			if alive[id] {
				next = append(next, id)
			}
		}
		bb.ActiveAttachments = next
		return nil
	})
	return items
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
	if len(ids) == 0 || maxChars <= 0 {
		return ""
	}
	store := attach.NewStore(slug)
	byID := make(map[string]attach.Attachment)
	for _, a := range store.List() {
		byID[a.ID] = a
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

// SetActiveAttachments 设置「本轮任务要带的附件」。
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
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		bb.ActiveAttachments = clean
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
