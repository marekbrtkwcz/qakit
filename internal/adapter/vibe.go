package adapter

import (
	"fmt"
	"path"

	"github.com/marekbrtkwcz/qakit/assets"
)

type vibeAdapter struct{}

func (vibeAdapter) Name() string { return "vibe" }

func (vibeAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)

	for _, agent := range bundle.Agents {
		promptRel := path.Join(".vibe", "prompts", agent.Name+".md")
		files = append(files, PlannedFile{
			Path:    promptRel,
			Content: []byte(agent.Body + "\n"),
			Managed: true,
		})

		tomlContent := fmt.Sprintf(
			"agent_type = \"agent\"\ndescription = %q\nsystem_prompt_id = %q\n",
			agent.Description,
			agent.Name,
		)
		files = append(files, PlannedFile{
			Path:    path.Join(".vibe", "agents", agent.Name+".toml"),
			Content: []byte(tomlContent),
			Managed: true,
		})
	}

	return files, nil
}
