package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type zedAdapter struct{}

func (zedAdapter) Name() string { return "zed" }

// Render emits only the shared layout: Zed's agent reads exactly one project
// instruction file and picks the first match of `.rules`, `.cursorrules`,
// `.windsurfrules`, `.clinerules`, `.github/copilot-instructions.md`, `AGENT.md`,
// `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`. Emitting `.rules` would therefore shadow
// `AGENTS.md` and split the single source of truth, so the adapter relies on
// `AGENTS.md` and keeps the pipeline roles invocable as skills under
// `.agents/skills/` (Zed supports skills by name).
func (zedAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	return agentsWithRoleFiles(bundle), nil
}
