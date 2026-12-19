// Package pyexec 提供受控的本地 Python 执行引擎：
//  1. 供大模型按需编写短脚本完成统计检验/数据核验（少硬编码+多大模型动态决策）；
//  2. 内置 academic-paper-figures（Editorial Slate-Cobalt-Coral-Teal-Amber）顶刊主题，
//     支持 AI 直接调用 Python/matplotlib 生成或美化重绘 300 DPI PNG / SVG / PDF 科研结果图。
package pyexec

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed assets/editorial_theme.py assets/kde_helpers.py
var embeddedLibs embed.FS

// RunResult 是一次 Python 脚本或科研制图执行的结果。
type RunResult struct {
	OK           bool     `json:"ok"`
	ExitCode     int      `json:"exit_code"`
	Stdout       string   `json:"stdout"`
	Stderr       string   `json:"stderr"`
	DurationMS   int64    `json:"duration_ms"`
	OutputFiles  []string `json:"output_files,omitempty"`  // 相对 figures/ 目录的文件名
	PrimaryImage string   `json:"primary_image,omitempty"` // 首选用于画布展示的 PNG/SVG 文件名
	ScriptPath   string   `json:"script_path,omitempty"`
}

var reSafeStem = regexp.MustCompile(`[^a-zA-Z0-9_\-]+`)

// SafeFigureStem 把图标识（如 "Fig. 2" / "fig_ablation"）规范为安全文件名。
func SafeFigureStem(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = reSafeStem.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_-")
	if s == "" {
		s = fmt.Sprintf("fig_%d", time.Now().Unix())
	}
	return s
}

func detectPython() (string, []string, error) {
	for _, cand := range []struct {
		bin  string
		args []string
	}{
		{"python", nil},
		{"python3", nil},
		{"py", []string{"-3"}},
	} {
		if path, err := exec.LookPath(cand.bin); err == nil {
			return path, cand.args, nil
		}
	}
	return "", nil, fmt.Errorf("未检测到本地 Python 解释器（请安装 Python 3 及 matplotlib/numpy）")
}

// stageLibs 把内置的 editorial_theme.py 与 kde_helpers.py 释放到项目 figures/_lib 目录。
func stageLibs(figuresDir string) (string, error) {
	libDir := filepath.Join(figuresDir, "_lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		return "", err
	}
	for _, name := range []string{"editorial_theme.py", "kde_helpers.py"} {
		data, err := embeddedLibs.ReadFile("assets/" + name)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(libDir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	return libDir, nil
}

// RunScript 在项目工作目录下执行一段由大模型按需生成的 Python 校验/分析脚本。
func RunScript(ctx context.Context, projectDir, code string, timeout time.Duration) RunResult {
	return execPython(ctx, projectDir, "", code, timeout)
}

// RunFigureScript 在项目 figures/ 目录下执行科研制图脚本，自动注入 editorial_theme 与 OUT_STEM 变量。
func RunFigureScript(ctx context.Context, projectDir, figureID, code string, timeout time.Duration) RunResult {
	stem := SafeFigureStem(figureID)
	return execPython(ctx, projectDir, stem, code, timeout)
}

func execPython(ctx context.Context, projectDir, figureStem, code string, timeout time.Duration) RunResult {
	start := time.Now()
	if strings.TrimSpace(code) == "" {
		return RunResult{OK: false, ExitCode: -1, Stderr: "Python 代码不能为空"}
	}
	bin, baseArgs, err := detectPython()
	if err != nil {
		return RunResult{OK: false, ExitCode: -1, Stderr: err.Error()}
	}
	if timeout <= 0 || timeout > 120*time.Second {
		timeout = 60 * time.Second
	}
	figDir := filepath.Join(projectDir, "figures")
	if err := os.MkdirAll(figDir, 0o755); err != nil {
		return RunResult{OK: false, ExitCode: -1, Stderr: err.Error()}
	}
	libDir, err := stageLibs(figDir)
	if err != nil {
		return RunResult{OK: false, ExitCode: -1, Stderr: err.Error()}
	}

	// 记录执行前的图片修改时间，精准识别本次生成/更新的产物
	beforeMod := snapshotImageMods(figDir)
	scriptName := fmt.Sprintf("_run_%d.py", time.Now().UnixNano())
	if figureStem != "" {
		scriptName = figureStem + ".py"
	}
	scriptPath := filepath.Join(figDir, scriptName)

	// 头部注入非交互式后端与辅助环境变量，防止弹窗阻塞
	preamble := "import os, sys\nimport matplotlib\nmatplotlib.use('Agg')\n"
	if figureStem != "" {
		preamble += fmt.Sprintf("OUT_STEM = %q\nOUT_DIR = %q\n", filepath.Join(figDir, figureStem), figDir)
	}
	fullCode := preamble + "\n" + code + "\n"
	if err := os.WriteFile(scriptPath, []byte(fullCode), 0o644); err != nil {
		return RunResult{OK: false, ExitCode: -1, Stderr: err.Error()}
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := append(append([]string(nil), baseArgs...), scriptPath)
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = figDir
	env := os.Environ()
	pyPath := libDir
	if prev := os.Getenv("PYTHONPATH"); prev != "" {
		pyPath = libDir + string(os.PathListSeparator) + prev
	}
	env = append(env,
		"PYTHONPATH="+pyPath,
		"MPLBACKEND=Agg",
		"PYTHONIOENCODING=utf-8",
		"THESISLOOM_PROJECT_DIR="+projectDir,
		"THESISLOOM_FIGURES_DIR="+figDir,
		"OUT_DIR="+figDir,
	)
	if figureStem != "" {
		env = append(env, "OUT_STEM="+filepath.Join(figDir, figureStem))
	}
	cmd.Env = env

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	res := RunResult{
		OK:         runErr == nil,
		Stdout:     clipStr(stdout.String(), 8000),
		Stderr:     clipStr(stderr.String(), 6000),
		DurationMS: time.Since(start).Milliseconds(),
		ScriptPath: scriptPath,
	}
	if runErr != nil {
		res.ExitCode = 1
		if ee, ok := runErr.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
		}
		if runCtx.Err() != nil {
			res.Stderr = strings.TrimSpace(res.Stderr + "\n[timeout/cancelled: " + runCtx.Err().Error() + "]")
		}
	}

	// 收集本次新建或刷新的图文件
	afterMod := snapshotImageMods(figDir)
	for name, mod := range afterMod {
		if prev, existed := beforeMod[name]; !existed || mod.After(prev) || (figureStem != "" && strings.HasPrefix(strings.ToLower(name), strings.ToLower(figureStem)+".")) {
			res.OutputFiles = append(res.OutputFiles, name)
		}
	}
	sort.Strings(res.OutputFiles)
	for _, f := range res.OutputFiles {
		low := strings.ToLower(f)
		if strings.HasSuffix(low, ".png") {
			res.PrimaryImage = f
			break
		}
		if res.PrimaryImage == "" && strings.HasSuffix(low, ".svg") {
			res.PrimaryImage = f
		}
	}
	return res
}

func snapshotImageMods(dir string) map[string]time.Time {
	m := map[string]time.Time{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return m
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		low := strings.ToLower(e.Name())
		if strings.HasSuffix(low, ".png") || strings.HasSuffix(low, ".svg") || strings.HasSuffix(low, ".pdf") || strings.HasSuffix(low, ".eps") {
			if info, err2 := e.Info(); err2 == nil {
				m[e.Name()] = info.ModTime()
			}
		}
	}
	return m
}

func clipStr(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "\n…（已截断）"
}

// EditorialGuidePrompt 返回内嵌的顶刊统计图审美与脚本使用指引（源自 academic-paper-figures）。
func EditorialGuidePrompt() string {
	return `Publication-Grade Python Figure Guidelines (academic-paper-figures):
- Pre-installed helper module: ` + "`from editorial_theme import THEME, tint, shade, apply_editorial_rc, panel_tag, clean_axes, save_publication_figure`" + ` and ` + "`from kde_helpers import kde_1d, kde_2d, kruskal_wallis_3groups`" + `.
- Always call ` + "`apply_editorial_rc(chinese=True)`" + ` (for Chinese labels) or ` + "`apply_editorial_rc()`" + ` (English) at top of script.
- Prefer vivid, information-dense publication chart types (Cleveland dot-range, lollipop, grouped bar+errorbar+direct delta annotations, raincloud, Pareto latency-vs-metric scatter, diverging heatmap, multi-panel (a)(b)(c) figures) over plain defaults.
- Highlight the proposed method using ` + "`THEME['coral']`" + ` or ` + "`THEME['cobalt']`" + ` with bold markers/borders; keep baselines muted (` + "`THEME['slate']`" + ` / ` + "`THEME['sky']`" + `).
- Save via ` + "`save_publication_figure(fig, OUT_STEM, formats=('png', 'svg', 'pdf'), dpi=300)`" + ` — OUT_STEM is automatically injected.`
}
