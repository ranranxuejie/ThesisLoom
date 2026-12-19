package swarm

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var ignoredCodeDirs = map[string]bool{
	".git": true, "node_modules": true, "__pycache__": true,
	".venv": true, "venv": true, ".idea": true, ".vscode": true,
	"dist": true, "build": true, "target": true, ".mypy_cache": true,
}

// execListLocalFiles 递归扫描本地代码/实验目录，返回结构化文件清单（跳过构建产物与隐藏目录）。
func execListLocalFiles(rawPath string, maxDepth int) map[string]any {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return map[string]any{"ok": false, "error": "path is required"}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("invalid path: %v", err)}
	}
	info, err := os.Stat(abs)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("cannot access path: %v", err)}
	}
	if !info.IsDir() {
		return map[string]any{
			"ok": true, "root": abs,
			"files": []map[string]any{{"path": abs, "rel": filepath.Base(abs), "size": info.Size()}},
			"count": 1,
		}
	}
	if maxDepth <= 0 {
		maxDepth = 4
	}
	if maxDepth > 8 {
		maxDepth = 8
	}
	files := make([]map[string]any, 0, 64)
	const maxFiles = 200
	truncated := false
	_ = filepath.WalkDir(abs, func(cur string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(abs, cur)
		if err != nil || rel == "." {
			return nil
		}
		depth := strings.Count(filepath.ToSlash(rel), "/") + 1
		if d.IsDir() {
			if ignoredCodeDirs[strings.ToLower(d.Name())] || depth > maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if len(files) >= maxFiles {
			truncated = true
			return filepath.SkipAll
		}
		fi, err := d.Info()
		size := int64(0)
		if err == nil {
			size = fi.Size()
		}
		files = append(files, map[string]any{
			"rel":  filepath.ToSlash(rel),
			"path": cur,
			"ext":  strings.ToLower(filepath.Ext(d.Name())),
			"size": size,
		})
		return nil
	})
	return map[string]any{
		"ok":        true,
		"root":      abs,
		"count":     len(files),
		"truncated": truncated,
		"files":     files,
	}
}

// execReadLocalFile 按行范围读取本地源码、配置或实验结果文件，返回带行号的文本内容。
func execReadLocalFile(rawPath string, startLine, endLine int) map[string]any {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return map[string]any{"ok": false, "error": "path is required"}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("invalid path: %v", err)}
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("read failed: %v", err)}
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	total := len(lines)
	if startLine < 1 {
		startLine = 1
	}
	if endLine <= 0 || endLine < startLine {
		endLine = startLine + 399
	}
	if endLine-startLine > 799 {
		endLine = startLine + 799
	}
	if startLine > total {
		return map[string]any{"ok": true, "path": abs, "total_lines": total, "content": ""}
	}
	if endLine > total {
		endLine = total
	}
	var sb strings.Builder
	for i := startLine; i <= endLine; i++ {
		fmt.Fprintf(&sb, "%d: %s\n", i, lines[i-1])
	}
	content := sb.String()
	if len(content) > 48000 {
		content = content[:48000] + "\n...[truncated at 48KB]"
	}
	return map[string]any{
		"ok":          true,
		"path":        abs,
		"start_line":  startLine,
		"end_line":    endLine,
		"total_lines": total,
		"content":     content,
	}
}
