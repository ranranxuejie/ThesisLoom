package publish

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type ConsistencyIssue struct {
	MetricHint  string   `json:"metric_hint"`
	Occurrences []string `json:"occurrences"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"` // warning | info
}

var pctPattern = regexp.MustCompile(`([A-Za-z0-9_\p{Han}]{2,16})\s*(?:=|is|of|为|达到|提升)?\s*(\d+(?:\.\d+)?%)`)

func AuditNumericConsistency(sections map[string]string, rawMaterials string) []ConsistencyIssue {
	metricVals := make(map[string]map[string][]string)

	scan := func(label, text string) {
		matches := pctPattern.FindAllStringSubmatch(text, -1)
		for _, m := range matches {
			key := strings.ToLower(strings.TrimSpace(m[1]))
			val := strings.TrimSpace(m[2])
			if key == "" || val == "" {
				continue
			}
			if metricVals[key] == nil {
				metricVals[key] = make(map[string][]string)
			}
			metricVals[key][val] = appendUnique(metricVals[key][val], label)
		}
	}

	if strings.TrimSpace(rawMaterials) != "" {
		scan("raw_materials", rawMaterials)
	}
	var secIDs []string
	for id := range sections {
		secIDs = append(secIDs, id)
	}
	sort.Strings(secIDs)
	for _, id := range secIDs {
		scan(id, sections[id])
	}

	var issues []ConsistencyIssue
	for key, valMap := range metricVals {
		if len(valMap) <= 1 {
			continue
		}
		var occs []string
		for val, locs := range valMap {
			occs = append(occs, fmt.Sprintf("%s (%s)", val, strings.Join(locs, ", ")))
		}
		sort.Strings(occs)
		sev := "info"
		if _, hasRaw := valMap[firstRawValue(valMap)]; hasRaw && len(valMap) > 1 {
			sev = "warning"
		}
		issues = append(issues, ConsistencyIssue{
			MetricHint:  key,
			Occurrences: occs,
			Description: fmt.Sprintf("Metric/term %q appears with differing percentage values across manuscript/raw results; verify against user raw materials.", key),
			Severity:    sev,
		})
	}
	return issues
}

func firstRawValue(valMap map[string][]string) string {
	for val, locs := range valMap {
		for _, l := range locs {
			if l == "raw_materials" {
				return val
			}
		}
	}
	return ""
}

func appendUnique(list []string, v string) []string {
	for _, item := range list {
		if item == v {
			return list
		}
	}
	return append(list, v)
}
