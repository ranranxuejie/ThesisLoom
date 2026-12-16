package swarm

import (
	"errors"
	"strings"

	"thesisloom/internal/events"
)

// inbox.go —— 收件箱与三档插话语义（对齐 DSH 的 agent/inbox 与 Steer/Queue/Send Now）。
//
//	steer     ：运行中 → 在下一个步骤边界注入，不打断当前工具
//	queue     ：运行中 → 本轮结束后作为下一轮输入
//	interrupt ：立即取消当前 run，然后以该消息开新轮
//
// 空闲时任何模式都直接开新轮。

const (
	InboxSteer     = "steer"
	InboxQueue     = "queue"
	InboxInterrupt = "interrupt"

	inboxQueued   = "queued"
	inboxClaimed  = "claimed"
	inboxDone     = "done"
	inboxDiscard  = "discarded"
	inboxKeepLast = 40
)

func NormalizeInboxMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case InboxSteer:
		return InboxSteer
	case InboxInterrupt:
		return InboxInterrupt
	default:
		return InboxQueue
	}
}

// EnqueueMessage 把一条插话放进收件箱。
func (m *Manager) EnqueueMessage(slug, text, mode string) (InboxMessage, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return InboxMessage{}, errors.New("empty inbox message")
	}
	msg := InboxMessage{
		ID: shortID("inbox"), Text: trimmed, Mode: NormalizeInboxMode(mode),
		Status: inboxQueued, CreatedAt: nowISO(),
	}
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.Inbox = append(cur.Inbox, msg)
		if len(cur.Inbox) > inboxKeepLast {
			cur.Inbox = cur.Inbox[len(cur.Inbox)-inboxKeepLast:]
		}
		return nil
	})
	if err != nil {
		return msg, err
	}
	if bb != nil {
		m.Events.Publish(events.Event{
			Project: slug, Type: "inbox_update", Agent: "Inbox",
			Message: "已排队插话（" + msg.Mode + "）",
			Data:    map[string]any{"inbox": bb.Inbox, "message": msg},
		})
	}
	return msg, nil
}

// claimInbox 原子领取指定模式的排队消息（CAS：只领取 queued）。
func (m *Manager) claimInbox(slug, mode string, max int) []InboxMessage {
	if max <= 0 {
		max = 4
	}
	var claimed []InboxMessage
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Inbox {
			if len(claimed) >= max {
				break
			}
			if cur.Inbox[i].Status != inboxQueued || cur.Inbox[i].Mode != mode {
				continue
			}
			cur.Inbox[i].Status = inboxClaimed
			cur.Inbox[i].ClaimedAt = nowISO()
			claimed = append(claimed, cur.Inbox[i])
		}
		return nil
	})
	if err == nil && bb != nil && len(claimed) > 0 {
		m.Events.Publish(events.Event{
			Project: slug, Type: "inbox_update", Agent: "Inbox",
			Message: "领取插话 " + mode,
			Data:    map[string]any{"inbox": bb.Inbox},
		})
	}
	return claimed
}

// finishInbox 把已领取的消息标记为完成或丢弃。
func (m *Manager) finishInbox(slug string, ids []string, status string) {
	if len(ids) == 0 {
		return
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Inbox {
			if set[cur.Inbox[i].ID] {
				cur.Inbox[i].Status = status
			}
		}
		return nil
	})
	if err == nil && bb != nil {
		m.Events.Publish(events.Event{
			Project: slug, Type: "inbox_update", Agent: "Inbox",
			Message: "收件箱状态更新",
			Data:    map[string]any{"inbox": bb.Inbox},
		})
	}
}

// ListInbox 返回当前收件箱。
func (m *Manager) ListInbox(slug string) []InboxMessage {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return []InboxMessage{}
	}
	if bb.Inbox == nil {
		return []InboxMessage{}
	}
	return bb.Inbox
}

// InterruptAndEnqueue 实现 Send Now：取消当前 run 后把消息作为下一轮输入。
func (m *Manager) InterruptAndEnqueue(slug, text string) (InboxMessage, error) {
	m.CancelRun(slug)
	return m.EnqueueMessage(slug, text, InboxQueue)
}
