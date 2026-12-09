package doctor

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ToolSpec defines a binary to check and OS-specific install hints.
type ToolSpec struct {
	Name        string            `json:"name"`
	Binary      string            `json:"binary"`
	Category    string            `json:"category"` // "runtime" or "ai-cli"
	Optional    bool              `json:"optional"`
	InstallHint map[string]string `json:"-"` // goos -> command
}

// CheckResult holds the outcome of checking a single tool.
type CheckResult struct {
	Tool         ToolSpec `json:"tool"`
	Found        bool     `json:"found"`
	ResolvedPath string   `json:"resolvedPath,omitempty"`
	InstallHint  string   `json:"installHint,omitempty"`
}

// LookupFunc matches exec.LookPath for dependency injection in tests.
type LookupFunc func(file string) (string, error)

// DefaultTools returns the standard set of QA runtimes and AI CLIs.
func DefaultTools() []ToolSpec {
	return []ToolSpec{
		{
			Name:     "git",
			Binary:   "git",
			Category: "runtime",
			InstallHint: map[string]string{
				"windows": "winget install --id Git.Git -e",
				"darwin":  "brew install git",
				"linux":   "sudo apt-get install -y git",
			},
		},
		{
			Name:     "go",
			Binary:   "go",
			Category: "runtime",
			InstallHint: map[string]string{
				"windows": "winget install --id GoLang.Go -e",
				"darwin":  "brew install go",
				"linux":   "sudo apt-get install -y golang-go",
			},
		},
		{
			Name:     "node",
			Binary:   "node",
			Category: "runtime",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "winget install --id OpenJS.NodeJS.LTS -e",
				"darwin":  "brew install node",
				"linux":   "curl -fsSL https://deb.nodesource.com/setup_lts.x | sudo -E bash - && sudo apt-get install -y nodejs",
			},
		},
		{
			Name:     "k6",
			Binary:   "k6",
			Category: "runtime",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "winget install --id GrafanaLabs.k6 -e",
				"darwin":  "brew install k6",
				"linux":   "See https://grafana.com/docs/k6/latest/set-up/install-k6/",
			},
		},
		{
			Name:     "agy",
			Binary:   "agy",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "See https://antigravity.google/docs/getting-started",
				"darwin":  "See https://antigravity.google/docs/getting-started",
				"linux":   "See https://antigravity.google/docs/getting-started",
			},
		},
		{
			Name:     "claude",
			Binary:   "claude",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "npm install -g @anthropic-ai/claude-code",
				"darwin":  "npm install -g @anthropic-ai/claude-code",
				"linux":   "npm install -g @anthropic-ai/claude-code",
			},
		},
		{
			Name:     "gemini",
			Binary:   "gemini",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "npm install -g @google/gemini-cli",
				"darwin":  "npm install -g @google/gemini-cli",
				"linux":   "npm install -g @google/gemini-cli",
			},
		},
		{
			Name:     "vibe",
			Binary:   "vibe",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "uv tool install mistral-vibe  (or: pip install mistral-vibe)",
				"darwin":  "uv tool install mistral-vibe  (or: pip install mistral-vibe)",
				"linux":   "uv tool install mistral-vibe  (or: pip install mistral-vibe)",
			},
		},
		{
			Name:     "codex",
			Binary:   "codex",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "npm install -g @openai/codex",
				"darwin":  "npm install -g @openai/codex",
				"linux":   "npm install -g @openai/codex",
			},
		},
	}
}

// Run checks the requested tool names (or all defaults if names is empty).
func Run(names []string, goos string, lookup LookupFunc) ([]CheckResult, error) {
	if goos == "" {
		goos = runtime.GOOS
	}
	if lookup == nil {
		lookup = exec.LookPath
	}

	catalog := map[string]ToolSpec{}
	defaults := DefaultTools()
	for _, t := range defaults {
		catalog[t.Name] = t
	}

	var specs []ToolSpec
	if len(names) == 0 {
		specs = defaults
	} else {
		for _, raw := range names {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" {
				continue
			}
			spec, ok := catalog[name]
			if !ok {
				return nil, fmt.Errorf("unknown tool %q (known: git, go, node, k6, agy, claude, gemini, vibe, codex)", name)
			}
			specs = append(specs, spec)
		}
	}

	results := make([]CheckResult, 0, len(specs))
	for _, spec := range specs {
		resolved, err := lookup(spec.Binary)
		hint := spec.InstallHint[goos]
		if hint == "" {
			hint = spec.InstallHint["linux"]
		}
		results = append(results, CheckResult{
			Tool:         spec,
			Found:        err == nil,
			ResolvedPath: resolved,
			InstallHint:  hint,
		})
	}
	return results, nil
}
