package swarm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/graph"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
)

// bbStoreMu 串行化黑板磁盘读写，防止 Windows 并发 Rename/ReadFile 触发共享冲突误判文件缺失导致正文被清空。
var bbStoreMu sync.RWMutex

func BlackboardPath(slug string) string {
	safe := paths.SafeProjectName(slug)
	return filepath.Join(paths.ProjectsDir(), safe, "v3_blackboard.json")
}

func defaultSections() []SectionDoc {
	now := nowISO()
	titles := []string{"Abstract", "1. Introduction", "2. Related Work", "3. Method", "4. Experiments and Results", "5. Discussion and Limitations", "6. Conclusion"}
	ids := []string{"abstract", "intro", "related", "method", "experiments", "discussion", "conclusion"}
	out := make([]SectionDoc, 0, len(titles))
	for i := range titles {
		out = append(out, SectionDoc{
			ID: ids[i], Title: titles[i], Order: i + 1, Status: "empty", UpdatedAt: now,
		})
	}
	return out
}

func LoadBlackboard(slug string) (*Blackboard, error) {
	safe := paths.SafeProjectName(slug)
	p := BlackboardPath(safe)

	bbStoreMu.RLock()
	var (
		b   []byte
		err error
	)
	for attempt := 0; attempt < 5; attempt++ {
		b, err = os.ReadFile(p)
		if err == nil || os.IsNotExist(err) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	bbStoreMu.RUnlock()

	if err == nil {
		var bb Blackboard
		if uerr := json.Unmarshal(b, &bb); uerr == nil && bb.ProjectSlug != "" {
			bb.Mode = NormalizePaperMode(string(bb.Mode))
			if len(bb.Sections) == 0 {
				bb.Sections = defaultSections()
			}
			ensureBlackboardDefaults(&bb)
			return &bb, nil
		}
		// 主文件损坏时尝试从 .bak 恢复，绝不用空模板覆盖用户正文！
		if bak, berr := os.ReadFile(p + ".bak"); berr == nil {
			var bb Blackboard
			if json.Unmarshal(bak, &bb) == nil && bb.ProjectSlug != "" {
				bb.Mode = NormalizePaperMode(string(bb.Mode))
				ensureBlackboardDefaults(&bb)
				return &bb, nil
			}
		}
		return nil, fmt.Errorf("blackboard file corrupted: %s", p)
	}
	if !os.IsNotExist(err) {
		// 瞬时 IO / 锁错误绝不能回落到空模板并覆盖磁盘！
		return nil, fmt.Errorf("read blackboard failed: %w", err)
	}

	bb := bootstrapBlackboard(safe)
	_ = SaveBlackboard(bb)
	return bb, nil
}

func SaveBlackboard(bb *Blackboard) error {
	if bb == nil {
		return fmt.Errorf("nil blackboard")
	}
	bb.ProjectSlug = paths.SafeProjectName(bb.ProjectSlug)
	bb.UpdatedAt = nowISO()
	for i := range bb.Sections {
		bb.Sections[i].WordCount = utf8.RuneCountInString(strings.TrimSpace(bb.Sections[i].Content))
	}
	p := BlackboardPath(bb.ProjectSlug)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(bb, "", "  ")
	if err != nil {
		return err
	}
	bbStoreMu.Lock()
	defer bbStoreMu.Unlock()
	// 写新文件前保留一份 .bak 备份
	if cur, rerr := os.ReadFile(p); rerr == nil && len(cur) > 100 {
		_ = os.WriteFile(p+".bak", cur, 0o644)
	}
	tmp := fmt.Sprintf("%s.%d.tmp", p, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := os.Rename(tmp, p); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(25 * time.Millisecond)
		}
	}
	_ = os.Remove(tmp)
	return lastErr
}

func bootstrapBlackboard(slug string) *Blackboard {
	projDir := filepath.Join(paths.ProjectsDir(), slug)
	inputsDir := filepath.Join(projDir, "inputs")
	title := ""
	rawMat := ""
	preset := ""
	if b, err := os.ReadFile(filepath.Join(inputsDir, "inputs.json")); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			if t, _ := m["topic"].(string); strings.TrimSpace(t) != "" {
				title = strings.TrimSpace(t)
			}
			if p, _ := m["paper_preset"].(string); strings.TrimSpace(p) != "" {
				preset = strings.TrimSpace(p)
			}
		}
	}
	for _, fn := range []string{"existing_material.md", "existing_sections.md", "revision_requests.md"} {
		if b, err := os.ReadFile(filepath.Join(inputsDir, fn)); err == nil {
			s := strings.TrimSpace(string(b))
			if s != "" && !isBoilerplateInputTemplate(s) {
				rawMat += fmt.Sprintf("\n\n### %s\n%s", fn, s)
			}
		}
	}
	bb := &Blackboard{
		ProjectSlug:      slug,
		Title:            title,
		Mode:             ModeDrafting,
		RawMaterials:     strings.TrimSpace(rawMat),
		ProfileOverride:  profile.WritingProfile{TerminologyGlossary: map[string]string{}},
		Sections:         defaultSectionsForPreset(preset),
		ClaimGraph:       graph.ClaimGraph{UpdatedAt: nowISO()},
		ConstraintLedger: ctxeng.NewConstraintLedger(),
		ContextState:     ContextMetrics{BudgetTokens: 24000},
		UpdatedAt:        nowISO(),
	}
	ensureBlackboardDefaults(bb)
	applyPresetToBlackboard(bb, preset)
	return bb
}

func isBoilerplateInputTemplate(s string) bool {
	return strings.Contains(s, "请在这里粘贴已有") || strings.Contains(s, "在此填写全文改稿要求")
}

func ensureBlackboardDefaults(bb *Blackboard) {
	if bb.ConstraintLedger == nil {
		bb.ConstraintLedger = ctxeng.NewConstraintLedger()
	}
	if bb.ContextState.BudgetTokens <= 0 {
		bb.ContextState.BudgetTokens = 24000
	}
	if bb.ModelUsage == nil {
		bb.ModelUsage = make(map[string]ModelUsage)
	}
}

func nowISO() string {
	return time.Now().Format("2006-01-02T15:04:05Z07:00")
}
