package adapter

import (
	"fmt"
	"path"

	"github.com/marekbrtkwcz/qakit/assets"
)

const copilotInstructionsPointer = "# GitHub Copilot Instructions\n\nFollow the repository rules, domain glossary, quality gates, and legacy exceptions defined in [AGENTS.md](../AGENTS.md).\n"

type copilotAdapter struct{}

func (copilotAdapter) Name() string { return "copilot" }

func (copilotAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)
	files = append(files, PlannedFile{
		Path:    path.Join(".github", "copilot-instructions.md"),
		Content: []byte(copilotInstructionsPointer),
		Managed: false,
	})

	for _, agent := range bundle.Agents {
		content := fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n%s\n",
			agent.Name,
			agent.Description,
			agent.Body,
		)
		files = append(files, PlannedFile{
			Path:    path.Join(".github", "agents", agent.Name+".agent.md"),
			Content: []byte(content),
			Managed: true,
		})
	}

	return files, nil
}
