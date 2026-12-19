package paths

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"thesisloom"
)

var workspaceTemplateFiles = []string{
	"inputs/inputs.json",
	"inputs/existing_material.md",
	"inputs/existing_sections.md",
	"inputs/related_works.md",
	"inputs/revision_requests.md",
	"inputs/write_requests.md",
	"inputs/research_gaps.md",
}

var fallbackTemplates = map[string]string{
	"inputs/inputs.json":          "{\n  \"topic\": \"\",\n  \"language\": \"zh\",\n  \"model\": \"\",\n  \"paper_search_limit\": 30,\n  \"openalex_api_key\": \"\",\n  \"ark_api_key\": \"\",\n  \"base_url\": \"\",\n  \"model_api_key\": \"\",\n  \"image_descriptions\": [],\n  \"auto_resume\": false\n}\n",
	"inputs/existing_material.md": "",
	"inputs/existing_sections.md": "",
	"inputs/related_works.md":     "",
	"inputs/revision_requests.md": "",
	"inputs/write_requests.md":    "",
	"inputs/research_gaps.md":     "",
}

var requiredDirs = []string{
	"inputs",
	"completed_history",
	"completed_history/snapshots",
	"completed_history/history",
}

func copyIfMissing(srcRel, root string) {
	dst := filepath.Join(root, filepath.FromSlash(srcRel))
	if _, err := os.Stat(dst); err == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	// 新项目始终使用干净的空白模板，不再复制工作区根目录或内置示例里的历史 Demo 内容，
	// 防止英文交通预测 Demo 标题/正文和旧模型名污染用户新建项目。
	if fb, ok := fallbackTemplates[srcRel]; ok {
		_ = os.WriteFile(dst, []byte(fb), 0o644)
	}
}

func EnsureProjectStructure(projectRoot string) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		root = projectRoot
	}
	_ = os.MkdirAll(root, 0o755)
	for _, relDir := range requiredDirs {
		_ = os.MkdirAll(filepath.Join(root, filepath.FromSlash(relDir)), 0o755)
	}
	for _, relFile := range workspaceTemplateFiles {
		copyIfMissing(relFile, root)
	}
	legacyReq := filepath.Join(root, "inputs", "user_requirements.md")
	newReq := filepath.Join(root, "inputs", "write_requests.md")
	if _, err := os.Stat(newReq); err != nil {
		if data, err2 := os.ReadFile(legacyReq); err2 == nil {
			_ = os.WriteFile(newReq, data, 0o644)
		}
	}
	legacyRG := filepath.Join(root, "outputs", "research_gaps.md")
	newRG := filepath.Join(root, "inputs", "research_gaps.md")
	if _, err := os.Stat(newRG); err != nil {
		if data, err2 := os.ReadFile(legacyRG); err2 == nil {
			_ = os.MkdirAll(filepath.Dir(newRG), 0o755)
			_ = os.WriteFile(newRG, data, 0o644)
		}
	}
	for _, relFile := range workspaceTemplateFiles {
		target := filepath.Join(root, filepath.FromSlash(relFile))
		if _, err := os.Stat(target); err == nil {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		_ = os.WriteFile(target, []byte(fallbackTemplates[relFile]), 0o644)
	}
}

func SharedInputPath(parts ...string) string {
	all := append([]string{WorkspaceRoot(), "inputs"}, parts...)
	return filepath.Join(all...)
}

func loadSuffixMarkdownMap(diskDir string, embedFS embed.FS, embedDir, suffix string) map[string]string {
	out := make(map[string]string)
	if entries, err := os.ReadDir(diskDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), suffix) {
				continue
			}
			if raw, err2 := ReadFileText(filepath.Join(diskDir, e.Name())); err2 == nil {
				key := strings.TrimSuffix(e.Name(), ".md")
				out[key] = raw
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	_ = fs.WalkDir(embedFS, embedDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() || !strings.HasSuffix(d.Name(), suffix) {
			return nil
		}
		if b, err2 := embedFS.ReadFile(p); err2 == nil {
			key := strings.TrimSuffix(d.Name(), ".md")
			out[key] = string(stripUTF8BOM(b))
		}
		return nil
	})
	return out
}

func ReadSharedGuidanceMap(customDir string) map[string]string {
	dir := strings.TrimSpace(customDir)
	if dir == "" {
		dir = SharedInputPath("guidance")
	}
	m := loadSuffixMarkdownMap(dir, thesisloom.EmbeddedGuidance, "inputs/guidance", "_guidance.md")
	if _, ok := m["overall_guidance"]; !ok {
		m["overall_guidance"] = "# Overall Guidance\n\nProvide overall writing guidance for all sections.\n"
	}
	return m
}

func ReadSharedReviewMap(customDir string) map[string]string {
	dir := strings.TrimSpace(customDir)
	if dir == "" {
		dir = SharedInputPath("review")
	}
	m := loadSuffixMarkdownMap(dir, thesisloom.EmbeddedReview, "inputs/review", "_review.md")
	if _, ok := m["overall_review"]; !ok {
		m["overall_review"] = "# Overall Review Rules\n\nProvide global review criteria and quality checks.\n"
	}
	return m
}
