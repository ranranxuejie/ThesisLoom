package review

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"thesisloom/internal/appcfg"
	"thesisloom/internal/llm"
	"thesisloom/internal/research"
)

// OrderedSection 是传递给审稿面板的有序章节视图，保证宏叙事顺序并暴露空章。
type OrderedSection struct {
	ID      string
	Title   string
	Order   int
	Content string
}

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
	Persona     string          `json:"persona"`
	Score       float64         `json:"score"`
	Summary     string          `json:"summary"`
	Strengths   []string        `json:"strengths"`
	Comments    []ReviewComment `json:"comments"`
	ParseFailed bool            `json:"parse_failed,omitempty"`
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
		Name:   "Method & Mathematical Soundness Reviewer",
		Prompt: "Audit method formulation, mathematical rigor (matrix invertibility, gradient flow, boundary conditions, complexity claims), and whether every claimed module matches its equations and ablation role. Flag missing/empty sections as major blockers.",
	},
	{
		Key:    "R2",
		Name:   "Claim-Data Fidelity & Directional-Logic Auditor",
		Prompt: "Strictly cross-check every numerical claim, directional comparison (faster/slower/higher/lower), and percentage-vs-percentage-point unit in the manuscript against Raw User Results and <Experiment_FactSheet_Audit>. Flag any directional inversion, unsupported overclaim, or claim contradicting the ablation table. NEVER demand new experiments or invent numbers.",
	},
	{
		Key:    "R3",
		Name:   "Experimental Fairness, Statistics & External Validity Reviewer",
		Prompt: "Audit baseline comparison fairness (window sizes, footnotes, hyperparameter protocols across sections), statistical significance (mean±std overlaps without p-values, PA-F1 vs VUS-PR framing), small-sample external validity limits, and training-vs-inference cost symmetry. Place any optional follow-up experiment ideas strictly as non-blocking advice.",
	},
	{
		Key:    "R4",
		Name:   "Academic Narrative, Citations & Submission Readiness Editor",
		Prompt: "Evaluate macro narrative flow across ordered sections, Abstract/Conclusion alignment with body evidence, citation coverage against Verified Literature, figure/equation completeness, and venue formatting compliance.",
	},
}

func reviewTokenBudget() int {
	n := appcfg.Load().MaxOutputTokens
	if n < 8192 {
		return 8192
	}
	if n > 16384 {
		return 16384
	}
	return n
}

func reviewTimeout() time.Duration {
	sec := appcfg.Load().RequestTimeout
	if sec < 120 {
		sec = 120
	}
	if sec > 300 {
		sec = 300
	}
	return time.Duration(sec) * time.Second
}

// planDynamicReviewers 由审稿主席模型结合当前论文阶段（初稿/大修/终稿润色）与学科领域，
// 动态规划 2–4 位专职审稿子智能体，避免写死固定角色或在初稿期浪费精力抠错别字/微格式。
func planDynamicReviewers(
	ctx context.Context,
	manuscript, cardDigest, profileBlock, model string,
	baseCfg llm.CallRequest,
) []personaSpec {
	sys := `You are the Area Chair planning a tailored multi-agent peer-review panel for this manuscript.
Analyze the manuscript's CURRENT LIFECYCLE STAGE (early drafting / major revision / final polish) and RESEARCH DOMAIN.
Design 2 to 4 specialized reviewer personas in strict JSON:
{"stage": "drafting|revision|polish", "domain": "...", "reviewers": [{"key": "R1", "name": "Specific Domain/Stage Role Name", "prompt": "Detailed review focus and explicit boundaries"}]}

CRITICAL STAGE RULES:
- If the manuscript is in EARLY / DRAFTING stage (incomplete sections, placeholders, or drafting mode):
  * STRICTLY FORBID micro-formatting, typo, punctuation, or minor wording nitpicks (major structural changes will invalidate them anyway!).
  * Focus reviewers on: (1) Domain-specific Method & Mathematical Soundness, (2) Experimental Rigor & Claim-Data Fidelity, (3) Overall Story, Contribution Framing & Structure.
- If in REVISION stage: focus on domain technical depth, evidence grounding, literature positioning, and resolving major structural/logical gaps.
- If in POLISH / CAMERA-READY stage: focus on academic prose elegance, notation/symbol consistency, cross-references, and citation formatting.
- NEVER instruct reviewers to block a paper by demanding brand-new experiments; optional experiments must stay non-blocking.`

	usr := fmt.Sprintf("Profile & Mode Context:\n%s\n\nManuscript Excerpt:\n%s\n\nLiterature Count/Digest:\n%s",
		truncateText(profileBlock, 2000), truncateText(manuscript, 12000), truncateText(cardDigest, 2000))

	req := baseCfg
	req.SystemInput = sys
	req.UserInput = usr
	req.Model = model
	req.MaxCompletionTokens = reviewTokenBudget()
	req.Timeout = reviewTimeout()
	req.Node = "review_chair_planner"

	resp, err := llm.CallLLM(ctx, req)
	if err == nil {
		raw := extractJSONObj(resp.Content)
		var parsed struct {
			Reviewers []struct {
				Key    string `json:"key"`
				Name   string `json:"name"`
				Prompt string `json:"prompt"`
			} `json:"reviewers"`
		}
		if json.Unmarshal([]byte(raw), &parsed) == nil && len(parsed.Reviewers) >= 2 {
			out := make([]personaSpec, 0, len(parsed.Reviewers))
			for i, r := range parsed.Reviewers {
				if strings.TrimSpace(r.Name) == "" {
					continue
				}
				k := strings.TrimSpace(r.Key)
				if k == "" {
					k = fmt.Sprintf("R%d", i+1)
				}
				out = append(out, personaSpec{Key: k, Name: strings.TrimSpace(r.Name), Prompt: strings.TrimSpace(r.Prompt)})
				if len(out) >= 4 {
					break
				}
			}
			if len(out) >= 2 {
				return out
			}
		}
	}
	return reviewPersonas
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
	keys := make([]string, 0, len(sections))
	for k := range sections {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make([]OrderedSection, 0, len(keys))
	for i, k := range keys {
		ordered = append(ordered, OrderedSection{ID: k, Title: k, Order: i + 1, Content: sections[k]})
	}
	return RunPeerReviewPanelOrdered(ctx, roundNum, "", ordered, rawResults, "", "", cards, profileBlock, model, llmCfg...)
}

// RunPeerReviewPanelOrdered 按严格章节顺序执行多视角盲审，保留论文标题、空章标记与自动审计事实表。
func RunPeerReviewPanelOrdered(
	ctx context.Context,
	roundNum int,
	paperTitle string,
	sections []OrderedSection,
	rawResults string,
	factSheetBlock string,
	gateBlock string,
	cards []research.PaperCard,
	profileBlock string,
	model string,
	llmCfg ...llm.CallRequest,
) (*ReviewRound, error) {
	var baseCfg llm.CallRequest
	if len(llmCfg) > 0 {
		baseCfg = llmCfg[0]
	}
	manuscript := buildOrderedManuscriptDigest(paperTitle, sections)
	cardDigest := buildCardDigest(cards)

	// 动态规划贴合当前阶段与领域的审稿人阵容
	personas := planDynamicReviewers(ctx, manuscript, cardDigest, profileBlock, model, baseCfg)

	reports := make([]ReviewerReport, len(personas))
	var wg sync.WaitGroup
	for i, sp := range personas {
		wg.Add(1)
		go func(idx int, spec personaSpec) {
			defer wg.Done()
			reports[idx] = runSingleReviewer(ctx, spec, manuscript, rawResults, factSheetBlock, gateBlock, cardDigest, profileBlock, model, baseCfg)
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
	manuscript, rawResults, factSheetBlock, gateBlock, cardDigest, profileBlock, model string,
	baseCfg llm.CallRequest,
) ReviewerReport {
	rep := ReviewerReport{Persona: spec.Name, Score: 7.5}
	sys := fmt.Sprintf("%s\n\nRole: %s\n%s\nOutput STRICT JSON ONLY (no preamble, no markdown fences, keep comments concise and high-impact, max 8 comments): {\"score\": number, \"summary\": string, \"strengths\": [string], \"comments\": [{\"id\": string, \"severity\": \"major|minor|suggestion\", \"section_id\": string, \"quote\": string, \"issue\": string, \"actionable_fix\": string}]}",
		profileBlock, spec.Name, spec.Prompt)
	var usrBuf strings.Builder
	if strings.TrimSpace(factSheetBlock) != "" {
		usrBuf.WriteString(factSheetBlock + "\n\n")
	}
	if strings.TrimSpace(gateBlock) != "" {
		usrBuf.WriteString(gateBlock + "\n\n")
	}
	usrBuf.WriteString(fmt.Sprintf("Raw User Results (IMMUTABLE GROUND TRUTH):\n%s\n\nVerified Literature:\n%s\n\nManuscript (Ordered):\n%s",
		truncateText(rawResults, 48000), truncateText(cardDigest, 16000), truncateText(manuscript, 64000)))

	req := baseCfg
	req.SystemInput = sys
	req.UserInput = usrBuf.String()
	req.Model = model
	req.MaxCompletionTokens = reviewTokenBudget()
	req.Timeout = reviewTimeout()
	req.Node = "peer_review_" + spec.Key

	for attempt := 0; attempt < 2; attempt++ {
		if attempt == 1 {
			req.SystemInput += "\nIMPORTANT: Your previous output was not valid JSON. Return ONLY a compact valid JSON object matching the exact schema, in Chinese if the manuscript is Chinese."
			req.MaxCompletionTokens = reviewTokenBudget()
		}
		resp, err := llm.CallLLM(ctx, req)
		if err != nil {
			rep.ParseFailed = true
			rep.Summary = "审稿人调用失败：" + err.Error()
			return rep
		}
		var parsed struct {
			Score     float64         `json:"score"`
			Summary   string          `json:"summary"`
			Strengths []string        `json:"strengths"`
			Comments  []ReviewComment `json:"comments"`
		}
		if json.Unmarshal([]byte(extractJSONObj(resp.Content)), &parsed) == nil && strings.TrimSpace(parsed.Summary) != "" {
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
			rep.ParseFailed = false
			return rep
		}
	}
	// 绝不把推理模型的未解析英文思维链裸露到前端 Summary
	rep.ParseFailed = true
	rep.Summary = "该审稿人未能输出符合格式的结构化 JSON（可能是推理 token 占满输出预算），请提高设置中的 max_output_tokens 后重新发起审稿。"
	return rep
}

func synthesizePanel(ctx context.Context, reports []ReviewerReport, model string, baseCfg llm.CallRequest) (string, []string, string) {
	b, _ := json.Marshal(reports)
	req := baseCfg
	req.SystemInput = "You are the Area Chair summarizing the peer reviews. Never demand new experiments as a blocker; place any optional follow-up experiment ideas solely inside `optional_experiment_advice` (non-blocking). Return STRICT JSON ONLY: {\"meta_summary\": string, \"optional_experiment_advice\": [string], \"rebuttal_letter\": string}."
	req.UserInput = "Reviewer Reports:\n" + string(b)
	req.Model = model
	req.MaxCompletionTokens = reviewTokenBudget()
	req.Timeout = reviewTimeout()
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
	return strings.Join(parts, "\n"), []string{}, "（审稿综合汇总解析失败，请查看上方各审稿人意见或重新运行本轮审稿。）"
}

func buildOrderedManuscriptDigest(paperTitle string, sections []OrderedSection) string {
	sorted := append([]OrderedSection(nil), sections...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })
	var sb strings.Builder
	if strings.TrimSpace(paperTitle) != "" {
		sb.WriteString("# " + strings.TrimSpace(paperTitle) + "\n")
	}
	for _, s := range sorted {
		body := strings.TrimSpace(s.Content)
		if body == "" {
			body = "[EMPTY SECTION — 0 CHARS — MISSING CONTENT]"
		}
		sb.WriteString(fmt.Sprintf("\n## [%s] %s\n%s\n", s.ID, s.Title, body))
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
	t := strings.TrimSpace(s)
	if endThink := strings.Index(t, "</think>"); endThink >= 0 {
		t = strings.TrimSpace(t[endThink+len("</think>"):])
	}
	i := strings.Index(t, "{")
	j := strings.LastIndex(t, "}")
	if i >= 0 && j > i {
		return t[i : j+1]
	}
	return t
}

func truncateText(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}
