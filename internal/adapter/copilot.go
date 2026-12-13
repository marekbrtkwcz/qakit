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

// copilotAllTools is the ordered universe of Copilot tool aliases used when
// translating a disallowedTools denylist into a positive allowlist.
var copilotAllTools = []string{"read", "search", "edit", "execute", "todo"}

// copilotToolsFor translates Claude-style role restrictions into a Copilot tools
// allowlist. A positive tools list maps directly; a disallowedTools list becomes
// its complement against copilotAllTools.
func copilotToolsFor(agent assets.Agent) ([]string, bool) {
	seen := map[string]bool{}
	out := make([]string, 0, len(copilotAllTools))
	add := func(names ...string) {
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(agent.Tools) > 0 {
		blocked := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			if v, ok := copilotToolNames[n]; ok {
				blocked[v] = true
			}
		}
		for _, n := range agent.Tools {
			if v, ok := copilotToolNames[n]; ok && !blocked[v] {
				add(v)
			}
		}
		return out, true
	}
	if len(agent.DisallowedTools) > 0 {
		blocked := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			if v, ok := copilotToolNames[n]; ok {
				blocked[v] = true
			}
		}
		for _, t := range copilotAllTools {
			if !blocked[t] {
				add(t)
			}
		}
		return out, true
	}
	return nil, false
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
		if tools, restricted := copilotToolsFor(agent); restricted {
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
