package adapter

import (
	"fmt"
	"path"

	"github.com/marekbrtkwcz/qakit/assets"
)

type opencodeAdapter struct{}

func (opencodeAdapter) Name() string { return "opencode" }

var opencodePermNames = map[string]string{
	"Read":  "read",
	"Grep":  "grep",
	"Glob":  "glob",
	"Edit":  "edit",
	"Write": "edit",
	"Bash":  "bash",
}

func opencodePermissionsFor(agent assets.Agent) (denyAll bool, allows []string, denies []string, hasPerms bool) {
	if len(agent.Tools) > 0 {
		blocked := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			if p, ok := opencodePermNames[n]; ok {
				blocked[p] = true
			}
		}
		seen := make(map[string]bool, len(agent.Tools))
		for _, n := range agent.Tools {
			p, ok := opencodePermNames[n]
			if !ok || blocked[p] || seen[p] {
				continue
			}
			seen[p] = true
			allows = append(allows, p)
		}
		return true, allows, nil, true
	}

	if len(agent.DisallowedTools) > 0 {
		seen := make(map[string]bool, len(agent.DisallowedTools))
		for _, n := range agent.DisallowedTools {
			p, ok := opencodePermNames[n]
			if !ok || seen[p] {
				continue
			}
			seen[p] = true
			denies = append(denies, p)
		}
		if len(denies) > 0 {
			return false, nil, denies, true
		}
	}

	return false, nil, nil, false
}

func (opencodeAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := []PlannedFile{
		{
			Path:    "AGENTS.md",
			Content: bundle.AgentsMD,
			Managed: false,
		},
	}

	for _, skill := range bundle.Skills {
		files = append(files, PlannedFile{
			Path:    path.Join(".opencode", "skills", skill.Name, "SKILL.md"),
			Content: skill.RawContent,
			Managed: true,
		})
	}

	for _, agent := range bundle.Agents {
		frontmatter := fmt.Sprintf("---\nname: %s\ndescription: %q\nmode: subagent\n", agent.Name, agent.Description)
		if denyAll, allows, denies, hasPerms := opencodePermissionsFor(agent); hasPerms {
			frontmatter += "permission:\n"
			if denyAll {
				frontmatter += "  \"*\": deny\n"
				for _, p := range allows {
					frontmatter += fmt.Sprintf("  %s: allow\n", p)
				}
			} else {
				for _, p := range denies {
					frontmatter += fmt.Sprintf("  %s: deny\n", p)
				}
			}
		}
		content := frontmatter + "---\n\n" + agent.Body + "\n"
		files = append(files, PlannedFile{
			Path:    path.Join(".opencode", "agents", agent.Name+".md"),
			Content: []byte(content),
			Managed: true,
		})
	}

	return files, nil
}
