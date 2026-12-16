package thesisloom

import "embed"

//go:embed all:desktop_ui/dist
var EmbeddedDist embed.FS

//go:embed all:inputs/guidance
var EmbeddedGuidance embed.FS

//go:embed all:inputs/review
var EmbeddedReview embed.FS

//go:embed inputs/inputs.json inputs/existing_material.md inputs/existing_sections.md inputs/related_works.md inputs/revision_requests.md
var EmbeddedInputTemplates embed.FS
