package review

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/llm"
	"thesisloom/internal/research"
)

type ReviewComment struct {
	ID            string `json:"id"`
	Reviewer      string `json:"reviewer"`
	Severity      string `json:"severity"` // major | minor | suggestion
	SectionID     string `json:"section_id"`
	Quote         string `json:"quote"`
	Issue         string `json:"issue"`
	ActionableFix string `json:"actionable_fix"`
}

type ReviewerReport struct {
	Persona   string          `json:"persona"`
	Score     float64         `json:"score"`
	Summary   string          `json:"summary"`
	Strengths []string        `json:"strengths"`
	Comments  []ReviewComment `json:"comments"`
}

type ReviewRound struct {
	Round                    int              `json:"round"`
	Timestamp                string           `json:"timestamp"`
	Reports                  []ReviewerReport `json:"reports"`
	MetaSummary              string           `json:"meta_summary"`
	OptionalExperimentAdvice []string         `json:"optional_experiment_advice"`
	RebuttalLetter           string           `json:"rebuttal_letter"`
}

type personaSpec struct {
	Key    string
	Name   string
	Prompt string
}

var reviewPersonas = []personaSpec{
	{
		Key:    "R1",
		Name:   "Academic Writing & Framing Editor",
		Prompt: "Evaluate clarity, narrative flow, section coherence, terminology consistency, and academic prose quality. Do NOT ask for new experiments or criticize baseline novelty.",
	},
	{
		Key:    "R2",
		Name:   "Claim-Data Fidelity Reviewer",
		Prompt: "Strictly audit whether claims match the user's provided raw experimental numbers without exaggeration or fabricated numbers. Check internal logical consistency and honest limitations. NEVER demand additional experiments or invent data.",
	},
	{
		Key:    "R3",
		Name:   "Literature & Submission Readiness Reviewer",
		Prompt: "Check citation coverage, positioning relative to verified PaperCards, formatting completeness, and actionable textual improvements for submission readiness. Do not reject for lacking disruptive novelty; if any follow-up experiment would materially strengthen submission, note it strictly as non-blocking optional advice.",
	},
}

func RunPeerReviewPanel(
	ctx context.Context,
	roundNum int,
	sections map[string]string,
	rawResults string,
	cards []research.PaperCard,
	profileBlock string,
	model string,
	llmCfg ...llm.CallRequest,
) (*ReviewRound, error) {
	var baseCfg llm.CallRequest
	if len(llmCfg) > 0 {
		baseCfg = llmCfg[0]
	}
	manuscript := buildManuscriptDigest(sections)
	cardDigest := buildCardDigest(cards)

	reports := make([]ReviewerReport, len(reviewPersonas))
	var wg sync.WaitGroup
	for i, sp := range reviewPersonas {
		wg.Add(1)
		go func(idx int, spec personaSpec) {
			defer wg.Done()
			reports[idx] = runSingleReviewer(ctx, spec, manuscript, rawResults, cardDigest, profileBlock, model, baseCfg)
		}(i, sp)
	}
	wg.Wait()

	meta, advice, rebuttal := synthesizePanel(ctx, reports, model, baseCfg)
	return &ReviewRound{
		Round:                    roundNum,
		Timestamp:                time.Now().Format("2006-01-02T15:04:05Z07:00"),
		Reports:                  reports,
		MetaSummary:              meta,
		OptionalExperimentAdvice: advice,
		RebuttalLetter:           rebuttal,
	}, nil
}

func runSingleReviewer(
	ctx context.Context,
	spec personaSpec,
	manuscript, rawResults, cardDigest, profileBlock, model string,
	baseCfg llm.CallRequest,
) ReviewerReport {
	rep := ReviewerReport{Persona: spec.Name, Score: 7.5}
	sys := fmt.Sprintf("%s\n\nRole: %s\n%s\nReturn strict JSON: {\"score\": number, \"summary\": string, \"strengths\": [string], \"comments\": [{\"id\": string, \"severity\": \"major|minor|suggestion\", \"section_id\": string, \"quote\": string, \"issue\": string, \"actionable_fix\": string}]}",
		profileBlock, spec.Name, spec.Prompt)
	usr := fmt.Sprintf("Raw User Results (IMMUTABLE GROUND TRUTH):\n%s\n\nVerified Literature:\n%s\n\nManuscript:\n%s",
		truncateText(rawResults, 3500), truncateText(cardDigest, 2500), truncateText(manuscript, 12000))

	req := baseCfg
	req.SystemInput = sys
	req.UserInput = usr
	req.Model = model
	req.MaxCompletionTokens = 1800
	req.Timeout = 75 * time.Second
	req.Node = "peer_review_" + spec.Key

	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		rep.Summary = "Fallback heuristic review: " + err.Error()
		return rep
	}
	var parsed struct {
		Score     float64         `json:"score"`
		Summary   string          `json:"summary"`
		Strengths []string        `json:"strengths"`
		Comments  []ReviewComment `json:"comments"`
	}
	if json.Unmarshal([]byte(extractJSONObj(resp.Content)), &parsed) == nil && parsed.Summary != "" {
		if parsed.Score > 0 {
			rep.Score = parsed.Score
		}
		rep.Summary = parsed.Summary
		rep.Strengths = parsed.Strengths
		for i := range parsed.Comments {
			parsed.Comments[i].Reviewer = spec.Key
			if parsed.Comments[i].ID == "" {
				parsed.Comments[i].ID = fmt.Sprintf("%s_%d", spec.Key, i+1)
			}
		}
		rep.Comments = parsed.Comments
		return rep
	}
	rep.Summary = strings.TrimSpace(resp.Content)
	return rep
}

func synthesizePanel(ctx context.Context, reports []ReviewerReport, model string, baseCfg llm.CallRequest) (string, []string, string) {
	b, _ := json.Marshal(reports)
	req := baseCfg
	req.SystemInput = "You are the Area Chair summarizing 3 peer reviews. Never demand new experiments as a blocker; place any optional follow-up experiment ideas solely inside `optional_experiment_advice` (non-blocking). Return strict JSON: {\"meta_summary\": string, \"optional_experiment_advice\": [string], \"rebuttal_letter\": string}."
	req.UserInput = "Reviewer Reports:\n" + string(b)
	req.Model = model
	req.MaxCompletionTokens = 1500
	req.Timeout = 60 * time.Second
	req.Node = "peer_review_meta"

	if resp, err := llm.CallLLM(ctx, req); err == nil {
		var parsed struct {
			MetaSummary              string   `json:"meta_summary"`
			OptionalExperimentAdvice []string `json:"optional_experiment_advice"`
			RebuttalLetter           string   `json:"rebuttal_letter"`
		}
		if json.Unmarshal([]byte(extractJSONObj(resp.Content)), &parsed) == nil && parsed.MetaSummary != "" {
			return parsed.MetaSummary, parsed.OptionalExperimentAdvice, parsed.RebuttalLetter
		}
	}
	var parts []string
	for _, r := range reports {
		parts = append(parts, fmt.Sprintf("- %s (%.1f/10): %s", r.Persona, r.Score, r.Summary))
	}
	return strings.Join(parts, "\n"), []string{"Optional: evaluate across one additional seed or public benchmark if targeting a stricter venue."}, "Thank you to all reviewers for the constructive feedback."
}

func buildManuscriptDigest(sections map[string]string) string {
	var sb strings.Builder
	for id, txt := range sections {
		sb.WriteString(fmt.Sprintf("\n## [%s]\n%s\n", id, txt))
	}
	return sb.String()
}

func buildCardDigest(cards []research.PaperCard) string {
	var sb strings.Builder
	for _, c := range cards {
		sb.WriteString(fmt.Sprintf("- [%s] %s (%d): %s\n", c.CiteKey, c.Title, c.Year, c.KeyFindings))
	}
	return sb.String()
}

func extractJSONObj(s string) string {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i >= 0 && j > i {
		return s[i : j+1]
	}
	return s
}

func truncateText(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}
