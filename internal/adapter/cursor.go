package adapter

import (
	"fmt"
	"path"

	"github.com/marekbrtkwcz/qakit/assets"
)

type cursorAdapter struct{}

func (cursorAdapter) Name() string { return "cursor" }

// cursorReadOnly reports whether a role should run with `readonly: true` in Cursor.
// Explicit tool allowlists fail closed unless Edit, Write, or Bash remains allowed.
func cursorReadOnly(agent assets.Agent) bool {
	if len(agent.Tools) > 0 {
		blocked := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			blocked[n] = true
		}
		for _, n := range agent.Tools {
			if blocked[n] {
				continue
			}
			if n == "Edit" || n == "Write" || n == "Bash" {
				return false
			}
		}
		return true
	}
	if len(agent.DisallowedTools) > 0 {
		blocked := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			blocked[n] = true
		}
		return blocked["Edit"] && blocked["Write"]
	}
	return false
}

func (cursorAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)

	for _, agent := range bundle.Agents {
		frontmatter := fmt.Sprintf("---\nname: %s\ndescription: %q\n", agent.Name, agent.Description)
		if cursorReadOnly(agent) {
			frontmatter += "readonly: true\n"
		}
		content := frontmatter + "---\n\n" + agent.Body + "\n"
		files = append(files, PlannedFile{
			Path:    path.Join(".cursor", "agents", agent.Name+".md"),
			Content: []byte(content),
			Managed: true,
		})
	}

	return files, nil
}
