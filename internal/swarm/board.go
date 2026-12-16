package swarm

import (
	"errors"
	"fmt"
	"strings"

	"thesisloom/internal/events"
)

// board.go —— 任务板（对齐 DSH 的 dsh-agent-team 语义）。
//
//	就绪 = status == pending 且 blockedBy 全部 done
//	认领/完成必须携带 expectedRevision，否则 STALE_REVISION
//	writeScope 只产生告警，不阻止（与 DSH 一致）

var (
	ErrBoardStaleRevision = errors.New("TEAM_TASK_STALE_REVISION")
	ErrBoardBlocked       = errors.New("TEAM_TASK_BLOCKED")
	ErrBoardNotFound      = errors.New("TEAM_TASK_NOT_FOUND")
)

const boardKeepLast = 40

func boardReady(bb *Blackboard, t BoardTask) bool {
	if t.Status != "pending" {
		return false
	}
	done := make(map[string]bool, len(bb.Board))
	for _, other := range bb.Board {
		if other.Status == "done" {
			done[other.ID] = true
		}
	}
	for _, dep := range t.BlockedBy {
		if !done[dep] {
			return false
		}
	}
	return true
}

func boardWriteWarnings(bb *Blackboard, t BoardTask) []string {
	if len(t.WriteScope) == 0 {
		return nil
	}
	scope := make(map[string]bool, len(t.WriteScope))
	for _, s := range t.WriteScope {
		scope[s] = true
	}
	var warns []string
	for _, other := range bb.Board {
		if other.ID == t.ID || other.Status != "running" {
			continue
		}
		for _, s := range other.WriteScope {
			if scope[s] {
				warns = append(warns, fmt.Sprintf("%s 正在写同一作用域 %s", other.ID, s))
				break
			}
		}
	}
	return warns
}

func (m *Manager) publishBoard(slug string, bb *Blackboard) {
	if bb == nil {
		return
	}
	board := bb.Board
	if board == nil {
		board = []BoardTask{}
	}
	ready := 0
	for _, t := range board {
		if boardReady(bb, t) {
			ready++
		}
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "board_update", Agent: "TaskBoard",
		Message: fmt.Sprintf("任务板 %d 项，就绪 %d", len(board), ready),
		Data:    map[string]any{"board": board, "ready": ready},
	})
}

// CreateBoardTasks 追加任务（已存在同 ID 的跳过）。
func (m *Manager) CreateBoardTasks(slug string, tasks []BoardTask) []BoardTask {
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		existing := make(map[string]bool, len(cur.Board))
		for _, t := range cur.Board {
			existing[t.ID] = true
		}
		for _, t := range tasks {
			if t.ID == "" {
				t.ID = shortID("task")
			}
			if existing[t.ID] {
				continue
			}
			if t.Status == "" {
				t.Status = "pending"
			}
			if t.CreatedAt == "" {
				t.CreatedAt = nowISO()
			}
			t.UpdatedAt = nowISO()
			cur.Board = append(cur.Board, t)
			existing[t.ID] = true
		}
		if len(cur.Board) > boardKeepLast {
			cur.Board = cur.Board[len(cur.Board)-boardKeepLast:]
		}
		return nil
	})
	if err != nil || bb == nil {
		return nil
	}
	m.publishBoard(slug, bb)
	return bb.Board
}

// ListBoard 返回任务板快照。
func (m *Manager) ListBoard(slug string) []BoardTask {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return []BoardTask{}
	}
	if bb.Board == nil {
		return []BoardTask{}
	}
	return bb.Board
}

// ClaimBoardTask 以 CAS 认领任务。
func (m *Manager) ClaimBoardTask(slug, id string, expectedRevision int, owner string) (BoardTask, error) {
	var out BoardTask
	var claimErr error
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Board {
			t := &cur.Board[i]
			if t.ID != id {
				continue
			}
			if t.Revision != expectedRevision {
				claimErr = ErrBoardStaleRevision
				return nil
			}
			if !boardReady(cur, *t) {
				claimErr = ErrBoardBlocked
				return nil
			}
			t.Status = "running"
			t.Owner = owner
			t.Revision++
			t.UpdatedAt = nowISO()
			out = *t
			return nil
		}
		claimErr = ErrBoardNotFound
		return nil
	})
	if err != nil {
		return out, err
	}
	if claimErr != nil {
		return out, claimErr
	}
	m.publishBoard(slug, bb)
	return out, nil
}

// CompleteBoardTask 完成一个已认领任务。
func (m *Manager) CompleteBoardTask(slug, id string, expectedRevision int, result string) (BoardTask, error) {
	return m.mutateBoardTask(slug, id, expectedRevision, func(cur *Blackboard, t *BoardTask) error {
		if t.Status != "running" {
			return ErrBoardBlocked
		}
		t.Status = "done"
		t.Result = clipText(result, 400)
		t.Revision++
		t.UpdatedAt = nowISO()
		return nil
	})
}

// FailBoardTask 标记失败并累计尝试次数（attempts >= 2 时置 failed，否则回 pending 待重试）。
func (m *Manager) FailBoardTask(slug, id string, expectedRevision int, reason string) (BoardTask, error) {
	return m.mutateBoardTask(slug, id, expectedRevision, func(cur *Blackboard, t *BoardTask) error {
		t.Attempts++
		t.Result = clipText(reason, 300)
		if t.Attempts >= 2 {
			t.Status = "failed"
		} else {
			t.Status = "pending"
			t.Owner = ""
		}
		t.Revision++
		t.UpdatedAt = nowISO()
		return nil
	})
}

func (m *Manager) mutateBoardTask(slug, id string, expectedRevision int, fn func(bb *Blackboard, t *BoardTask) error) (BoardTask, error) {
	var out BoardTask
	var opErr error
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Board {
			t := &cur.Board[i]
			if t.ID != id {
				continue
			}
			if t.Revision != expectedRevision {
				opErr = ErrBoardStaleRevision
				return nil
			}
			if e := fn(cur, t); e != nil {
				opErr = e
				return nil
			}
			out = *t
			return nil
		}
		opErr = ErrBoardNotFound
		return nil
	})
	if err != nil {
		return out, err
	}
	if opErr != nil {
		return out, opErr
	}
	m.publishBoard(slug, bb)
	return out, nil
}

// ReadyBoardTasks 返回当前就绪任务。
func (m *Manager) ReadyBoardTasks(slug string) []BoardTask {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return nil
	}
	var out []BoardTask
	for _, t := range bb.Board {
		if boardReady(bb, t) {
			out = append(out, t)
		}
	}
	return out
}

// ResetBoard 清空任务板（新一轮规划时使用）。
func (m *Manager) ResetBoard(slug string) []BoardTask {
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		cur.Board = nil
		return nil
	})
	if err != nil || bb == nil {
		return nil
	}
	m.publishBoard(slug, bb)
	return bb.Board
}

// boardSectionTaskID 用章节 ID 生成稳定任务 ID，便于幂等创建。
func boardSectionTaskID(sectionID string) string {
	return "task_draft_" + strings.TrimSpace(sectionID)
}

// RunBoardTask 是单发 worker 的统一外壳：建任务 → CAS 认领 → 执行 → 完成/失败。
// 已完成的任务直接返回结果（幂等），避免重复执行昂贵的 LLM 调用。
func (m *Manager) RunBoardTask(slug string, spec BoardTask, owner string, fn func() (string, error)) (string, error) {
	if spec.ID == "" {
		spec.ID = shortID("task")
	}
	m.CreateBoardTasks(slug, []BoardTask{spec})

	var cur BoardTask
	for _, t := range m.ListBoard(slug) {
		if t.ID == spec.ID {
			cur = t
			break
		}
	}
	if cur.ID == "" {
		cur = spec
	}
	if cur.Status == "done" {
		return cur.Result, nil
	}

	claimed, err := m.ClaimBoardTask(slug, cur.ID, cur.Revision, owner)
	if err != nil {
		if errors.Is(err, ErrBoardStaleRevision) || errors.Is(err, ErrBoardBlocked) {
			// 并发下别人已认领：直接执行，不阻塞主流程
			claimed = cur
		} else {
			return "", err
		}
	}
	result, runErr := fn()
	if runErr != nil {
		if claimed.ID != "" {
			_, _ = m.FailBoardTask(slug, cur.ID, claimed.Revision, clipText(runErr.Error(), 240))
		}
		return "", runErr
	}
	if claimed.ID != "" {
		_, _ = m.CompleteBoardTask(slug, cur.ID, claimed.Revision, result)
	}
	return result, nil
}

// UpsertBoardTask 以「覆盖式」更新任务（用于单发 worker 的状态可见性，
// 与并行写作路径的 CAS 认领互补）。
func (m *Manager) UpsertBoardTask(slug string, spec BoardTask) BoardTask {
	if spec.ID == "" {
		spec.ID = shortID("task")
	}
	var out BoardTask
	bb, err := m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Board {
			if cur.Board[i].ID != spec.ID {
				continue
			}
			if spec.CreatedAt == "" {
				spec.CreatedAt = cur.Board[i].CreatedAt
			}
			if spec.Attempts == 0 {
				spec.Attempts = cur.Board[i].Attempts
			}
			spec.Revision = cur.Board[i].Revision + 1
			spec.UpdatedAt = nowISO()
			cur.Board[i] = spec
			out = spec
			return nil
		}
		if spec.Revision == 0 {
			spec.Revision = 1
		}
		if spec.CreatedAt == "" {
			spec.CreatedAt = nowISO()
		}
		spec.UpdatedAt = nowISO()
		cur.Board = append(cur.Board, spec)
		if len(cur.Board) > boardKeepLast {
			cur.Board = cur.Board[len(cur.Board)-boardKeepLast:]
		}
		out = spec
		return nil
	})
	if err == nil && bb != nil {
		m.publishBoard(slug, bb)
	}
	return out
}
