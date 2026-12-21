package api

import (
	"strings"

	"thesisloom/internal/swarm"
)

var projectPresets = map[string]string{
	swarm.PresetZhThesis:  "zh",
	swarm.PresetZhJournal: "zh",
	swarm.PresetEnIEEE:    "en",
	swarm.PresetBlank:     "zh",
}

// writeProjectPreset stores the chosen preset in inputs.json. The blackboard is
// bootstrapped lazily on first workspace load, where the preset becomes the
// section skeleton, language, venue and export template defaults.
func writeProjectPreset(slug, preset string) {
	preset = strings.TrimSpace(preset)
	language, ok := projectPresets[preset]
	if !ok {
		return
	}
	inputs := readProjectRuntimeInputsMap(slug)
	inputs["paper_preset"] = preset
	inputs["language"] = language
	_ = swarm.WriteProjectInputsConfig(slug, inputs)
}
