package adapter

import (
	"github.com/marekbrtkwcz/qakit/assets"
)

type geminiAdapter struct{}

func (geminiAdapter) Name() string { return "gemini" }

func (geminiAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := agentsWithRoleFiles(bundle)
	files = append(files, PlannedFile{
		Path:    "GEMINI.md",
		Content: []byte("@./AGENTS.md\n"),
		Managed: false,
	})
	return files, nil
}
