package adapter

import (
	"fmt"
	"path"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
)

type vibeAdapter struct{}

func (vibeAdapter) Name() string { return "vibe" }

// vibeToolNames maps Claude-style tool names to Mistral Vibe tool names.
// Vibe ships a native read-only grep tool, so Grep maps to it directly. Glob
// has no native equivalent and falls back to bash — but bash can also write
// files, so a read-only role (no Bash in its allowlist) drops Glob instead of
// losing its read-only guarantee.
var vibeToolNames = map[string]string{
	"Read":  "read_file",
	"Grep":  "grep",
	"Glob":  "bash",
	"Edit":  "edit",
	"Write": "write_file",
	"Bash":  "bash",
}

// vibeToolList translates Claude-style tool names into deduplicated Vibe tool names.
func vibeToolList(names []string) []string {
	hasBash := false
	for _, n := range names {
		if n == "Bash" {
			hasBash = true
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if !hasBash && n == "Glob" {
			// Read-only role: bash would let it modify files. Omit Glob.
			continue
		}
		if v, ok := vibeToolNames[n]; ok && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// tomlStringArray renders a TOML string array like ["a", "b"].
func tomlStringArray(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		quoted = append(quoted, fmt.Sprintf("%q", item))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func (vibeAdapter) Render(bundle assets.CoreBundle) ([]PlannedFile, error) {
	files := sharedAgentsFiles(bundle)

	for _, agent := range bundle.Agents {
		promptRel := path.Join(".vibe", "prompts", agent.Name+".md")
		files = append(files, PlannedFile{
			Path:    promptRel,
			Content: []byte(agent.Body + "\n"),
			Managed: true,
		})

		toml := fmt.Sprintf("agent_type = %q\ndescription = %q\nsystem_prompt_id = %q\n",
			"agent", agent.Description, agent.Name)
		// Translate Claude-style tool restrictions so read-only roles stay read-only in Vibe.
		// Fail closed when an explicit tools allowlist maps to no Vibe tools (enabled_tools = []).
		if len(agent.Tools) > 0 {
			enabled := vibeToolList(agent.Tools)
			toml += fmt.Sprintf("enabled_tools = %s\n", tomlStringArray(enabled))
		}
		if disabled := vibeToolList(agent.DisallowedTools); len(disabled) > 0 {
			toml += fmt.Sprintf("disabled_tools = %s\n", tomlStringArray(disabled))
		}
		files = append(files, PlannedFile{
			Path:    path.Join(".vibe", "agents", agent.Name+".toml"),
			Content: []byte(toml),
			Managed: true,
		})
	}

	return files, nil
}
