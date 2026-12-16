package swarm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"thesisloom/internal/ctxeng"
	"thesisloom/internal/graph"
	"thesisloom/internal/paths"
	"thesisloom/internal/profile"
)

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
	if b, err := os.ReadFile(p); err == nil {
		var bb Blackboard
		if json.Unmarshal(b, &bb) == nil && bb.ProjectSlug != "" {
			bb.Mode = NormalizePaperMode(string(bb.Mode))
			if len(bb.Sections) == 0 {
				bb.Sections = defaultSections()
			}
			ensureBlackboardDefaults(&bb)
			return &bb, nil
		}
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
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func bootstrapBlackboard(slug string) *Blackboard {
	projDir := filepath.Join(paths.ProjectsDir(), slug)
	inputsDir := filepath.Join(projDir, "inputs")
	title := ""
	rawMat := ""
	if b, err := os.ReadFile(filepath.Join(inputsDir, "inputs.json")); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			if t, _ := m["topic"].(string); strings.TrimSpace(t) != "" {
				title = strings.TrimSpace(t)
			}
		}
	}
	for _, fn := range []string{"existing_material.md", "existing_sections.md", "revision_requests.md"} {
		if b, err := os.ReadFile(filepath.Join(inputsDir, fn)); err == nil {
			s := strings.TrimSpace(string(b))
			if s != "" {
				rawMat += fmt.Sprintf("\n\n### %s\n%s", fn, s)
			}
		}
	}
	if title == "" {
		title = slug
	}
	bb := &Blackboard{
		ProjectSlug:      slug,
		Title:            title,
		Mode:             ModeDrafting,
		RawMaterials:     strings.TrimSpace(rawMat),
		ProfileOverride:  profile.WritingProfile{TerminologyGlossary: map[string]string{}},
		Sections:         defaultSections(),
		ClaimGraph:       graph.ClaimGraph{UpdatedAt: nowISO()},
		ConstraintLedger: ctxeng.NewConstraintLedger(),
		ContextState:     ContextMetrics{BudgetTokens: 24000},
		UpdatedAt:        nowISO(),
	}
	ensureBlackboardDefaults(bb)
	return bb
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
