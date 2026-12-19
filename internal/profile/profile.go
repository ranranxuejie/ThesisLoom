package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thesisloom/internal/paths"
)

const StrictFidelityRule = `STRICT EXPERIMENTAL FIDELITY MANDATE:
1. NEVER invent, alter, smooth, extrapolate, or fabricate user experimental data, sample sizes, metrics, p-values, ablation numbers, or citations.
2. Only write conclusions supported by the user's provided results and verified literature. State limitations honestly if an experiment shows modest gains or mixed signals.
3. Keep all manuscript headings and prose strictly publication-grade: headings must be concise noun phrases (never full sentences or parenthetical policy disclaimers), and never leak meta-commentary or robotic lead-ins.`

type ModelRouting struct {
	LeadModel     string `json:"lead_model"`
	WorkerModel   string `json:"worker_model,omitempty"`
	ReviewerModel string `json:"reviewer_model,omitempty"`
	FastModel     string `json:"fast_model"`
	EmbedModel    string `json:"embed_model"`
	RerankModel   string `json:"rerank_model"`
}

type WritingProfile struct {
	Language            string            `json:"language"`
	TargetVenue         string            `json:"target_venue"`
	CitationStyle       string            `json:"citation_style"`
	Tone                string            `json:"tone"`
	StructurePreference string            `json:"structure_preference"`
	TerminologyGlossary map[string]string `json:"terminology_glossary"`
	ForbiddenPhrases    []string          `json:"forbidden_phrases"`
	CustomRules         []string          `json:"custom_rules"`
	ModelRouting        ModelRouting      `json:"model_routing"`
	UpdatedAt           string            `json:"updated_at"`
}

func DefaultProfile() WritingProfile {
	return WritingProfile{
		Language:            "Chinese",
		TargetVenue:         "Top-tier Academic Journal / Conference",
		CitationStyle:       "IEEE / Author-Year",
		Tone:                "Rigorous, concise, objective academic prose without AI cliches",
		StructurePreference: "Problem -> Gap -> Method -> Faithful Experimental Analysis -> Honest Limitations",
		TerminologyGlossary: map[string]string{},
		ForbiddenPhrases:    []string{"delve into", "tapestry", "in conclusion, it is worth noting", "毋庸置疑", "颠覆性革命"},
		CustomRules:         []string{},
		UpdatedAt:           time.Now().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func GlobalProfilePath() string {
	return filepath.Join(paths.WorkspaceRoot(), "writing_profile.json")
}

func LoadGlobal() WritingProfile {
	p := DefaultProfile()
	b, err := os.ReadFile(GlobalProfilePath())
	if err != nil {
		return p
	}
	var loaded WritingProfile
	if err := json.Unmarshal(b, &loaded); err != nil {
		return p
	}
	return Merge(p, loaded)
}

func SaveGlobal(p WritingProfile) error {
	if p.TerminologyGlossary == nil {
		p.TerminologyGlossary = map[string]string{}
	}
	p.UpdatedAt = time.Now().Format("2006-01-02T15:04:05Z07:00")
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(GlobalProfilePath(), b, 0o644)
}

func Merge(base, override WritingProfile) WritingProfile {
	out := base
	if out.TerminologyGlossary == nil {
		out.TerminologyGlossary = map[string]string{}
	} else {
		copied := make(map[string]string, len(base.TerminologyGlossary))
		for k, v := range base.TerminologyGlossary {
			copied[k] = v
		}
		out.TerminologyGlossary = copied
	}
	if s := strings.TrimSpace(override.Language); s != "" {
		out.Language = s
	}
	if s := strings.TrimSpace(override.TargetVenue); s != "" {
		out.TargetVenue = s
	}
	if s := strings.TrimSpace(override.CitationStyle); s != "" {
		out.CitationStyle = s
	}
	if s := strings.TrimSpace(override.Tone); s != "" {
		out.Tone = s
	}
	if s := strings.TrimSpace(override.StructurePreference); s != "" {
		out.StructurePreference = s
	}
	for k, v := range override.TerminologyGlossary {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out.TerminologyGlossary[k] = v
		}
	}
	if len(override.ForbiddenPhrases) > 0 {
		out.ForbiddenPhrases = mergeUniqueStrings(out.ForbiddenPhrases, override.ForbiddenPhrases)
	}
	if len(override.CustomRules) > 0 {
		out.CustomRules = mergeUniqueStrings(out.CustomRules, override.CustomRules)
	}
	if strings.TrimSpace(override.ModelRouting.LeadModel) != "" {
		out.ModelRouting.LeadModel = strings.TrimSpace(override.ModelRouting.LeadModel)
	}
	if strings.TrimSpace(override.ModelRouting.WorkerModel) != "" {
		out.ModelRouting.WorkerModel = strings.TrimSpace(override.ModelRouting.WorkerModel)
	}
	if strings.TrimSpace(override.ModelRouting.ReviewerModel) != "" {
		out.ModelRouting.ReviewerModel = strings.TrimSpace(override.ModelRouting.ReviewerModel)
	}
	if strings.TrimSpace(override.ModelRouting.FastModel) != "" {
		out.ModelRouting.FastModel = strings.TrimSpace(override.ModelRouting.FastModel)
	}
	if strings.TrimSpace(override.ModelRouting.EmbedModel) != "" {
		out.ModelRouting.EmbedModel = strings.TrimSpace(override.ModelRouting.EmbedModel)
	}
	if strings.TrimSpace(override.ModelRouting.RerankModel) != "" {
		out.ModelRouting.RerankModel = strings.TrimSpace(override.ModelRouting.RerankModel)
	}
	if strings.TrimSpace(override.UpdatedAt) != "" {
		out.UpdatedAt = override.UpdatedAt
	}
	return out
}

func mergeUniqueStrings(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	var res []string
	for _, list := range [][]string{a, b} {
		for _, item := range list {
			t := strings.TrimSpace(item)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			res = append(res, t)
		}
	}
	return res
}

func FormatPromptBlock(p WritingProfile) string {
	var sb strings.Builder
	sb.WriteString("### Persistent User Writing Profile\n")
	sb.WriteString(fmt.Sprintf("- Language: %s\n", p.Language))
	sb.WriteString(fmt.Sprintf("- Target Venue: %s\n", p.TargetVenue))
	sb.WriteString(fmt.Sprintf("- Citation Style: %s\n", p.CitationStyle))
	sb.WriteString(fmt.Sprintf("- Tone & Style: %s\n", p.Tone))
	sb.WriteString(fmt.Sprintf("- Structure Preference: %s\n", p.StructurePreference))
	if len(p.TerminologyGlossary) > 0 {
		sb.WriteString("- Terminology Glossary:\n")
		for k, v := range p.TerminologyGlossary {
			sb.WriteString(fmt.Sprintf("  * %s => %s\n", k, v))
		}
	}
	if len(p.ForbiddenPhrases) > 0 {
		sb.WriteString("- Avoid Phrases: " + strings.Join(p.ForbiddenPhrases, "; ") + "\n")
	}
	if len(p.CustomRules) > 0 {
		sb.WriteString("- Persistent User Rules:\n")
		for _, r := range p.CustomRules {
			sb.WriteString("  * " + r + "\n")
		}
	}
	sb.WriteString("\n" + StrictFidelityRule + "\n")
	return sb.String()
}
