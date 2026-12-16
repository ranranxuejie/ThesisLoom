package workflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"thesisloom/internal/paths"
	"thesisloom/internal/prompts"
	"thesisloom/internal/search"
	"thesisloom/internal/state"
)

func isEmptyTopic(topic string) bool {
	tl := strings.ToLower(strings.TrimSpace(topic))
	return tl == "" || tl == "auto_title_pending" || tl == "未提供" || tl == "none" || tl == "n/a" || tl == "null"
}

func NodeTitleBuilder(ctx context.Context, st *state.PaperWriterState) error {
	if !isEmptyTopic(st.Topic) {
		return nil
	}
	rg := strings.TrimSpace(st.ResearchGaps)
	if rg == "" {
		rg = "暂无"
	}
	prompt := prompts.Render("title_builder", map[string]string{
		"topic":             "未提供",
		"language":          st.Language,
		"user_requirements": st.UserRequirements,
		"existing_sections": st.ExistingSections,
		"existing_material": st.ExistingMaterial,
		"research_gaps":     rg,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_title_builder", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_title_builder")

	cand := ""
	if d := coerceDictOrNil(resp); d != nil {
		for _, k := range []string{"title", "topic", "paper_title"} {
			if t := strings.TrimSpace(asString(d[k], "")); t != "" {
				cand = t
				break
			}
		}
	}
	if cand == "" {
		cand = strings.TrimSpace(resp)
	}
	cand = strings.ReplaceAll(cand, "\n", " ")
	cand = hashHeadingRe.ReplaceAllString(cand, "")
	cand = titleTagPrefixRe.ReplaceAllString(cand, "")
	cand = strings.Trim(cand, " \t\r\n\"'“”‘’")
	if cand != "" {
		st.Topic = cand
		persistTopicToInputsJSON(cand)
		saveLLMCallCheckpoint(st, "node_title_builder")
	}
	return nil
}

func NodeSearchQueryBuilder(ctx context.Context, st *state.PaperWriterState) error {
	topicStr := strings.TrimSpace(st.Topic)
	if topicStr == "" {
		topicStr = "未提供"
	}
	rg := strings.TrimSpace(st.ResearchGaps)
	if rg == "" {
		rg = "暂无"
	}
	prompt := prompts.Render("paper_search_query_builder", map[string]string{
		"topic":             topicStr,
		"language":          st.Language,
		"user_requirements": st.UserRequirements,
		"existing_sections": st.ExistingSections,
		"existing_material": st.ExistingMaterial,
		"research_gaps":     rg,
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_search_query_builder", false)
	if err != nil {
		return err
	}
	outPath := paths.ProjectPath("completed_history", "query_builder_last_output.txt")
	_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
	_ = os.WriteFile(outPath, []byte(resp), 0o644)

	rawList := coerceListOrNil(resp)
	var filtered []string
	for _, it := range rawList {
		if s, ok := it.(string); ok && isGoodQuery(s) {
			filtered = append(filtered, s)
		}
	}
	filtered = dedupeQueries(filtered)
	if len(filtered) > 8 {
		filtered = filtered[:8]
	}
	if len(filtered) == 0 {
		return errors.New("SEARCH_QUERY_BUILDER_EMPTY")
	}
	st.SearchQueries = filtered
	return nil
}

func NodeSearchPaper(ctx context.Context, st *state.PaperWriterState) error {
	topicHint := strings.TrimSpace(st.Topic)
	if topicHint == "" {
		topicHint = "(题目缺省，请根据材料自动识别主题)"
	}
	if len(st.SearchQueries) == 0 {
		if err := NodeSearchQueryBuilder(ctx, st); err != nil {
			return err
		}
	}
	queries := append([]string{}, st.SearchQueries...)
	if len(queries) == 0 {
		queries = []string{topicHint}
	}
	limit := st.PaperSearchLimit
	if limit < 1 {
		limit = 20
	}
	papers := RunAgenticPaperSearch(ctx, st, queries, limit)
	if len(papers) == 0 {
		papers = search.FetchOpenAlexPapersByQueries(ctx, queries, limit, st.OpenAlexAPIKey)
	}
	_ = os.MkdirAll(filepath.Dir(st.RelatedWorksPath), 0o755)
	if len(papers) == 0 {
		fb := "# Related Works\n\n未检索到可用文献，请手动补充。"
		_ = os.WriteFile(st.RelatedWorksPath, []byte(fb), 0o644)
		st.RelatedWorksSummary = fb
		return nil
	}
	rwMD := search.FormatRelatedWorksMarkdown(papers)
	_ = os.WriteFile(st.RelatedWorksPath, []byte(rwMD), 0o644)
	st.RelatedWorksSummary = rwMD
	EnsureProjectRAG(st, papers, false)
	return nil
}

func NodeResearchGaps(ctx context.Context, st *state.PaperWriterState) error {
	rw := st.RelatedWorksSummary
	if rw == "" {
		rw = state.ReadTextIfExists(st.RelatedWorksPath)
	}
	if rw == "" {
		rw = "暂无相关文献列表"
	}
	topicHint := strings.TrimSpace(st.Topic)
	if topicHint == "" {
		topicHint = "(题目缺省，请先给出可投稿标题并据此分析)"
	}
	prompt := prompts.Render("research_gap_analyst", map[string]string{
		"topic":               topicHint,
		"language":            st.Language,
		"user_requirements":   st.UserRequirements,
		"related_works":       rw,
		"references_material": "该输入通道已停用，请仅基于 related_works 与用户要求输出",
	})
	resp, err := CallLLMSafe(ctx, prompt, st.Model, "node_research_gaps", false)
	if err != nil {
		return err
	}
	saveLLMCallCheckpoint(st, "node_research_gaps")
	gapMD := strings.TrimSpace(resp)
	if gapMD == "" {
		gapMD = "# Research Gaps and Contributions\n\n未生成结果，请手动补充。"
	}
	_ = os.MkdirAll(filepath.Dir(st.ResearchGapOutputPath), 0o755)
	_ = os.WriteFile(st.ResearchGapOutputPath, []byte(gapMD), 0o644)
	st.ResearchGaps = gapMD
	return nil
}
