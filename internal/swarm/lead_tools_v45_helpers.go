package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"thesisloom/internal/events"
	"thesisloom/internal/llm"
	"thesisloom/internal/publish"
	"thesisloom/internal/pyexec"
)

// ExecuteAndRegisterPythonFigure runs Python plotting code, registers the FigureAsset
// on the blackboard, and optionally embeds the Markdown image into target section.
func (m *Manager) ExecuteAndRegisterPythonFigure(
	ctx context.Context,
	slug, figID, title, caption, secID, chartType, code string,
	autoEmbed bool,
) (publish.FigureAsset, pyexec.RunResult, error) {
	stem := pyexec.SafeFigureStem(figID)
	res := pyexec.RunFigureScript(ctx, projectDirOf(slug), stem, code, 60*time.Second)
	if !res.OK {
		msg := strings.TrimSpace(res.Stderr)
		if msg == "" {
			msg = fmt.Sprintf("python exited with code %d", res.ExitCode)
		}
		return publish.FigureAsset{}, res, fmt.Errorf("figure script failed: %s", msg)
	}
	if strings.TrimSpace(res.PrimaryImage) == "" {
		return publish.FigureAsset{}, res, fmt.Errorf("script ran cleanly but produced no PNG/SVG file at OUT_STEM=%s", stem)
	}
	imgURL := fmt.Sprintf("/api/v4/figures/file?project=%s&name=%s", url.QueryEscape(slug), url.QueryEscape(res.PrimaryImage))
	fig := publish.FigureAsset{
		ID:          stem,
		Title:       title,
		SectionID:   secID,
		Format:      "python",
		ChartType:   chartType,
		Code:        code,
		Caption:     caption,
		ImagePath:   imgURL,
		OutputFiles: res.OutputFiles,
		CreatedAt:   nowISO(),
	}
	_, _ = m.WithBlackboard(slug, func(bb *Blackboard) error {
		replaced := false
		for i := range bb.Figures {
			if bb.Figures[i].ID == fig.ID || strings.EqualFold(bb.Figures[i].Title, fig.Title) {
				bb.Figures[i] = fig
				replaced = true
				break
			}
		}
		if !replaced {
			bb.Figures = append(bb.Figures, fig)
		}
		if autoEmbed && secID != "" {
			embedMarkdownFigureIntoSection(bb, secID, figID, fig.Caption, imgURL)
		}
		return nil
	})
	if bb, e := LoadBlackboard(slug); e == nil && bb != nil {
		m.publishDocument(slug, bb)
	}
	m.Events.Publish(events.Event{
		Project: slug, Type: "figure_generated", Agent: "FigureDesigner",
		Message: fmt.Sprintf("Python 科研图已生成：%s（%s）", fig.Title, res.PrimaryImage),
		Data:    map[string]any{"figure": fig},
	})
	return fig, res, nil
}

func embedMarkdownFigureIntoSection(bb *Blackboard, secID, figID, caption, imgURL string) {
	capText := strings.TrimSpace(caption)
	if capText == "" {
		capText = figID
	}
	mdImg := fmt.Sprintf("![%s](%s)", strings.ReplaceAll(capText, "\n", " "), imgURL)
	placeholderRe := regexp.MustCompile(`(?m)^> \*\*\[图片占位符 · ` + regexp.QuoteMeta(figID) + `\][\s\S]*?(?:\n\n|$)`)
	for i := range bb.Sections {
		if bb.Sections[i].ID == secID || strings.EqualFold(bb.Sections[i].Title, secID) {
			content := bb.Sections[i].Content
			if strings.Contains(content, imgURL) {
				return
			}
			if placeholderRe.MatchString(content) {
				content = placeholderRe.ReplaceAllString(content, mdImg+"\n\n")
			} else {
				content = strings.TrimSpace(content) + "\n\n" + mdImg + "\n"
			}
			bb.Sections[i].Content = content
			bb.Sections[i].WordCount = len([]rune(content))
			return
		}
	}
}

func (m *Manager) execUpdatePaperMetadata(slug string, args map[string]any) string {
	raw, err := json.Marshal(args)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
	}
	var patch publish.PaperMetadata
	if err := json.Unmarshal(raw, &patch); err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
	}
	var saved publish.PaperMetadata
	_, err = m.WithBlackboard(slug, func(bb *Blackboard) error {
		mergePaperMetadata(&bb.Metadata, patch)
		saved = bb.Metadata
		return nil
	})
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error())
	}
	m.Events.Publish(events.Event{Project: slug, Type: "metadata_updated", Agent: "LeadArchitect", Message: "已更新论文作者、基金与出版声明元数据"})
	out, _ := json.Marshal(map[string]any{"ok": true, "metadata": saved})
	return string(out)
}

func mergePaperMetadata(dst *publish.PaperMetadata, src publish.PaperMetadata) {
	if strings.TrimSpace(src.TargetVenue) != "" {
		dst.TargetVenue = strings.TrimSpace(src.TargetVenue)
	}
	if strings.TrimSpace(src.ShortTitle) != "" {
		dst.ShortTitle = strings.TrimSpace(src.ShortTitle)
	}
	if strings.TrimSpace(src.SelectedTemplateID) != "" {
		dst.SelectedTemplateID = strings.TrimSpace(src.SelectedTemplateID)
	}
	if len(src.Authors) > 0 {
		dst.Authors = src.Authors
	}
	if len(src.Affiliations) > 0 {
		dst.Affiliations = src.Affiliations
	}
	if len(src.Keywords) > 0 {
		dst.Keywords = src.Keywords
	}
	if strings.TrimSpace(src.Funding) != "" {
		dst.Funding = strings.TrimSpace(src.Funding)
	}
	if strings.TrimSpace(src.Acknowledgements) != "" {
		dst.Acknowledgements = strings.TrimSpace(src.Acknowledgements)
	}
	if strings.TrimSpace(src.AuthorContributions) != "" {
		dst.AuthorContributions = strings.TrimSpace(src.AuthorContributions)
	}
	if strings.TrimSpace(src.CompetingInterests) != "" {
		dst.CompetingInterests = strings.TrimSpace(src.CompetingInterests)
	}
	if strings.TrimSpace(src.DataAvailability) != "" {
		dst.DataAvailability = strings.TrimSpace(src.DataAvailability)
	}
	if strings.TrimSpace(src.EthicsStatement) != "" {
		dst.EthicsStatement = strings.TrimSpace(src.EthicsStatement)
	}
}

// GeneratePythonFigureWithAI lets the UI ask the LLM to write or beautify/redraw a Python figure script
// using the embedded academic-paper-figures editorial_theme, then executes and registers it.
func (m *Manager) GeneratePythonFigureWithAI(
	ctx context.Context,
	slug, figID, title, caption, secID, chartType, instruction, existingCode string,
	autoEmbed bool,
	baseReq llm.CallRequest,
	model string,
) (publish.FigureAsset, pyexec.RunResult, error) {
	bb, _ := LoadBlackboard(slug)
	rawMat := ""
	if bb != nil {
		rawMat = firstRunes(bb.RawMaterials, 4000)
	}
	sys := "You are a publication-grade scientific visualization engineer (Nature / IEEE / NeurIPS style).\n" +
		pyexec.EditorialGuidePrompt() +
		"\nOutput ONLY runnable Python 3 code (no markdown explanation outside code). Use exact numbers from the user's experimental data; never fabricate metrics."
	userPrompt := fmt.Sprintf("Figure ID: %s\nTitle: %s\nCaption: %s\nChart Type: %s\nInstruction: %s\n", figID, title, caption, chartType, instruction)
	if strings.TrimSpace(existingCode) != "" {
		userPrompt += "\nExisting code to beautify/redraw cleanly using editorial_theme:\n```python\n" + existingCode + "\n```\n"
	}
	if rawMat != "" {
		userPrompt += "\nProject experimental data excerpt:\n" + rawMat
	}
	req := baseReq
	if strings.TrimSpace(model) != "" {
		req.Model = model
	}
	req.SystemInput = sys
	req.UserInput = userPrompt
	req.MaxCompletionTokens = 4096
	req.Node = "figure_python_designer"
	resp, err := llm.CallLLM(ctx, req)
	if err != nil {
		return publish.FigureAsset{}, pyexec.RunResult{}, err
	}
	code := extractPythonCodeBlock(resp.Content)
	return m.ExecuteAndRegisterPythonFigure(ctx, slug, figID, title, caption, secID, chartType, code, autoEmbed)
}

func extractPythonCodeBlock(s string) string {
	s = strings.TrimSpace(s)
	re := regexp.MustCompile("(?s)```(?:python|py)?\\s*(.*?)\\s*```")
	if m := re.FindStringSubmatch(s); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return s
}
