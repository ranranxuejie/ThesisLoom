package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/profile"
	"thesisloom/internal/writer"
)

// isFramingSection 识别摘要/引言/结论等“总领与收尾”章节，安排在主体章节并行成稿后的 Wave 2 撰写，
// 确保摘要、引言与结论能够准确汇总正文的全部实验发现、公式与局限性。
func isFramingSection(sec SectionDoc) bool {
	s := strings.ToLower(strings.TrimSpace(sec.ID + " " + sec.Title))
	for _, kw := range []string{"abstract", "摘要", "intro", "引言", "绪论", "conclusion", "结论", "总结"} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// RunParallelDocumentWriting 按两波并发撰写多节论文（Wave 1 主体并发 + Wave 2 摘要/引言/结论收敛）。
// 所有并发 worker 共享完全一致的 Static-First Prefix（规范/FactSheet/材料/引用目录），
// 最大化命中大模型 Provider 的 Prompt KV Cache，同时把整篇初稿墙钟耗时压缩 3–4×。
func (m *Manager) RunParallelDocumentWriting(
	ctx context.Context,
	slug, goal, constraints string,
	targetSecIDs []string,
	attachmentIDs []string,
	effProf profile.WritingProfile,
	baseReq llm.CallRequest,
	workerModel string,
) (*writer.Result, error) {
	settings := appcfg.Load()
	bb, err := LoadBlackboard(slug)
	if err != nil {
		return nil, err
	}
	secByID := make(map[string]SectionDoc, len(bb.Sections))
	for _, s := range bb.Sections {
		secByID[s.ID] = s
	}
	var wave1, wave2 []SectionDoc
	seen := map[string]bool{}
	for _, id := range targetSecIDs {
		s, ok := secByID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		if isFramingSection(s) {
			wave2 = append(wave2, s)
		} else {
			wave1 = append(wave1, s)
		}
	}
	// 如果全部都是 framing 或全部都是主体，直接同一波并发即可
	if len(wave1) == 0 {
		wave1, wave2 = wave2, nil
	}
	conc := settings.Concurrency
	if conc < 2 {
		conc = 2
	}
	if conc > 6 {
		conc = 6
	}

	total := &writer.Result{}
	var mu sync.Mutex
	runWave := func(waveName string, secs []SectionDoc) error {
		if len(secs) == 0 {
			return nil
		}
		// 整波共享同一份冻结的上下文包（除目标块外前缀字节 100% 相同 → 吃满 KV Cache）
		waveTitles := make([]string, 0, len(secs))
		for _, sec := range secs {
			waveTitles = append(waveTitles, sec.Title)
		}
		sharedPack := m.BuildWriterPack(slug, goal, attachmentIDs, strings.Join(waveTitles, " "))
		sem := make(chan struct{}, conc)
		var wg sync.WaitGroup
		var firstErr error
		for _, sec := range secs {
			wg.Add(1)
			go func(target SectionDoc) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}
				res, werr := m.writeOneSectionIsolated(ctx, slug, target, goal, constraints, sharedPack, attachmentIDs, baseReq, workerModel, settings, "")
				mu.Lock()
				if res != nil {
					total.Applied += res.Applied
					total.Steps += res.Steps
					total.Tokens += res.Tokens
					total.CostUSD += res.CostUSD
					total.Errors = append(total.Errors, res.Errors...)
				}
				if werr != nil && firstErr == nil {
					firstErr = werr
				}
				mu.Unlock()
			}(sec)
		}
		wg.Wait()
		m.Events.Publish(events.Event{
			Project: slug, Type: "writer_progress", Agent: "ParallelWriterSwarm",
			Message: fmt.Sprintf("%s 并行完成 %d 节", waveName, len(secs)),
		})
		return firstErr
	}

	if err := runWave("主体章节 Wave 1", wave1); err != nil && total.Applied == 0 {
		return total, err
	}
	if err := runWave("总领与结论 Wave 2", wave2); err != nil && total.Applied == 0 {
		return total, err
	}
	// Safety net for a model that returned plain text instead of tool calls:
	// retry any target section that is still empty or too short. This turns a
	// silent missing chapter into a bounded, explicit recovery attempt.
	m.recoverEmptySections(ctx, slug, goal, constraints, targetSecIDs, attachmentIDs, baseReq, workerModel, settings, total)
	total.Summary = fmt.Sprintf("两波并行撰写完成 %d 节（写入 %d 块 / 共 %d 步）。", len(wave1)+len(wave2), total.Applied, total.Steps)
	if fresh, e := LoadBlackboard(slug); e == nil && fresh != nil {
		m.offloadCompletedSections(slug, fresh)
		m.publishDocument(slug, fresh)
	}
	_ = effProf
	return total, nil
}

// writeOneSectionIsolated 在独立单节文档视图上运行 WriterAgent，写完后原子合入 Blackboard 并生成 Handoff。
func (m *Manager) writeOneSectionIsolated(
	ctx context.Context,
	slug string,
	target SectionDoc,
	goal, constraints string,
	sharedPack writer.ContextPack,
	attachmentIDs []string,
	baseReq llm.CallRequest,
	workerModel string,
	settings appcfg.Settings,
	retryNote string,
) (*writer.Result, error) {
	saID := "sa_writer_" + target.ID
	m.startSubagent(slug, saID, "Writer:"+target.Title, "Writer", "并行撰写 "+target.Title)
	miniDoc := writer.FromSections(sharedPack.Title, []writer.Section{{
		ID: target.ID, Title: target.Title, Order: target.Order,
		Content: target.Content, Status: target.Status, WordCount: target.WordCount,
	}})
	targets := miniDoc.SectionBlocks(target.ID)
	secGoal := fmt.Sprintf("%s\n当前仅聚焦撰写本节：%s（section_id=%s），无需管其它章节。", goal, target.Title, target.ID)
	if strings.TrimSpace(retryNote) != "" {
		secGoal += "\n\n" + retryNote
	}
	m.appendSubagentTurn(slug, saID, "architect", "请撰写章节《"+target.Title+"》。\n\n"+secGoal)

	res, err := writer.Run(ctx, &writer.Request{
		Goal: secGoal, Constraints: constraints, Document: miniDoc, Targets: targets,
		Pack: sharedPack, BaseReq: baseReq, Model: workerModel,
		MaxSteps: clampInt(settings.MaxAgentSteps/2, 6, 16),
		MaxOut:   clampInt(settings.MaxOutputTokens, 4096, 12288),
		Timeout:  time.Duration(settings.RequestTimeout) * time.Second,
		OnEvent: func(kind, msg string) {
			m.touchSubagent(slug, saID, func(sa *SubagentState) {
				sa.CurrentTool = kind
				sa.StepCount++
			})
		},
	})
	if res != nil && res.Tokens > 0 {
		m.recordModelUsage(slug, firstNonEmptyStr(workerModel, baseReq.Model), ModelRoleExecutor, res.Tokens, 0, res.CostUSD)
	}
	if err != nil {
		m.appendSubagentTurn(slug, saID, "subagent", "处理失败："+err.Error())
		m.finishSubagent(slug, saID, "failed", clipText(err.Error(), 120))
		return res, err
	}
	mergedSecs := miniDoc.ToSections()
	if debugPath := strings.TrimSpace(os.Getenv("THESISLOOM_WRITER_DEBUG")); debugPath != "" {
		mergedLen, mergedText := 0, ""
		if len(mergedSecs) > 0 {
			mergedLen = len([]rune(mergedSecs[0].Content))
			mergedText = firstRunes(mergedSecs[0].Content, 200)
		}
		raw, _ := json.Marshal(map[string]any{
			"event": "parallel_merge", "section": target.ID, "applied": safeApplied(res),
			"merged_sections": len(mergedSecs), "merged_chars": mergedLen, "preview": mergedText,
			"target_blocks": targets,
		})
		if f, e := os.OpenFile(debugPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); e == nil {
			_, _ = f.Write(append(raw, '\n'))
			_ = f.Close()
		}
	}
	if len(mergedSecs) > 0 {
		clean := SanitizeAcademicProse(mergedSecs[0].Content)
		_, saveErr := m.WithBlackboard(slug, func(bb *Blackboard) error {
			for i := range bb.Sections {
				if bb.Sections[i].ID == target.ID {
					bb.Sections[i].Content = clean
					bb.Sections[i].WordCount = len([]rune(clean))
					if len([]rune(strings.TrimSpace(clean))) >= minSectionChars {
						bb.Sections[i].Status = "drafted"
					} else if strings.TrimSpace(clean) != "" {
						bb.Sections[i].Status = "drafting"
					}
					bb.Sections[i].UpdatedAt = nowISO()
					bb.DocumentRevision++
					break
				}
			}
			rebuildClaimsAndAudit(bb)
			return nil
		})
		if debugPath := strings.TrimSpace(os.Getenv("THESISLOOM_WRITER_DEBUG")); debugPath != "" {
			raw, _ := json.Marshal(map[string]any{
				"event": "parallel_save", "section": target.ID, "clean_chars": len([]rune(clean)), "error": fmt.Sprint(saveErr),
			})
			if f, e := os.OpenFile(debugPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); e == nil {
				_, _ = f.Write(append(raw, '\n'))
				_ = f.Close()
			}
		}
		if fresh, e := LoadBlackboard(slug); e == nil && fresh != nil {
			for _, s := range fresh.Sections {
				if s.ID == target.ID && strings.TrimSpace(s.Content) != "" {
					m.verifySectionCitations(slug, fresh, s.ID, s.Content)
					m.SaveHandoff(slug, BuildHandoff(s, s.Content))
					break
				}
			}
		}
	}
	m.markAttachmentsUsed(slug, attachmentIDs, "section:"+target.ID)
	answer := ""
	if len(mergedSecs) > 0 {
		answer = strings.TrimSpace(mergedSecs[0].Content)
	}
	if answer == "" {
		answer = fmt.Sprintf("已完成 %s（%d 块）", target.Title, safeApplied(res))
	}
	m.appendSubagentTurn(slug, saID, "subagent", answer)
	m.finishSubagent(slug, saID, "done", fmt.Sprintf("完成 %s（%d 块）", target.Title, safeApplied(res)))
	return res, nil
}

// recoverEmptySections retries target sections that are still empty or below
// the minimum drafted length after the normal parallel waves. The retry uses
// the same writer and evidence pack, with an explicit instruction to call
// write_block instead of answering in plain text.
func (m *Manager) recoverEmptySections(
	ctx context.Context,
	slug, goal, constraints string,
	targetSecIDs []string,
	attachmentIDs []string,
	baseReq llm.CallRequest,
	workerModel string,
	settings appcfg.Settings,
	total *writer.Result,
) {
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return
	}
	byID := map[string]SectionDoc{}
	for _, s := range bb.Sections {
		byID[s.ID] = s
	}
	for _, id := range targetSecIDs {
		target, ok := byID[id]
		if !ok || len([]rune(strings.TrimSpace(target.Content))) >= minSectionChars {
			continue
		}
		sharedPack := m.BuildWriterPack(slug, goal, attachmentIDs, target.Title)
		note := "上一次写作没有在本节写入足够正文。请立即调用 write_block 或 append_paragraph 写入本节；不要只在聊天中输出计划或解释。完成正文后再调用 finish。"
		res, werr := m.writeOneSectionIsolated(ctx, slug, target, goal, constraints, sharedPack, attachmentIDs, baseReq, workerModel, settings, note)
		if res != nil {
			total.Applied += res.Applied
			total.Steps += res.Steps
			total.Tokens += res.Tokens
			total.CostUSD += res.CostUSD
			total.Errors = append(total.Errors, res.Errors...)
		}
		if werr != nil {
			m.Events.Publish(events.Event{
				Project: slug, Type: "writer_progress", Agent: "EmptySectionRecovery",
				Message: fmt.Sprintf("补写 %s 失败：%v", target.Title, werr),
			})
		}
	}
}
