package swarm

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var figureRefRe = regexp.MustCompile(`(?i)(?:图|fig(?:ure)?\.?)\s*0*([0-9]{1,2})`)
var markdownImageRe = regexp.MustCompile(`^\s*!\[[^\]]*\]\(([^)]+)\)\s*$`)

// referencedFigureNumbers returns every figure number mentioned in the
// manuscript. It is intentionally conservative: both "图 2" and "Fig. 2" count.
func referencedFigureNumbers(bb *Blackboard) []int {
	if bb == nil {
		return nil
	}
	seen := map[int]bool{}
	for _, s := range bb.Sections {
		for _, m := range figureRefRe.FindAllStringSubmatch(s.Content, -1) {
			if len(m) < 2 {
				continue
			}
			n, err := strconv.Atoi(m[1])
			if err == nil && n > 0 {
				seen[n] = true
			}
		}
	}
	out := make([]int, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func figureAssetPresent(bb *Blackboard, n int) bool {
	if bb == nil {
		return false
	}
	patterns := []string{
		fmt.Sprintf(`(?:^|[^a-z0-9])fig(?:ure)?\.?\s*0*%d(?:[^0-9]|$)`, n),
		fmt.Sprintf(`fig[_\-]?0*%d(?:[^0-9]|$)`, n),
		fmt.Sprintf(`图\s*0*%d(?:[^0-9]|$)`, n),
	}
	for _, f := range bb.Figures {
		hay := strings.ToLower(strings.TrimSpace(f.ID + " " + f.Title + " " + f.Caption))
		for _, p := range patterns {
			if regexp.MustCompile(p).MatchString(hay) {
				return true
			}
		}
	}
	return false
}

func figurePlaceholderPresent(bb *Blackboard, n int) bool {
	if bb == nil {
		return false
	}
	// Only the structured placeholder written by insert_figure_placeholder counts.
	// A hand-written "Fig. 7 占位说明" is not a registered placeholder.
	re := regexp.MustCompile(fmt.Sprintf(`(?i)\[图片占位符\s*[·:：-]\s*fig\.?\s*0*%d\]`, n))
	for _, s := range bb.Sections {
		if re.MatchString(s.Content) {
			return true
		}
	}
	return false
}

// missingFigureNumbers reports referenced figures that have neither a real
// FigureAsset nor a structured placeholder. A manifest saying "Ready" is not
// evidence that a PNG/SVG file exists.
func missingFigureNumbers(bb *Blackboard) []int {
	if bb == nil {
		return nil
	}
	var missing []int
	for _, n := range referencedFigureNumbers(bb) {
		if !figureAssetPresent(bb, n) && !figurePlaceholderPresent(bb, n) {
			missing = append(missing, n)
		}
	}
	return missing
}

func figureNudgeMessage(missing []int) string {
	labels := make([]string, 0, len(missing))
	for _, n := range missing {
		labels = append(labels, fmt.Sprintf("Fig. %d", n))
	}
	return "[系统校验] 正文引用了 " + strings.Join(labels, "、") +
		"，但当前 `figures` 中没有对应的图片资产，也没有结构化占位符。附件清单里的“Ready”不等于图片已经生成。" +
		"请立即调用 `generate_python_figure` 为可量化结果图实际生成并嵌入 PNG/SVG；概念架构图可调用 `insert_figure_placeholder`。" +
		"不要只在正文写 Markdown 图片链接或手写占位文字。完成这些工具调用后再给最终答复。"
}

// stripBrokenLocalFigureLinks removes Markdown image lines pointing at local
// figures/ files that do not exist. External URLs and /api figure endpoints are
// left untouched.
func stripBrokenLocalFigureLinks(bb *Blackboard, projectDir string) bool {
	if bb == nil {
		return false
	}
	changedAny := false
	for i := range bb.Sections {
		lines := strings.Split(bb.Sections[i].Content, "\n")
		kept := make([]string, 0, len(lines))
		changed := false
		for _, line := range lines {
			m := markdownImageRe.FindStringSubmatch(line)
			if len(m) == 2 {
				target := strings.TrimSpace(m[1])
				if target != "" && !strings.Contains(target, "://") && !strings.HasPrefix(target, "/api/") &&
					!strings.HasPrefix(target, "data:") && !filepath.IsAbs(target) {
					rel := filepath.FromSlash(strings.TrimPrefix(target, "./"))
					if _, err := os.Stat(filepath.Join(projectDir, rel)); err != nil {
						changed = true
						continue
					}
				}
			}
			kept = append(kept, line)
		}
		if changed {
			bb.Sections[i].Content = strings.TrimSpace(strings.Join(kept, "\n"))
			bb.Sections[i].WordCount = len([]rune(bb.Sections[i].Content))
			changedAny = true
		}
	}
	return changedAny
}
