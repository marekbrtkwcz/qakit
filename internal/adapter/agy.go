package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type agyAdapter struct{}

func (agyAdapter) Name() string { return "agy" }

func (agyAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	return agentsWithRoleFiles(bundle), nil
}
