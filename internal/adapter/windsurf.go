package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type windsurfAdapter struct{}

func (windsurfAdapter) Name() string { return "windsurf" }

// Render emits only the shared layout: Windsurf (Cascade) loads a root
// `AGENTS.md` as always-on context with no frontmatter, and reads the legacy
// `.windsurfrules` plus `.windsurf/rules/*.md` (trigger: always_on|manual|
// model_decision|glob) in addition. A `.windsurf/rules/` file would duplicate a
// context window that is already budgeted per rule, so the adapter keeps the
// single `AGENTS.md` source and its shared skills.
func (windsurfAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	return sharedAgentsFiles(bundle), nil
}
