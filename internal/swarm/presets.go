package swarm

import "strings"

const (
	PresetZhThesis  = "zh_thesis"
	PresetZhJournal = "zh_journal"
	PresetEnIEEE    = "en_ieee"
	PresetBlank     = "blank"
)

type presetSpec struct {
	Language      string
	TargetVenue   string
	CitationStyle string
	TemplateID    string
	Sections      []presetSection
}

type presetSection struct {
	ID    string
	Title string
}

func specForPreset(preset string) (presetSpec, bool) {
	switch strings.TrimSpace(preset) {
	case PresetZhThesis:
		return presetSpec{
			Language: "Chinese", TargetVenue: "中文学位论文", CitationStyle: "GB/T 7714",
			TemplateID: "tpl_cn_journal",
			Sections: []presetSection{
				{"abstract", "摘要"}, {"intro", "1 引言"}, {"related", "2 相关工作"},
				{"method", "3 方法"}, {"experiments", "4 实验与结果"},
				{"discussion", "5 讨论与局限"}, {"conclusion", "6 结论"},
			},
		}, true
	case PresetZhJournal:
		return presetSpec{
			Language: "Chinese", TargetVenue: "中文核心期刊", CitationStyle: "GB/T 7714",
			TemplateID: "tpl_cn_journal",
			Sections: []presetSection{
				{"abstract", "摘要"}, {"intro", "1 引言"}, {"related", "2 相关工作"},
				{"method", "3 方法"}, {"experiments", "4 实验与分析"},
				{"discussion", "5 讨论"}, {"conclusion", "6 结论"},
			},
		}, true
	case PresetEnIEEE:
		return presetSpec{
			Language: "English", TargetVenue: "IEEE Transactions", CitationStyle: "IEEE",
			TemplateID: "tpl_ieee_trans",
			Sections: []presetSection{
				{"abstract", "Abstract"}, {"intro", "1. Introduction"}, {"related", "2. Related Work"},
				{"method", "3. Method"}, {"experiments", "4. Experiments and Results"},
				{"discussion", "5. Discussion and Limitations"}, {"conclusion", "6. Conclusion"},
			},
		}, true
	case PresetBlank:
		return presetSpec{Language: "Chinese"}, true
	default:
		return presetSpec{}, false
	}
}

func defaultSectionsForPreset(preset string) []SectionDoc {
	if strings.TrimSpace(preset) == "" {
		return defaultSections()
	}
	spec, ok := specForPreset(preset)
	if !ok {
		return defaultSections()
	}
	if len(spec.Sections) == 0 {
		return []SectionDoc{}
	}
	now := nowISO()
	out := make([]SectionDoc, 0, len(spec.Sections))
	for i, s := range spec.Sections {
		out = append(out, SectionDoc{
			ID: s.ID, Title: s.Title, Order: i + 1, Status: "empty", UpdatedAt: now,
		})
	}
	return out
}

func applyPresetToBlackboard(bb *Blackboard, preset string) {
	spec, ok := specForPreset(preset)
	if !ok || bb == nil {
		return
	}
	if strings.TrimSpace(spec.Language) != "" {
		bb.ProfileOverride.Language = spec.Language
	}
	if strings.TrimSpace(spec.TargetVenue) != "" {
		bb.ProfileOverride.TargetVenue = spec.TargetVenue
		bb.Metadata.TargetVenue = spec.TargetVenue
	}
	if strings.TrimSpace(spec.CitationStyle) != "" {
		bb.ProfileOverride.CitationStyle = spec.CitationStyle
	}
	if strings.TrimSpace(spec.TemplateID) != "" {
		bb.Metadata.SelectedTemplateID = spec.TemplateID
	}
}
