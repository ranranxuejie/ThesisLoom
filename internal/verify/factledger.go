package verify

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// FactSource is one immutable input file (usually an experiment JSON result).
type FactSource struct {
	Name string
	Text string
}

// CanonicalFact is one numeric fact extracted from raw JSON materials.
// It deliberately keeps the raw JSON token so prompt rendering preserves the
// author's precision (for example 0.1180 instead of 0.118).
type CanonicalFact struct {
	Dataset string  `json:"dataset"`
	Model   string  `json:"model"`
	Metric  string  `json:"metric"`
	Value   float64 `json:"value"`
	Raw     string  `json:"raw,omitempty"`
	Scope   string  `json:"scope"`
	Source  string  `json:"source"`
}

// CanonicalFactLedger is the deterministic bridge between raw experiment
// JSON and the prose writer. It is generated without any model call.
type CanonicalFactLedger struct {
	Facts  []CanonicalFact `json:"facts"`
	Config string          `json:"config,omitempty"`
}

func (l CanonicalFactLedger) Empty() bool {
	return len(l.Facts) == 0 && strings.TrimSpace(l.Config) == ""
}

func canonicalDataset(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "ns-2d") || strings.Contains(s, "ns2d"):
		return "NS2D"
	case strings.Contains(s, "shallowwater") || strings.Contains(s, "shallow water"):
		return "ShallowWater"
	case strings.Contains(s, "turb3d") || strings.Contains(s, "turb 3d"):
		return "Turb3D"
	case strings.Contains(s, "urbantwin") || strings.Contains(s, "urban twin"):
		return "UrbanTwin"
	case strings.Contains(s, "grayscott") || strings.Contains(s, "gray-scott") || strings.Contains(s, "gray scott"):
		return "GrayScott"
	default:
		return strings.TrimSpace(raw)
	}
}

func jsonNum(v any) (float64, string, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return 0, "", false
		}
		return f, n.String(), true
	case float64:
		return n, strconv.FormatFloat(n, 'f', -1, 64), true
	case int:
		return float64(n), strconv.Itoa(n), true
	default:
		return 0, "", false
	}
}

func decodeObject(text string) (map[string]any, bool) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(text)))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func addFact(out *[]CanonicalFact, seen map[string]bool, dataset, model, metric, scope, source string, value any) {
	f, raw, ok := jsonNum(value)
	if !ok || strings.TrimSpace(model) == "" || strings.TrimSpace(metric) == "" {
		return
	}
	dataset = canonicalDataset(dataset)
	key := dataset + "|" + model + "|" + metric
	if seen[key] {
		return
	}
	seen[key] = true
	*out = append(*out, CanonicalFact{
		Dataset: dataset, Model: model, Metric: metric, Value: f, Raw: raw, Scope: scope, Source: source,
	})
}

// BuildCanonicalFactLedger parses the raw benchmark JSON files. It understands
// the shapes used by ThesisLoom experiment bundles:
//   - main_benchmarks.json: datasets -> dataset -> model -> metric -> number
//   - ablation_and_scaling.json: ablation_NS2D_Base / scaling_law / zero_shot_transfer
//
// Unknown JSON shapes are ignored; the ledger never guesses values.
func BuildCanonicalFactLedger(sources []FactSource) CanonicalFactLedger {
	var out CanonicalFactLedger
	var facts []CanonicalFact
	seen := map[string]bool{}
	for _, src := range sources {
		name := strings.TrimSpace(src.Name)
		text := strings.TrimSpace(src.Text)
		if text == "" {
			continue
		}
		low := strings.ToLower(name)
		if strings.Contains(low, "exp_config") || strings.Contains(text, "model_scales:") && strings.Contains(text, "training:") {
			if out.Config == "" && len([]rune(text)) <= 6000 {
				out.Config = text
			}
			continue
		}
		obj, ok := decodeObject(text)
		if !ok {
			continue
		}
		if datasets, ok := obj["datasets"].(map[string]any); ok {
			for dsRaw, modelsAny := range datasets {
				models, ok := modelsAny.(map[string]any)
				if !ok {
					continue
				}
				for model, metricsAny := range models {
					metrics, ok := metricsAny.(map[string]any)
					if !ok {
						continue
					}
					for metric, value := range metrics {
						addFact(&facts, seen, dsRaw, model, metric, "main", name, value)
					}
				}
			}
		}
		if rows, ok := obj["ablation_NS2D_Base"].([]any); ok {
			for _, rowAny := range rows {
				row, ok := rowAny.(map[string]any)
				if !ok {
					continue
				}
				variant, _ := row["variant"].(string)
				for metric, value := range row {
					if metric == "variant" {
						continue
					}
					addFact(&facts, seen, "NS2D", variant, metric, "ablation", name, value)
				}
			}
		}
		if rows, ok := obj["scaling_law"].([]any); ok {
			for _, rowAny := range rows {
				row, ok := rowAny.(map[string]any)
				if !ok {
					continue
				}
				scale, _ := row["scale"].(string)
				for metric, value := range row {
					if metric == "scale" {
						continue
					}
					ds := "ALL"
					cleanMetric := metric
					if strings.HasPrefix(metric, "NS2D_") {
						ds = "NS2D"
						cleanMetric = strings.TrimPrefix(metric, "NS2D_")
					} else if strings.HasPrefix(metric, "Urban_") {
						ds = "UrbanTwin"
						cleanMetric = strings.TrimPrefix(metric, "Urban_")
					}
					addFact(&facts, seen, ds, scale, cleanMetric, "scaling", name, value)
				}
			}
		}
		if transfer, ok := obj["zero_shot_transfer"].(map[string]any); ok {
			for setting, modelsAny := range transfer {
				models, ok := modelsAny.(map[string]any)
				if !ok {
					continue
				}
				ds := "Transfer"
				if strings.Contains(strings.ToLower(setting), "reynolds") {
					ds = "Transfer-Re5e4"
				} else if strings.Contains(strings.ToLower(setting), "resolution") {
					ds = "Transfer-Res512"
				}
				for model, value := range models {
					addFact(&facts, seen, ds, model, "nRMSE", "transfer", name, value)
				}
			}
		}
	}
	sort.SliceStable(facts, func(i, j int) bool {
		a, b := facts[i], facts[j]
		if a.Scope != b.Scope {
			return a.Scope < b.Scope
		}
		if a.Dataset != b.Dataset {
			return a.Dataset < b.Dataset
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		return a.Metric < b.Metric
	})
	out.Facts = facts
	return out
}

// Lookup returns the canonical value for a dataset/model/metric triple.
func (l CanonicalFactLedger) Lookup(dataset, model, metric string) (CanonicalFact, bool) {
	for _, f := range l.Facts {
		if f.Dataset == dataset && f.Model == model && f.Metric == metric {
			return f, true
		}
	}
	return CanonicalFact{}, false
}

func factValueString(f CanonicalFact) string {
	if strings.TrimSpace(f.Raw) != "" {
		return f.Raw
	}
	return strconv.FormatFloat(f.Value, 'f', -1, 64)
}

// RenderPromptBlock renders a compact, deterministic fact table for the writer
// prompt. The wording is intentionally operational rather than advisory: the
// writer is told to copy values from these rows.
func (l CanonicalFactLedger) RenderPromptBlock() string {
	if l.Empty() {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<Canonical_Fact_Ledger>\n")
	sb.WriteString("Machine-extracted from the raw experiment JSON. For every numeric result sentence, copy the exact value from the matching dataset+model+metric row. Never move a value to a different dataset, model, or metric; never reuse a metric's value for another metric. These rows are the source of truth.\n")

	// Main benchmarks, grouped by dataset then model.
	var main []CanonicalFact
	for _, f := range l.Facts {
		if f.Scope == "main" {
			main = append(main, f)
		}
	}
	if len(main) > 0 {
		sb.WriteString("\n### Main benchmarks (3 random seeds; lower is better)\n")
		lastDS := ""
		for _, f := range main {
			if f.Dataset != lastDS {
				sb.WriteString("- " + f.Dataset + ":\n")
				lastDS = f.Dataset
			}
			sb.WriteString(fmt.Sprintf("  - %s: %s=%s\n", f.Model, f.Metric, factValueString(f)))
		}
	}

	var ablation []CanonicalFact
	for _, f := range l.Facts {
		if f.Scope == "ablation" {
			ablation = append(ablation, f)
		}
	}
	if len(ablation) > 0 {
		sb.WriteString("\n### Ablation (NS2D, Base scale)\n")
		byModel := map[string][]CanonicalFact{}
		var order []string
		for _, f := range ablation {
			if _, ok := byModel[f.Model]; !ok {
				order = append(order, f.Model)
			}
			byModel[f.Model] = append(byModel[f.Model], f)
		}
		sort.Strings(order)
		for _, m := range order {
			var parts []string
			for _, f := range byModel[m] {
				parts = append(parts, f.Metric+"="+factValueString(f))
			}
			sb.WriteString(fmt.Sprintf("- %s: %s\n", m, strings.Join(parts, "; ")))
		}
	}

	var scaling []CanonicalFact
	for _, f := range l.Facts {
		if f.Scope == "scaling" {
			scaling = append(scaling, f)
		}
	}
	if len(scaling) > 0 {
		sb.WriteString("\n### Scaling (per scale)\n")
		byModel := map[string][]CanonicalFact{}
		var order []string
		for _, f := range scaling {
			if _, ok := byModel[f.Model]; !ok {
				order = append(order, f.Model)
			}
			byModel[f.Model] = append(byModel[f.Model], f)
		}
		sort.Strings(order)
		for _, m := range order {
			var parts []string
			for _, f := range byModel[m] {
				parts = append(parts, f.Dataset+"_"+f.Metric+"="+factValueString(f))
			}
			sb.WriteString(fmt.Sprintf("- %s: %s\n", m, strings.Join(parts, "; ")))
		}
	}

	var transfer []CanonicalFact
	for _, f := range l.Facts {
		if f.Scope == "transfer" {
			transfer = append(transfer, f)
		}
	}
	if len(transfer) > 0 {
		sb.WriteString("\n### Zero-shot transfer (nRMSE)\n")
		for _, f := range transfer {
			sb.WriteString(fmt.Sprintf("- %s | %s: nRMSE=%s\n", f.Dataset, f.Model, factValueString(f)))
		}
	}
	if strings.TrimSpace(l.Config) != "" {
		sb.WriteString("\n### Training / model config (verbatim excerpt; do not alter numbers)\n")
		sb.WriteString(l.Config)
		sb.WriteString("\n")
	}
	sb.WriteString("</Canonical_Fact_Ledger>")
	return sb.String()
}
