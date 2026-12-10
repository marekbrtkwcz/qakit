package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type codexAdapter struct{}

func (codexAdapter) Name() string { return "codex" }

func (codexAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	return agentsWithRoleFiles(bundle), nil
}
