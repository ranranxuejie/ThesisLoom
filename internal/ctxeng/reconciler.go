package ctxeng

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"regexp"
	"sort"
	"strings"
)

type CancellationToken struct {
	ctx            context.Context
	cancelled      bool
	reason         string
	watchedPaths   []string
	baselineHashes map[string]string
}

func NewCancellationToken(ctx context.Context, watchedPaths []string) *CancellationToken {
	if ctx == nil {
		ctx = context.Background()
	}
	ct := &CancellationToken{
		ctx:            ctx,
		baselineHashes: make(map[string]string),
	}
	for _, p := range watchedPaths {
		if t := strings.TrimSpace(p); t != "" {
			ct.watchedPaths = append(ct.watchedPaths, t)
			ct.baselineHashes[t] = fileSHA256(t)
		}
	}
	return ct
}

func fileSHA256(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (c *CancellationToken) Cancel(reason string) {
	c.cancelled = true
	c.reason = reason
}

func (c *CancellationToken) IsCancelled() bool {
	if c.cancelled {
		return true
	}
	if c.ctx != nil && c.ctx.Err() != nil {
		c.reason = "context_done"
		return true
	}
	return false
}

func (c *CancellationToken) DetectRequirementChange() []string {
	var changed []string
	for _, p := range c.watchedPaths {
		if fileSHA256(p) != c.baselineHashes[p] {
			changed = append(changed, p)
		}
	}
	return changed
}

func (c *CancellationToken) AcknowledgeChanges() {
	for _, p := range c.watchedPaths {
		c.baselineHashes[p] = fileSHA256(p)
	}
}

type ReconciliationPlan struct {
	DeltaType       string   `json:"delta_type"`
	AffectedSubIDs  []string `json:"affected_sub_ids"`
	PreservedSubIDs []string `json:"preserved_sub_ids"`
	NewConstraints  []string `json:"new_constraints"`
	Reason          string   `json:"reason"`
}

var (
	subExplicitRe   = regexp.MustCompile(`(?i)(?:###\s*SUB\s+|section\s+|sub\s+|小节\s*)(\d+\.\d+)`)
	subPlainRe      = regexp.MustCompile(`\b(\d+\.\d+)\b`)
	globalHeadingRe = regexp.MustCompile(`(?im)^###\s*GLOBAL\s*$`)
	structuralKWs   = []string{
		"重构", "重写整章", "新增章节", "删除章节", "调整大纲", "更换方法", "更换模型",
		"restructure", "refactor", "rewrite chapter", "add section", "remove section", "change method",
	}
)

func ClassifyDelta(oldText, newText string, completedSubIDs []string, outline []map[string]any) ReconciliationPlan {
	oldClean := strings.TrimSpace(oldText)
	newClean := strings.TrimSpace(newText)
	if oldClean == newClean {
		return ReconciliationPlan{
			DeltaType:       "none",
			AffectedSubIDs:  []string{},
			PreservedSubIDs: append([]string{}, completedSubIDs...),
			NewConstraints:  []string{},
			Reason:          "No requirement change detected.",
		}
	}
	oldLines := make(map[string]bool)
	for _, ln := range strings.Split(strings.ReplaceAll(oldClean, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			oldLines[t] = true
		}
	}
	var addedLines []string
	for _, ln := range strings.Split(strings.ReplaceAll(newClean, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(ln); t != "" && !oldLines[t] {
			addedLines = append(addedLines, t)
		}
	}
	deltaBlob := newClean
	if len(addedLines) > 0 {
		deltaBlob = strings.Join(addedLines, "\n")
	}

	completedSet := make(map[string]bool, len(completedSubIDs))
	for _, s := range completedSubIDs {
		completedSet[s] = true
	}
	explicit := make(map[string]bool)
	for _, m := range subExplicitRe.FindAllStringSubmatch(deltaBlob, -1) {
		explicit[m[1]] = true
	}
	for _, m := range subPlainRe.FindAllStringSubmatch(deltaBlob, -1) {
		if completedSet[m[1]] {
			explicit[m[1]] = true
		}
	}
	lowerDelta := strings.ToLower(deltaBlob)
	for _, major := range outline {
		mTitle := strings.ToLower(strings.TrimSpace(asString(major["major_title"], "")))
		if len(mTitle) >= 4 && strings.Contains(lowerDelta, mTitle) {
			if subs, ok := major["sub_sections"].([]any); ok {
				for _, rawSub := range subs {
					if sm, ok2 := rawSub.(map[string]any); ok2 {
						if sid := strings.TrimSpace(asString(sm["sub_chapter_id"], "")); sid != "" {
							explicit[sid] = true
						}
					}
				}
			}
		}
	}

	hasGlobal := globalHeadingRe.MatchString(deltaBlob)
	isStructural := false
	for _, kw := range structuralKWs {
		if strings.Contains(lowerDelta, kw) {
			isStructural = true
			break
		}
	}
	return buildReconcilePlan(completedSubIDs, completedSet, explicit, addedLines, hasGlobal, isStructural)
}

func buildReconcilePlan(
	completedSubIDs []string,
	completedSet, explicit map[string]bool,
	addedLines []string,
	hasGlobal, isStructural bool,
) ReconciliationPlan {
	var affected []string
	var deltaType, reason string
	if len(explicit) > 0 && !hasGlobal && !isStructural {
		for _, s := range completedSubIDs {
			if explicit[s] {
				affected = append(affected, s)
			}
		}
		if len(affected) == 0 {
			for k := range explicit {
				affected = append(affected, k)
			}
		}
		deltaType = "local_tweak"
		reason = "Localized revision targeting specific subsections; preserving all other completed checkpoints."
	} else if len(explicit) > 0 && isStructural {
		for k := range explicit {
			affected = append(affected, k)
		}
		deltaType = "section_refactor"
		reason = "Structural refactor targeting specific subsections; downstream sections preserved unless dependent."
	} else {
		affected = append(affected, completedSubIDs...)
		if hasGlobal || !isStructural {
			deltaType = "global_constraint_change"
		} else {
			deltaType = "section_refactor"
		}
		reason = "Global requirement or constraint update affecting all completed sections."
	}
	sort.Strings(affected)
	affSet := make(map[string]bool, len(affected))
	for _, s := range affected {
		affSet[s] = true
	}
	preserved := []string{}
	for _, s := range completedSubIDs {
		if !affSet[s] {
			preserved = append(preserved, s)
		}
	}
	if len(addedLines) > 10 {
		addedLines = addedLines[:10]
	}
	if addedLines == nil {
		addedLines = []string{}
	}
	return ReconciliationPlan{
		DeltaType: deltaType, AffectedSubIDs: nonNilStr(affected),
		PreservedSubIDs: preserved, NewConstraints: addedLines, Reason: reason,
	}
}

func nonNilStr(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
