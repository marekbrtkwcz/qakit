package adapter

import (
	"path"

	"github.com/marekbrtkwcz/qakit/assets"
)

type claudeAdapter struct{}

func (claudeAdapter) Name() string { return "claude" }

func (claudeAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := []PlannedFile{
		{
			Path:    "AGENTS.md",
			Content: bundle.AgentsMD,
			Managed: false,
		},
		{
			Path:    "CLAUDE.md",
			Content: []byte("@AGENTS.md\n"),
			Managed: false,
		},
	}

	for _, skill := range bundle.Skills {
		files = appendSkillFiles(files, path.Join(".claude", "skills"), skill)
	}

	for _, agent := range bundle.Agents {
		files = append(files, PlannedFile{
			Path:    path.Join(".claude", "agents", agent.Name+".md"),
			Content: agent.RawContent,
			Managed: true,
		})
	}

	return files, nil
}
