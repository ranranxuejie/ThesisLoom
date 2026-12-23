package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/verify"
	"thesisloom/internal/writer"
)

const (
	consistencyGuardRounds       = 2
	consistencyRepairMaxSections = 4
)

// RunConsistencyGuard performs a bounded, deterministic audit -> repair loop
// after a full draft exists. The audit is rule-based and never asks a model
// what the ground truth is; only the repair step uses the writer model.
func (m *Manager) RunConsistencyGuard(ctx context.Context, slug string, baseReq llm.CallRequest, workerModel string) {
	settings := appcfg.Load()
	if !settings.ConsistencyGuard {
		return
	}
	for round := 0; round < consistencyGuardRounds; round++ {
		bb, err := LoadBlackboard(slug)
		if err != nil || bb == nil {
			return
		}
		ledger := BuildProjectCanonicalLedger(slug, bb)
		if ledger.Empty() {
			return
		}
		inputs := make([]verify.SectionInput, 0, len(bb.Sections))
		for _, s := range bb.Sections {
			inputs = append(inputs, verify.SectionInput{ID: s.ID, Title: s.Title, Content: s.Content})
		}
		issues := verify.AuditCanonicalFacts(inputs, ledger)
		expectedLang := strings.TrimSpace(bb.ProfileOverride.Language)
		if expectedLang == "" {
			expectedLang = "中文"
		}
		issues = append(issues, verify.AuditLanguageConsistency(inputs, expectedLang)...)
		m.Events.Publish(events.Event{
			Project: slug, Type: "consistency_audit", Agent: "ConsistencyGuard",
			Message: fmt.Sprintf("第 %d 轮确定性一致性审计：%d 项", round+1, len(issues)),
			Data:    map[string]any{"round": round + 1, "issue_count": len(issues), "issues": issues},
		})
		if len(issues) == 0 {
			return
		}

		affected := map[string][]verify.FactIssue{}
		for _, it := range issues {
			for _, sid := range strings.Split(it.SectionID, ",") {
				sid = strings.TrimSpace(sid)
				if sid == "" {
					continue
				}
				affected[sid] = append(affected[sid], it)
			}
		}
		ids := make([]string, 0, len(affected))
		for sid := range affected {
			ids = append(ids, sid)
		}
		sort.Strings(ids)
		if len(ids) > consistencyRepairMaxSections {
			ids = ids[:consistencyRepairMaxSections]
		}
		for _, sid := range ids {
			if err := m.repairSectionConsistency(ctx, slug, sid, affected[sid], ledger, baseReq, workerModel); err != nil {
				m.Events.Publish(events.Event{
					Project: slug, Type: "consistency_repair_error", Agent: "ConsistencyGuard",
					Message: fmt.Sprintf("修复 %s 失败：%v", sid, err),
				})
			}
		}
	}
}

func (m *Manager) repairSectionConsistency(
	ctx context.Context,
	slug, sectionID string,
	issues []verify.FactIssue,
	ledger verify.CanonicalFactLedger,
	baseReq llm.CallRequest,
	workerModel string,
) error {
	settings := appcfg.Load()
	bb, err := LoadBlackboard(slug)
	if err != nil || bb == nil {
		return fmt.Errorf("load blackboard: %w", err)
	}
	var target *SectionDoc
	for i := range bb.Sections {
		if bb.Sections[i].ID == sectionID {
			target = &bb.Sections[i]
			break
		}
	}
	if target == nil || strings.TrimSpace(target.Content) == "" {
		return fmt.Errorf("section %s not found or empty", sectionID)
	}
	before := target.Content
	miniDoc := writer.FromSections(bb.Title, []writer.Section{{
		ID: target.ID, Title: target.Title, Order: target.Order,
		Content: target.Content, Status: target.Status, WordCount: target.WordCount,
	}})
	targets := miniDoc.SectionBlocks(target.ID)
	if len(targets) == 0 {
		return fmt.Errorf("section %s has no writable block", sectionID)
	}
	languageIssue := false
	for _, it := range issues {
		if it.Kind == "language_mismatch" {
			languageIssue = true
			break
		}
	}
	languageRule := ""
	if languageIssue {
		languageRule = "5. 本节语言与论文要求不一致：请将整节改写为中文（方法名、公式、指标名、数据集名保留原样），不要保留英文段落。\n"
	}
	goal := fmt.Sprintf(`修复本节（%s）中被确定性一致性审计标记的数值或归属错误。

严格要求：
1. 只修改与下列发现直接相关的句子；其余文字、段落结构、公式、术语、引用保持原样，不要重写整节。
2. 每个数值必须从 Canonical_Fact_Ledger 中 dataset+model+metric 对应的行复制；不得把数值挪给另一个数据集、模型或指标。
3. 如果发现属于误报（例如句子实际在比较不同实验），保留原句，并在 finish 的 summary 中说明理由。
4. 不要新增材料中没有的实验、数值、引用或结论。
%s
%s`, target.Title, languageRule, verify.FactIssues(issues).RenderPromptBlock())
	pack := m.BuildWriterPack(slug, goal, nil, target.Title)
	// BuildWriterPack already injects the ledger when ConsistencyGuard is on;
	// append the audit findings to the same pack so they survive in the prompt.
	pack.FactLedger = strings.TrimSpace(pack.FactLedger + "\n\n" + verify.FactIssues(issues).RenderPromptBlock())
	m.Events.Publish(events.Event{
		Project: slug, Type: "consistency_repair_start", Agent: "ConsistencyGuard",
		Message: fmt.Sprintf("修复 %s：%d 项发现", target.Title, len(issues)),
		Data:    map[string]any{"section_id": sectionID, "issue_count": len(issues)},
	})
	res, runErr := writer.Run(ctx, &writer.Request{
		Goal: goal, Constraints: "只修复列出的数值/归属错误；不要改动无关内容；保持中文学术表达与原有结构。",
		Document: miniDoc, Targets: targets, Pack: pack, BaseReq: baseReq, Model: workerModel,
		MaxSteps: clampInt(settings.MaxAgentSteps/3, 4, 10),
		MaxOut:   clampInt(settings.MaxOutputTokens, 4096, 12288),
		Timeout:  time.Duration(settings.RequestTimeout) * time.Second,
	})
	if runErr != nil {
		return runErr
	}
	if res == nil || res.Applied == 0 {
		return fmt.Errorf("repair produced no edits")
	}
	merged := miniDoc.ToSections()
	if len(merged) == 0 {
		return fmt.Errorf("repair produced no section content")
	}
	after := SanitizeAcademicProse(merged[0].Content)
	if len([]rune(strings.TrimSpace(after))) < len([]rune(strings.TrimSpace(before)))*60/100 {
		return fmt.Errorf("repair would shrink section from %d to %d chars; reverted", len([]rune(before)), len([]rune(after)))
	}
	_, err = m.WithBlackboard(slug, func(cur *Blackboard) error {
		for i := range cur.Sections {
			if cur.Sections[i].ID != sectionID {
				continue
			}
			cur.Sections[i].Content = after
			cur.Sections[i].WordCount = len([]rune(after))
			cur.Sections[i].Status = "drafted"
			cur.Sections[i].UpdatedAt = nowISO()
			cur.DocumentRevision++
			break
		}
		rebuildClaimsAndAudit(cur)
		return nil
	})
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{
		"section_id": sectionID, "before_chars": len([]rune(before)), "after_chars": len([]rune(after)),
		"applied_blocks": res.Applied, "steps": res.Steps,
	})
	m.Events.Publish(events.Event{
		Project: slug, Type: "consistency_repair_done", Agent: "ConsistencyGuard",
		Message: fmt.Sprintf("修复 %s 完成", target.Title), Data: map[string]any{"result": string(payload)},
	})
	return nil
}
