package adapter

import (
	"fmt"
	"path"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
)

const copilotInstructionsPointer = "# GitHub Copilot Instructions\n\nFollow the repository rules, domain glossary, quality gates, and legacy exceptions defined in [AGENTS.md](../AGENTS.md).\n"

type copilotAdapter struct{}

func (copilotAdapter) Name() string { return "copilot" }

// copilotToolNames maps Claude-style tool names to GitHub Copilot tool aliases.
// Copilot's `tools` frontmatter is a positive allowlist; unknown names are ignored.
var copilotToolNames = map[string]string{
	"Read":      "read",
	"Grep":      "search",
	"Glob":      "search",
	"Edit":      "edit",
	"Write":     "edit",
	"Bash":      "execute",
	"TodoWrite": "todo",
}

// copilotToolsFor translates Claude-style role restrictions into a Copilot tools
// allowlist. A positive tools list maps directly; a disallowedTools list becomes
// the complement: the standard non-editing tools (read, search, execute, todo).
func copilotToolsFor(agent assets.Agent) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	add := func(names ...string) {
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(agent.Tools) > 0 {
		for _, n := range agent.Tools {
			if v, ok := copilotToolNames[n]; ok {
				add(v)
			}
		}
		return out
	}
	if len(agent.DisallowedTools) > 0 {
		// Complement allowlist: everything except edit tools keeps read-only roles
		// able to run quality gates while staying unable to modify files.
		add("read", "search", "execute", "todo")
		return out
	}
	return nil
}

func (copilotAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)
	files = append(files, PlannedFile{
		Path:    path.Join(".github", "copilot-instructions.md"),
		Content: []byte(copilotInstructionsPointer),
		Managed: false,
	})

	for _, agent := range bundle.Agents {
		frontmatter := fmt.Sprintf("---\nname: %s\ndescription: %q\n", agent.Name, agent.Description)
		if tools := copilotToolsFor(agent); len(tools) > 0 {
			quoted := make([]string, 0, len(tools))
			for _, t := range tools {
				quoted = append(quoted, fmt.Sprintf("%q", t))
			}
			frontmatter += fmt.Sprintf("tools: [%s]\n", strings.Join(quoted, ", "))
		}
		content := frontmatter + "---\n\n" + agent.Body + "\n"
		files = append(files, PlannedFile{
			Path:    path.Join(".github", "agents", agent.Name+".agent.md"),
			Content: []byte(content),
			Managed: true,
		})
	}

	return files, nil
}
