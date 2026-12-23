package verify

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FactIssue is a deterministic finding from comparing drafted prose against
// the canonical fact ledger.
type FactIssue struct {
	Kind      string `json:"kind"` // value_mismatch | metric_confusion | cross_section_conflict
	SectionID string `json:"section_id"`
	Dataset   string `json:"dataset"`
	Model     string `json:"model"`
	Metric    string `json:"metric"`
	Found     string `json:"found"`
	Expected  string `json:"expected,omitempty"`
	Sentence  string `json:"sentence"`
	Severity  string `json:"severity"` // error | warning
}

type namedPattern struct {
	Name string
	Re   *regexp.Regexp
}

type namedHit struct {
	Start int
	End   int
	Name  string
}

type numberHit struct {
	Start  int
	End    int
	Raw    string
	Value  float64
	Suffix string
}

var (
	factModelPatterns = []namedPattern{
		{"OmniPhys-MoE-XL", regexp.MustCompile(`(?i)OmniPhys[\s\-]*MoE[\s\-]*XL|OmniPhysMoE[\s\-]*XL|MoE[\s\-]*XL`)},
		{"OmniPhys-MoE-Base", regexp.MustCompile(`(?i)OmniPhys[\s\-]*MoE[\s\-]*Base|OmniPhysMoE[\s\-]*Base|MoE[\s\-]*Base`)},
		{"OmniPhys-MoE", regexp.MustCompile(`(?i)OmniPhys[\s\-]*MoE`)},
		{"FourCastNet-v2", regexp.MustCompile(`(?i)FourCastNet(?:[\s\-]*v2)?`)},
		{"GraphCast", regexp.MustCompile(`(?i)GraphCast`)},
		{"Pangu-Weather", regexp.MustCompile(`(?i)Pangu[\s\-]*Weather`)},
		{"DPOT-L", regexp.MustCompile(`(?i)DPOT[\s\-]*L`)},
		{"MPP-L", regexp.MustCompile(`(?i)MPP[\s\-]*L`)},
		{"F-FNO", regexp.MustCompile(`(?i)F[\s\-]*FNO`)},
		{"GNOT", regexp.MustCompile(`(?i)GNOT`)},
		{"U-NO", regexp.MustCompile(`(?i)U[\s\-]*NO`)},
		{"FNO", regexp.MustCompile(`(?i)\bFNO\b`)},
		{"ClimaX", regexp.MustCompile(`(?i)ClimaX`)},
		{"w/o PhysicsGuidedMoE (Dense)", regexp.MustCompile(`(?i)w/o\s*PhysicsGuidedMoE(?:\s*\(Dense\))?|PhysicsGuidedMoE\s*替换为稠密|PhysicsGuidedMoE\s*改为稠密|去掉\s*PhysicsGuidedMoE|稠密替代|改为稠密结构`)},
		{"w/o Helmholtz Projection", regexp.MustCompile(`(?i)w/o\s*Helmholtz\s*Projection|移除\s*Helmholtz|去掉\s*Helmholtz|去掉该投影|移除该投影`)},
		{"w/o Symplectic RK4 (Euler)", regexp.MustCompile(`(?i)w/o\s*Symplectic\s*RK4|替换为\s*(?:一阶|显式)?\s*Euler|SymplecticRK4Block\s*替换为|改用\s*Euler|换成\s*(?:一阶|显式)?\s*Euler|RK4\s*换成\s*Euler|移除\s*Symplectic`)},
		{"w/o Spectral-Wavelet Viscosity", regexp.MustCompile(`(?i)w/o\s*Spectral[\s\-]*Wavelet\s*Viscosity|移除\s*Spectral[\s\-]*Wavelet|去掉\s*Spectral[\s\-]*Wavelet|移除谱黏|移除可学习谱黏|去掉谱黏|去掉\s*可学习谱黏`)},
		{"w/o PDE-Residual Routing Input", regexp.MustCompile(`(?i)w/o\s*PDE[\s\-]*Residual|移除\s*PDE[\s\-]*残差|去掉\s*PDE[\s\-]*残差|移除物理残差路由|移除[^，；。]*路由输入[^，；。]*PDE|移除[^，；。]*PDE[^，；。]*梯度不变量`)},
		{"MoE Top-1 Routing (k=1)", regexp.MustCompile(`(?i)Top[\s\-]*1|k\s*=\s*1`)},
		{"MoE Top-4 Routing (k=4)", regexp.MustCompile(`(?i)Top[\s\-]*4|k\s*=\s*4`)},
		{"Full OmniPhys-MoE-Base", regexp.MustCompile(`(?i)Top[\s\-]*2|k\s*=\s*2|完整\s*OmniPhys-MoE-Base|完整模型`)},
		// Standalone shorthand. These are filtered when they are contained in a
		// longer model span, and are only used for common "Base 与 XL" phrasing.
		{"OmniPhys-MoE-XL", regexp.MustCompile(`(?i)\bXL\b`)},
		{"OmniPhys-MoE-Base", regexp.MustCompile(`(?i)\bBase\b`)},
	}
	factMetricPatterns = []namedPattern{
		{"nRMSE", regexp.MustCompile(`(?i)nRMSE|归一化均方根误差`)},
		{"Rollout50_Err", regexp.MustCompile(`(?i)Rollout50_Err|Rollout50|50\s*步(?:滚动|自回归)(?:累积)?误差`)},
		{"Energy_KL", regexp.MustCompile(`(?i)Energy_KL|Energy\s*KL|能量谱\s*KL|能谱\s*KL|KL\s*散度`)},
		{"PDE_Residual", regexp.MustCompile(`(?i)PDE_Residual|PDE\s*residual|PDE\s*残差`)},
		{"Div_Violation", regexp.MustCompile(`(?i)Div_Violation|Divergence[\s\-]*Violation|散度违反|散度违规|散度违背`)},
		{"Temp_MAE_K", regexp.MustCompile(`(?i)Temp_MAE_K|温度\s*MAE|温度平均绝对误差`)},
		{"Wind_MAE_ms", regexp.MustCompile(`(?i)Wind_MAE_ms|风速\s*MAE|风速平均绝对误差`)},
	}
	factDatasetPatterns = []namedPattern{
		{"NS2D", regexp.MustCompile(`(?i)NS[\s\-]*2D(?:[\s\-]*HighRe)?`)},
		{"ShallowWater", regexp.MustCompile(`(?i)ShallowWater(?:[\s\-]*Global)?|Shallow\s*Water`)},
		{"Turb3D", regexp.MustCompile(`(?i)Turb3D(?:[\s\-]*Compressible)?`)},
		{"UrbanTwin", regexp.MustCompile(`(?i)UrbanTwin(?:[\s\-]*HeatWind)?|Urban\s*Twin`)},
		{"GrayScott", regexp.MustCompile(`(?i)GrayScott(?:[\s\-]*RD)?|Gray[\s\-]*Scott`)},
		{"Transfer-Re5e4", regexp.MustCompile(`(?i)Re\s*=\s*5\s*(?:e4|×?10\^?4)|Re\s*1e4\s*(?:→|->|到|至)\s*5e4|Re\s*由\s*1e4\s*(?:→|->|到|至)\s*5e4|Re1e4\s*(?:→|->|到|至)\s*Re5e4|Re=1e4\s*(?:→|->|到|至)\s*5e4|跨雷诺数|跨\s*Reynolds`)},
		{"Transfer-Res512", regexp.MustCompile(`(?i)256\s*(?:×?256)?\s*(?:→|->|到|至)\s*512|256\s*\$?\s*\\?(?:rightarrow|to)\s*\$?\s*512|512\s*[×x]\s*512|跨分辨率`)},
	}
	factNumberRe = regexp.MustCompile(`(-?\d+(?:\.\d+)?)(?:\s*(%|ms|M|B|K|G))?`)
)

func factFindNamed(patterns []namedPattern, text string) []namedHit {
	var hits []namedHit
	for _, p := range patterns {
		for _, loc := range p.Re.FindAllStringIndex(text, -1) {
			hits = append(hits, namedHit{Start: loc[0], End: loc[1], Name: p.Name})
		}
	}
	// Drop spans fully contained in a longer span (FNO inside F-FNO, XL inside
	// OmniPhys-MoE-XL, and so on).
	filtered := hits[:0]
	for i, h := range hits {
		contained := false
		for j, o := range hits {
			if i == j {
				continue
			}
			if o.Start <= h.Start && o.End >= h.End && (o.End-o.Start > h.End-h.Start || (o.End-o.Start == h.End-h.Start && j < i)) {
				contained = true
				break
			}
		}
		if !contained {
			filtered = append(filtered, h)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Start != filtered[j].Start {
			return filtered[i].Start < filtered[j].Start
		}
		return filtered[i].End < filtered[j].End
	})
	return filtered
}

func factUniqueNames(hits []namedHit) []string {
	var out []string
	seen := map[string]bool{}
	for _, h := range hits {
		if !seen[h.Name] {
			seen[h.Name] = true
			out = append(out, h.Name)
		}
	}
	return out
}

func factSplitClauses(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == '，' || r == '；' || r == ';'
	})
}

func factNumbers(text string) []numberHit {
	var out []numberHit
	for _, m := range factNumberRe.FindAllStringSubmatchIndex(text, -1) {
		raw := text[m[2]:m[3]]
		suffix := ""
		if m[4] >= 0 && m[5] > m[4] {
			suffix = text[m[4]:m[5]]
		}
		if suffix == "%" || strings.HasPrefix(raw, "-") {
			continue
		}
		// Skip numbers that are part of an assignment/condition, for example
		// Mach=0.75, Re=1e4, d_model=256, or lambda=0.02.
		before := strings.TrimSpace(text[:m[2]])
		if strings.HasSuffix(before, "=") || strings.HasSuffix(before, "×") || strings.HasSuffix(before, "^") {
			continue
		}
		if suffix == "" {
			switch raw {
			case "1", "2", "3", "4", "5", "6", "7", "8", "10", "50", "64", "72", "256", "512":
				continue
			}
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		out = append(out, numberHit{Start: m[2], End: m[3], Raw: raw, Value: v, Suffix: suffix})
	}
	return out
}

type factPair struct {
	Dataset string
	Model   string
	Metric  string
	Num     numberHit
}

func factPairClaims(models, metrics []string, nums []numberHit, sentDS []string, lastMetrics []string, clause string) []factPair {
	var out []factPair
	if len(models) == 0 || len(nums) == 0 {
		return out
	}
	if len(metrics) == 0 {
		metrics = lastMetrics
	}
	if len(metrics) == 0 {
		return out
	}
	ds := ""
	if len(sentDS) > 0 {
		ds = sentDS[0]
	}
	add := func(model, metric string, n numberHit) {
		if ds != "" && model != "" && metric != "" {
			out = append(out, factPair{Dataset: ds, Model: model, Metric: metric, Num: n})
		}
	}
	if len(models) == 1 {
		m := models[0]
		if len(metrics) == 1 {
			if len(nums) == 1 {
				add(m, metrics[0], nums[0])
				return out
			}
			// Ablation "从 old 升至/降至 new": the variant's own value is the
			// post-removal value, not the full-model baseline value.
			if len(nums) == 2 && factIsAblationModel(m) &&
				(strings.Contains(clause, "从") || strings.Contains(clause, "由")) &&
				(strings.Contains(clause, "升至") || strings.Contains(clause, "增至") ||
					strings.Contains(clause, "降至") || strings.Contains(clause, "降到") ||
					strings.Contains(clause, "恶化至")) {
				add(m, metrics[0], nums[len(nums)-1])
			}
			return out
		}
		if len(metrics) == len(nums) {
			for i := range metrics {
				add(m, metrics[i], nums[i])
			}
		}
		return out
	}
	// Several models + one metric + one value per model is the high-precision
	// list form ("GraphCast, Pangu, ... report nRMSE 0.0512, 0.0538, ...").
	if len(metrics) == 1 && len(nums) == len(models) {
		for i, m := range models {
			add(m, metrics[0], nums[i])
		}
	}
	return out
}

func factIsAblationModel(model string) bool {
	return strings.HasPrefix(model, "w/o ") || strings.HasPrefix(model, "MoE Top-") ||
		strings.HasPrefix(model, "Full OmniPhys-MoE-Base")
}

func factIsDerivedComparison(clause string) bool {
	// These clauses often contain deltas ("低 0.48 K", "相对降低 35.7%")
	// rather than raw metric values. Leave them to human review instead of
	// comparing a delta against a raw fact.
	if strings.Contains(clause, "低 ") || strings.Contains(clause, "高 ") ||
		strings.Contains(clause, "分别低") || strings.Contains(clause, "分别高") ||
		strings.Contains(clause, "低约") || strings.Contains(clause, "高约") ||
		strings.Contains(clause, "降低") || strings.Contains(clause, "下降") || strings.Contains(clause, "上升") || strings.Contains(clause, "提升") ||
		strings.Contains(clause, "增加") || strings.Contains(clause, "减少") ||
		strings.Contains(clause, "增幅") || strings.Contains(clause, "降幅") ||
		strings.Contains(clause, "改善") || strings.Contains(clause, "差值") ||
		strings.Contains(clause, "差距") || strings.Contains(clause, "幅度") ||
		strings.Contains(clause, "收窄") || strings.Contains(clause, "扩大") ||
		strings.Contains(clause, "相对") {
		return true
	}
	if strings.Contains(strings.ReplaceAll(clause, "对比", ""), "比") {
		return true
	}
	return false
}

func factDecimals(raw string) int {
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		return len(raw) - i - 1
	}
	return 0
}

func factTolerance(raw string) float64 {
	d := factDecimals(raw)
	tol := 0.5 * math.Pow10(-d)
	if tol < 0.00005 {
		tol = 0.00005
	}
	return tol
}

func factNumValue(n numberHit) float64 {
	v := n.Value
	switch n.Suffix {
	case "M":
		v *= 1e6
	case "B":
		v *= 1e9
	}
	return v
}

// AuditCanonicalFacts compares drafted prose with the canonical fact ledger.
// It is intentionally conservative: clauses containing comparisons are skipped
// (they need semantic review), and only explicit dataset+model+metric triples
// are checked. The function is deterministic and makes no model call.
func AuditCanonicalFacts(sections []SectionInput, ledger CanonicalFactLedger) []FactIssue {
	if len(ledger.Facts) == 0 {
		return nil
	}
	type claim struct {
		SectionID string
		Dataset   string
		Model     string
		Metric    string
		Value     float64
		Raw       string
		Sentence  string
	}
	claimsByKey := map[string][]claim{}
	var issues []FactIssue
	seen := map[string]bool{}

	for _, sec := range sections {
		lastDS := ""
		for _, sent := range SplitSentencesSafe(sec.Content) {
			if strings.HasPrefix(strings.TrimSpace(sent), "#") || strings.HasPrefix(strings.TrimSpace(sent), "|") {
				continue
			}
			dsHits := factFindNamed(factDatasetPatterns, sent)
			sentDS := factUniqueNames(dsHits)
			lastModel := ""
			var lastModels []string
			var lastClauseDS []string
			var lastMetrics []string
			for _, clause := range factSplitClauses(sent) {
				clauseNoContrast := strings.ReplaceAll(clause, "对比", "")
				if strings.Contains(clause, "低于") || strings.Contains(clause, "高于") || strings.Contains(clause, "优于") ||
					strings.Contains(clause, "劣于") || strings.Contains(clause, "小于") || strings.Contains(clause, "大于") ||
					strings.Contains(clause, "相比") || strings.Contains(clauseNoContrast, "对") {
					continue
				}
				if factIsDerivedComparison(clause) {
					continue
				}
				modelHits := factFindNamed(factModelPatterns, clause)
				models := factUniqueNames(modelHits)
				metricHits := factFindNamed(factMetricPatterns, clause)
				// A metric alias can appear inside an ablation variant name
				// ("移除 PDE 残差..."). Ignore metric spans overlapping model spans.
				var filteredMetrics []namedHit
				for _, mh := range metricHits {
					overlap := false
					for _, mo := range modelHits {
						if mh.Start < mo.End && mh.End > mo.Start {
							overlap = true
							break
						}
					}
					if !overlap {
						filteredMetrics = append(filteredMetrics, mh)
					}
				}
				metrics := factUniqueNames(filteredMetrics)
				nums := factNumbers(clause)
				if len(models) == 0 && len(metrics) == 0 {
					// A bare numeric fragment ("0.0541 / 0.136") inherited
					// from a parenthetical comparison is too ambiguous to
					// attribute safely. Only clauses with an explicit model or
					// metric may use the carried context.
					continue
				}
				if len(nums) > 5 {
					// Long list clauses with many parenthetical comparisons are
					// too ambiguous to attribute without a full parser. Skip
					// rather than risk a false repair.
					continue
				}
				if len(metrics) > 0 {
					lastMetrics = metrics
				}
				if len(models) == 1 {
					lastModel = models[0]
					lastModels = nil
				} else if len(models) > 1 {
					lastModel = ""
					lastModels = models
				}
				clauseDS := factUniqueNames(factFindNamed(factDatasetPatterns, clause))
				if len(clauseDS) > 0 {
					lastDS = clauseDS[0]
					lastClauseDS = clauseDS
				}
				if len(models) == 0 && len(lastModels) > 1 && len(clauseDS) == 0 {
					// A multi-model list followed by a model-less clause is too
					// ambiguous to attribute safely (e.g. "Base/XL ... 0.061/0.039"
					// after a list of baselines). Skip rather than risk a false repair.
					continue
				}
				dsForPair := clauseDS
				if len(dsForPair) == 0 && len(lastClauseDS) > 1 {
					dsForPair = lastClauseDS
				}
				if len(dsForPair) == 0 && len(lastClauseDS) == 1 {
					dsForPair = lastClauseDS
				}
				if len(dsForPair) == 0 && lastDS != "" {
					dsForPair = []string{lastDS}
				}
				if len(dsForPair) == 0 && len(sentDS) == 1 {
					dsForPair = sentDS
				}
				modelsForPair := models
				if len(modelsForPair) == 0 && len(lastModels) > 0 {
					modelsForPair = lastModels
				}
				if len(modelsForPair) == 0 && lastModel != "" {
					modelsForPair = []string{lastModel}
				}
				if len(models) == 0 && len(metrics) == 0 && len(lastModels) > 1 {
					// A list of several models followed by an unrelated metric
					// phrase is too ambiguous to attribute safely.
					continue
				}
				pairs := factPairClaims(modelsForPair, metrics, nums, dsForPair, lastMetrics, clause)
				for _, p := range pairs {
					metric := p.Metric
					if metric == "Latency_ms" || metric == "FLOPs_G" {
						continue
					}
					// Only numeric result metrics; skip config-ish integers.
					if factDecimals(p.Num.Raw) == 0 {
						continue
					}
					val := factNumValue(p.Num)
					if val > 1.5 {
						continue
					}
					if factIsAblationModel(p.Model) {
						p.Dataset = "NS2D"
					}
					explicitInClause := false
					for _, d := range clauseDS {
						if d == p.Dataset {
							explicitInClause = true
							break
						}
					}
					simple := len(models) == 1 && len(metrics) == 1 && len(nums) == 1
					explicitForSimple := explicitInClause || (simple && len(sentDS) == 1 && sentDS[0] == p.Dataset)
					dsExplicit := false
					for _, d := range append(append([]string{}, clauseDS...), sentDS...) {
						if d == p.Dataset {
							dsExplicit = true
							break
						}
					}
					if !dsExplicit {
						if _, ok := ledger.Lookup(p.Dataset, p.Model, metric); !ok {
							uniqueDS := ""
							for _, f := range ledger.Facts {
								if f.Model == p.Model && f.Metric == metric {
									if uniqueDS == "" {
										uniqueDS = f.Dataset
									} else if uniqueDS != f.Dataset {
										uniqueDS = "?"
										break
									}
								}
							}
							if uniqueDS != "" && uniqueDS != "?" {
								p.Dataset = uniqueDS
							}
						}
					}
					expected, ok := ledger.Lookup(p.Dataset, p.Model, metric)
					if !ok {
						// A value that belongs to the same model+metric under a
						// different dataset is a cross-dataset misattribution
						// (for example putting FourCastNet-v2's NS-2D result in
						// the ShallowWater paragraph). Flag it explicitly.
						if !explicitForSimple || len(metrics) != 1 || len(nums) > 5 {
							continue
						}
						for _, other := range ledger.Facts {
							if other.Dataset != p.Dataset && other.Model == p.Model && other.Metric == metric &&
								math.Abs(val-other.Value) <= factTolerance(p.Num.Raw) {
								ik := fmt.Sprintf("dataset|%s|%s|%s|%s|%s|%s", sec.ID, p.Dataset, p.Model, metric, p.Num.Raw, other.Dataset)
								if !seen[ik] {
									seen[ik] = true
									issues = append(issues, FactIssue{
										Kind: "dataset_confusion", SectionID: sec.ID, Dataset: p.Dataset, Model: p.Model,
										Metric: metric, Found: p.Num.Raw, Expected: fmt.Sprintf("%s (on %s)", factValueString(other), other.Dataset),
										Sentence: clipRunes(sent, 260), Severity: "error",
									})
								}
								break
							}
						}
						continue
					}
					// Only flag a direct value mismatch when the clause is a
					// simple, unambiguous statement: one model, one metric, one
					// number, and an explicitly named dataset. Long list
					// sentences are left to human review.
					if !explicitForSimple || !simple {
						continue
					}
					key := p.Dataset + "|" + p.Model + "|" + metric
					claimsByKey[key] = append(claimsByKey[key], claim{
						SectionID: sec.ID, Dataset: p.Dataset, Model: p.Model, Metric: metric,
						Value: val, Raw: p.Num.Raw, Sentence: sent,
					})
					if math.Abs(val-expected.Value) > factTolerance(p.Num.Raw) {
						ik := fmt.Sprintf("mismatch|%s|%s|%s|%s|%s", sec.ID, p.Dataset, p.Model, metric, p.Num.Raw)
						if seen[ik] {
							continue
						}
						seen[ik] = true
						kind := "value_mismatch"
						// If the found value equals another metric's canonical value
						// for the same dataset+model, flag metric confusion explicitly.
						for _, other := range ledger.Facts {
							if other.Dataset == p.Dataset && other.Model == p.Model && other.Metric != metric &&
								math.Abs(val-other.Value) <= factTolerance(p.Num.Raw) {
								kind = "metric_confusion"
								break
							}
						}
						issues = append(issues, FactIssue{
							Kind: kind, SectionID: sec.ID, Dataset: p.Dataset, Model: p.Model, Metric: metric,
							Found: p.Num.Raw, Expected: factValueString(expected), Sentence: clipRunes(sent, 260), Severity: "error",
						})
					}
				}
			}
		}
	}
	// Cross-section conflicts: same canonical key stated with different values.
	for key, cs := range claimsByKey {
		if len(cs) < 2 {
			continue
		}
		base := cs[0]
		for _, c := range cs[1:] {
			if math.Abs(c.Value-base.Value) > factTolerance(c.Raw) && math.Abs(c.Value-base.Value) > factTolerance(base.Raw) {
				ik := "conflict|" + key
				if seen[ik] {
					break
				}
				seen[ik] = true
				issues = append(issues, FactIssue{
					Kind: "cross_section_conflict", SectionID: base.SectionID + "," + c.SectionID,
					Dataset: base.Dataset, Model: base.Model, Metric: base.Metric,
					Found: base.Raw + " vs " + c.Raw, Expected: factValueString(mustFact(ledger, base.Dataset, base.Model, base.Metric)),
					Sentence: clipRunes(base.Sentence+" || "+c.Sentence, 320), Severity: "warning",
				})
				break
			}
		}
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity == "error"
		}
		if issues[i].SectionID != issues[j].SectionID {
			return issues[i].SectionID < issues[j].SectionID
		}
		return issues[i].Kind < issues[j].Kind
	})
	return issues
}

func mustFact(l CanonicalFactLedger, dataset, model, metric string) CanonicalFact {
	f, _ := l.Lookup(dataset, model, metric)
	return f
}

// FactIssues is a named slice so audit findings can render themselves.
type FactIssues []FactIssue

// RenderPromptBlock renders audit findings for a repair writer call.
func (issues FactIssues) RenderPromptBlock() string {
	if len(issues) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Canonical_Fact_Audit_Findings>\n")
	sb.WriteString("The deterministic audit found the following mismatches. Repair ONLY the affected sentences; keep all other text unchanged. Copy the expected value from the canonical fact ledger, and do not swap metric names or model names.\n")
	for i, it := range issues {
		if i >= 24 {
			break
		}
		sb.WriteString(fmt.Sprintf("- [%s | %s | %s | %s] found=%s expected=%s; sentence: %s\n",
			it.Kind, it.SectionID, it.Dataset, it.Model, it.Found, it.Expected, it.Sentence))
	}
	sb.WriteString("</Canonical_Fact_Audit_Findings>")
	return sb.String()
}
