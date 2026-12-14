package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type clineAdapter struct{}

func (clineAdapter) Name() string { return "cline" }

// Render emits only the shared layout: Cline merges every `.md`/`.txt` file in
// `.clinerules/` (or `.cline/rules/`) into one rule set and also picks up
// `AGENTS.md`, `.cursorrules`, and `.windsurfrules`. A `.clinerules/qakit.md`
// pointer would duplicate the same rules in a second place, so the adapter keeps
// `AGENTS.md` as the source and stores nothing client-specific. Cline is a VS
// Code/JetBrains extension, so `qakit doctor` has no binary to probe for it.
func (clineAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	return sharedAgentsFiles(bundle), nil
}
