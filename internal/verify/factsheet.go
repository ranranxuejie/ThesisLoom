package verify

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// OverlapAlert 记录表格中均值差距落入标准差重叠区间的条目（用于撰写期硬约束与审稿期核查）。
type OverlapAlert struct {
	Table   string  `json:"table"`
	Column  string  `json:"column"`
	RowA    string  `json:"row_a"`
	RowB    string  `json:"row_b"`
	MeanA   float64 `json:"mean_a"`
	StdA    float64 `json:"std_a"`
	MeanB   float64 `json:"mean_b"`
	StdB    float64 `json:"std_b"`
	Delta   float64 `json:"delta"`
	CombStd float64 `json:"combined_std"`
	Reason  string  `json:"reason"`
}

// FactSheet 是从用户原始实验材料中确定性抽取的科学审计摘要，
// 在撰写前注入 WriterAgent 规避过断言，并在审稿阶段提供给审稿面板交叉核验。
type FactSheet struct {
	TableCount       int            `json:"table_count"`
	OverlappingPairs []OverlapAlert `json:"overlapping_pairs,omitempty"`
	ProtocolAlerts   []string       `json:"protocol_alerts,omitempty"`
	Figures          []string       `json:"figures,omitempty"`
	BibKeys          []string       `json:"bib_keys,omitempty"`
}

var (
	reMeanStd    = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:±|\+/-|\$\\pm\$|\\pm)\s*(\d+(?:\.\d+)?)`)
	reTableTitle = regexp.MustCompile(`(?i)^(?:#{1,6}\s*|[*_]*)(?:表|table)\s*[0-9]+[^\n]*`)
	reFigMention = regexp.MustCompile(`(?i)(?:figures/[A-Za-z0-9_.-]+\.(?:png|jpg|jpeg|svg|pdf)|(?:图|Fig\.?|Figure)\s*[0-9]+)`)
	reWinNote    = regexp.MustCompile(`(?i)(?:W\s*=\s*\d+|window[^,\n。；]{0,24}\d+|默认窗口|窗口长度)`)
	reSmallN     = regexp.MustCompile(`(?i)(?:仅含|只有|包含|仅)\s*(\d{1,2})\s*(?:个|条|例|次|段)`)
	reTrainSlow  = regexp.MustCompile(`(?i)(?:训练耗时|训练时间|training\s+time)[^\n。；]{0,40}(\d+(?:\.\d+)?)\s*(?:h|小时|min|分钟)`)
)

type cellStat struct {
	row  string
	mean float64
	std  float64
}

// BuildExperimentFactSheet 对实验材料、BibTeX 键与图片资源执行确定性解析。
func BuildExperimentFactSheet(materials string, bibKeys []string, imageNames []string) FactSheet {
	fs := FactSheet{
		BibKeys: dedupeStrings(bibKeys),
	}
	if strings.TrimSpace(materials) == "" && len(imageNames) == 0 {
		return fs
	}
	lines := strings.Split(strings.ReplaceAll(materials, "\r\n", "\n"), "\n")
	fs.TableCount, fs.OverlappingPairs = scanMarkdownTables(lines)
	fs.ProtocolAlerts = scanProtocolAndScopeAlerts(lines)

	var figs []string
	for _, img := range imageNames {
		if s := strings.TrimSpace(img); s != "" {
			figs = append(figs, s)
		}
	}
	for _, m := range reFigMention.FindAllString(materials, -1) {
		figs = append(figs, strings.TrimSpace(m))
	}
	fs.Figures = dedupeStrings(figs)
	return fs
}

func scanMarkdownTables(lines []string) (int, []OverlapAlert) {
	var alerts []OverlapAlert
	tableCount := 0
	lastHeading := "Table"
	i := 0
	for i < len(lines) {
		t := strings.TrimSpace(lines[i])
		if reTableTitle.MatchString(t) || strings.HasPrefix(t, "#") {
			lastHeading = strings.TrimLeft(t, "#* ")
		}
		if strings.HasPrefix(t, "|") && i+1 < len(lines) && isSeparatorRow(lines[i+1]) {
			tableCount++
			header := splitPipeRow(t)
			i += 2
			var rows [][]string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, splitPipeRow(lines[i]))
				i++
			}
			alerts = append(alerts, analyzeTableOverlaps(lastHeading, header, rows)...)
			continue
		}
		i++
	}
	return tableCount, alerts
}

func isSeparatorRow(line string) bool {
	s := strings.TrimSpace(line)
	return strings.HasPrefix(s, "|") && strings.Contains(s, "---")
}

func splitPipeRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(strings.ReplaceAll(p, "**", ""))
	}
	return out
}

func analyzeTableOverlaps(tableName string, header []string, rows [][]string) []OverlapAlert {
	if len(header) < 2 || len(rows) < 2 {
		return nil
	}
	var alerts []OverlapAlert
	for col := 1; col < len(header); col++ {
		var stats []cellStat
		for _, r := range rows {
			if col >= len(r) {
				continue
			}
			m := reMeanStd.FindStringSubmatch(r[col])
			if len(m) != 3 {
				continue
			}
			mean, err1 := strconv.ParseFloat(m[1], 64)
			std, err2 := strconv.ParseFloat(m[2], 64)
			if err1 != nil || err2 != nil || std <= 0 {
				continue
			}
			stats = append(stats, cellStat{row: r[0], mean: mean, std: std})
		}
		if len(stats) < 2 {
			continue
		}
		sorted := append([]cellStat(nil), stats...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].mean > sorted[j].mean })
		top, second := sorted[0], sorted[1]
		delta := math.Abs(top.mean - second.mean)
		comb := math.Sqrt(top.std*top.std + second.std*second.std)
		if delta <= 1.25*comb {
			reason := fmt.Sprintf("前两名 %q (%.4g±%.4g) 与 %q (%.4g±%.4g) 差距 %.4g 落入标准差重叠区间（合并标准差 %.4g）；禁止宣称“显著优于/一致提升/主导贡献”，须如实表述为数值接近或统计持平",
				top.row, top.mean, top.std, second.row, second.mean, second.std, delta, comb)
			alerts = append(alerts, OverlapAlert{
				Table: tableName, Column: header[col],
				RowA: top.row, RowB: second.row,
				MeanA: top.mean, StdA: top.std, MeanB: second.mean, StdB: second.std,
				Delta: delta, CombStd: comb, Reason: reason,
			})
		}
	}
	return alerts
}

func scanProtocolAndScopeAlerts(lines []string) []string {
	var alerts []string
	winSeen := map[string]bool{}
	for _, raw := range lines {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			continue
		}
		low := strings.ToLower(ln)
		if (strings.HasPrefix(ln, ">") || strings.Contains(ln, "注：") || strings.Contains(low, "note:") || strings.Contains(ln, "*")) && reWinNote.MatchString(ln) {
			for _, m := range reWinNote.FindAllString(ln, -1) {
				winSeen[strings.TrimSpace(m)] = true
			}
			alerts = append(alerts, "【协议差异警告】材料脚注提及基线/窗口设置差异："+clipRunes(ln, 140)+"（撰写与讨论全篇须保持口径一致，不得笼统宣称“全部实验统一设置”）")
		}
		if strings.Contains(low, "pa-f1") || strings.Contains(ln, "点调整") {
			alerts = append(alerts, "【指标严谨性】材料包含 PA-F1（点调整 F1 易偏高估计异常检测性能），摘要与结论主叙事应优先以 VUS-PR / 标准 F1 为主指标")
		}
		if m := reSmallN.FindStringSubmatch(ln); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n < 30 {
				alerts = append(alerts, fmt.Sprintf("【小样本外推边界】材料提及小样本量（n=%d）：%s（严禁外推为“广泛/跨工厂/通用泛化能力”）", n, clipRunes(ln, 100)))
			}
		}
		if strings.Contains(low, "未做") && (strings.Contains(low, "显著性") || strings.Contains(low, "p-value") || strings.Contains(low, "p 值")) {
			alerts = append(alerts, "【统计检验缺失】材料声明未做统计显著性检验，全文不得使用“显著优于”或编造“5 种子方向一致”")
		}
		if reTrainSlow.MatchString(ln) && (strings.Contains(ln, "慢于") || strings.Contains(ln, "高于") || strings.Contains(low, "slower")) {
			alerts = append(alerts, "【训推效率不对称】"+clipRunes(ln, 120)+"（效率优势须明确限定为“边缘推理阶段”，并如实披露训练耗时代价）")
		}
	}
	return dedupeStrings(alerts)
}

// RenderPromptBlock 渲染注入到 WriterAgent 与 ReviewPanel 的结构化科学审计硬约束块。
func (fs FactSheet) RenderPromptBlock() string {
	if len(fs.OverlappingPairs) == 0 && len(fs.ProtocolAlerts) == 0 && len(fs.Figures) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Experiment_FactSheet_Audit>\n")
	sb.WriteString("以下约束由系统对原始实验材料自动审计得出，撰写与审稿均须严格遵守：\n")
	if len(fs.OverlappingPairs) > 0 {
		sb.WriteString("\n### 1. 均值-标准差重叠（禁止夸大或误判主导贡献）\n")
		for i, a := range fs.OverlappingPairs {
			if i >= 12 {
				break
			}
			sb.WriteString(fmt.Sprintf("- [%s · %s] %s\n", clipRunes(a.Table, 40), a.Column, a.Reason))
		}
	}
	if len(fs.ProtocolAlerts) > 0 {
		sb.WriteString("\n### 2. 实验协议、指标与外推边界提醒\n")
		for i, p := range fs.ProtocolAlerts {
			if i >= 10 {
				break
			}
			sb.WriteString("- " + p + "\n")
		}
	}
	if len(fs.Figures) > 0 {
		sb.WriteString("\n### 3. 图表清单（正文须嵌入或引用全部必要图表）\n- " + strings.Join(fs.Figures[:minInt(len(fs.Figures), 16)], "、") + "\n")
	}
	sb.WriteString("</Experiment_FactSheet_Audit>")
	return sb.String()
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func clipRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
