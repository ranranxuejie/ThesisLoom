package publish

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thesisloom/internal/llm"
)

type FigureAsset struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Caption     string   `json:"caption"`
	Format      string   `json:"format"` // python | svg | mermaid
	ChartType   string   `json:"chart_type,omitempty"`
	Code        string   `json:"code"`
	ImagePath   string   `json:"image_path,omitempty"`   // figures/ 下的主 PNG/SVG 文件名
	OutputFiles []string `json:"output_files,omitempty"` // 同步生成的 png/svg/pdf 文件列表
	SectionID   string   `json:"section_id"`
	CreatedAt   string   `json:"created_at"`
}

func GenerateFigure(ctx context.Context, title, description, contextText, format, sectionID, model string, llmCfg ...llm.CallRequest) (*FigureAsset, error) {
	fmtKind := strings.ToLower(strings.TrimSpace(format))
	if fmtKind != "mermaid" {
		fmtKind = "svg"
	}
	if strings.TrimSpace(title) == "" {
		title = "System Architecture"
	}
	asset := &FigureAsset{
		ID:        fmt.Sprintf("fig_%d", time.Now().UnixNano()),
		Title:     title,
		Caption:   description,
		Format:    fmtKind,
		SectionID: sectionID,
		CreatedAt: time.Now().Format("2006-01-02T15:04:05Z07:00"),
	}

	if strings.TrimSpace(model) == "" {
		asset.Code = fallbackFigure(title, fmtKind)
		return asset, nil
	}

	var req llm.CallRequest
	if len(llmCfg) > 0 {
		req = llmCfg[0]
	}
	if fmtKind == "svg" {
		req.SystemInput = "Generate a crisp, publication-grade monochrome academic SVG diagram (<svg viewBox=\"0 0 760 280\" xmlns=\"http://www.w3.org/2000/svg\">...</svg>). Use black/dark-gray strokes, clean rectangles/arrows, legible sans-serif labels, and NO external scripts. Return ONLY the <svg>...</svg> markup."
	} else {
		req.SystemInput = "Generate a valid Mermaid flowchart TD diagram summarizing the paper architecture. Return ONLY raw Mermaid code without markdown fences."
	}
	req.UserInput = fmt.Sprintf("Title: %s\nDescription: %s\nContext:\n%s", title, description, contextText)
	req.Model = model
	req.MaxCompletionTokens = 1600
	req.Timeout = 50 * time.Second
	req.Node = "figure_designer"

	if resp, err := llm.CallLLM(ctx, req); err == nil {
		code := cleanDiagramCode(resp.Content, fmtKind)
		if code != "" {
			asset.Code = code
			return asset, nil
		}
	}
	asset.Code = fallbackFigure(title, fmtKind)
	return asset, nil
}

func cleanDiagramCode(raw, fmtKind string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```svg")
	s = strings.TrimPrefix(s, "```mermaid")
	s = strings.TrimPrefix(s, "```xml")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	if fmtKind == "svg" {
		i := strings.Index(s, "<svg")
		j := strings.LastIndex(s, "</svg>")
		if i >= 0 && j > i {
			return s[i : j+6]
		}
		return ""
	}
	return s
}

func fallbackFigure(title, fmtKind string) string {
	if fmtKind == "mermaid" {
		return "flowchart LR\n    A[Input Data] --> B[Core Method]\n    B --> C[Evaluation & Metrics]\n    C --> D[Verified Findings]"
	}
	return fmt.Sprintf(`<svg viewBox="0 0 760 220" xmlns="http://www.w3.org/2000/svg">
  <rect x="16" y="16" width="728" height="188" rx="8" fill="#fafafa" stroke="#18181b" stroke-width="1.5"/>
  <text x="380" y="46" text-anchor="middle" font-family="sans-serif" font-size="14" font-weight="600" fill="#18181b">%s</text>
  <rect x="48" y="84" width="170" height="68" rx="6" fill="#ffffff" stroke="#18181b" stroke-width="1.4"/>
  <text x="133" y="122" text-anchor="middle" font-family="sans-serif" font-size="12" fill="#18181b">Input Materials</text>
  <line x1="218" y1="118" x2="285" y2="118" stroke="#18181b" stroke-width="1.5"/>
  <rect x="285" y="84" width="190" height="68" rx="6" fill="#f4f4f5" stroke="#18181b" stroke-width="1.6"/>
  <text x="380" y="122" text-anchor="middle" font-family="sans-serif" font-size="12" fill="#18181b">Proposed Pipeline</text>
  <line x1="475" y1="118" x2="542" y2="118" stroke="#18181b" stroke-width="1.5"/>
  <rect x="542" y="84" width="170" height="68" rx="6" fill="#ffffff" stroke="#18181b" stroke-width="1.4"/>
  <text x="627" y="122" text-anchor="middle" font-family="sans-serif" font-size="12" fill="#18181b">Verified Results</text>
</svg>`, escapeXML(title))
}

func escapeXML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}
