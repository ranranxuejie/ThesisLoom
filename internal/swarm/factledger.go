package swarm

import (
	"strings"

	"thesisloom/internal/attach"
	"thesisloom/internal/verify"
)

// BuildProjectCanonicalLedger deterministically extracts numeric benchmark
// facts from the project's active source attachments. It makes no model call.
func BuildProjectCanonicalLedger(slug string, bb *Blackboard) verify.CanonicalFactLedger {
	var sources []verify.FactSource
	if bb != nil && strings.TrimSpace(bb.RawMaterials) != "" {
		sources = append(sources, verify.FactSource{Name: "raw_materials", Text: bb.RawMaterials})
	}
	if strings.TrimSpace(slug) == "" {
		return verify.BuildCanonicalFactLedger(sources)
	}
	store := attach.NewStore(slug)
	active := map[string]bool{}
	if bb != nil {
		for _, id := range bb.ActiveAttachments {
			active[id] = true
		}
	}
	for _, a := range store.List() {
		if len(active) > 0 && !active[a.ID] {
			continue
		}
		if a.Kind == "bib" {
			continue
		}
		text := strings.TrimSpace(store.ReadText(a))
		if text == "" {
			continue
		}
		sources = append(sources, verify.FactSource{Name: a.Name, Text: text})
	}
	return verify.BuildCanonicalFactLedger(sources)
}
