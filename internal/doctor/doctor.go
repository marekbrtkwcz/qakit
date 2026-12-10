package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// probeMCP executes a lightweight MCP stdio handshake against the resolved qakit binary.
// Overridable in tests for deterministic unit testing.
var probeMCP = defaultProbeMCP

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
			Optional: true,
			InstallHint: map[string]string{
				"windows": "winget install --id GoLang.Go -e",
				"darwin":  "brew install go",
				"linux":   "sudo apt-get install -y golang-go",
			},
		},
		{
			Name:     "golangci-lint",
			Binary:   "golangci-lint",
			Category: "runtime",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest",
				"darwin":  "brew install golangci-lint",
				"linux":   "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest",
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
		{
			Name:     "mcp",
			Binary:   "qakit",
			Category: "mcp",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest (ensure qakit is in PATH for .mcp.json)",
				"darwin":  "go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest (ensure qakit is in PATH for .mcp.json)",
				"linux":   "go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest (ensure qakit is in PATH for .mcp.json)",
			},
		},
	}
}

// ToolNames returns the list of supported doctor tool names in catalog order.
func ToolNames() []string {
	defaults := DefaultTools()
	names := make([]string, 0, len(defaults))
	for _, t := range defaults {
		names = append(names, t.Name)
	}
	return names
}

// Run checks the requested tool names (or all defaults if names is empty).
func Run(names []string, goos string, lookup LookupFunc) ([]CheckResult, error) {
	return runWithRequired(names, nil, goos, lookup)
}

// RunForDir checks tools and, when dir contains a .qakit.json manifest, promotes
// the runtimes required by that preset and attached modules from optional to required.
func RunForDir(names []string, dir, goos string, lookup LookupFunc) ([]CheckResult, *manifest.Manifest, error) {
	var loaded *manifest.Manifest
	var required map[string]bool
	if strings.TrimSpace(dir) != "" {
		m, err := manifest.Load(dir)
		if err == nil {
			loaded = &m
			required = requiredToolsForManifest(m)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("load %s: %w", manifest.FileName, err)
		}
	}
	results, err := runWithRequired(names, required, goos, lookup)
	return results, loaded, err
}

func requiredToolsForManifest(m manifest.Manifest) map[string]bool {
	req := map[string]bool{"git": true}
	switch strings.ToLower(strings.TrimSpace(m.Preset)) {
	case "go-api":
		req["go"] = true
	case "web-e2e", "api-only":
		req["node"] = true
	case "perf-k6":
		req["k6"] = true
		req["node"] = true
	}
	for _, mod := range m.Modules {
		if strings.ToLower(strings.TrimSpace(mod)) == "mcp-config" {
			req["mcp"] = true
		}
	}
	return req
}

func runWithRequired(names []string, required map[string]bool, goos string, lookup LookupFunc) ([]CheckResult, error) {
	if goos == "" {
		goos = runtime.GOOS
	}
	if lookup == nil {
		lookup = exec.LookPath
	}

	catalog := map[string]ToolSpec{}
	defaults := DefaultTools()
	knownNames := make([]string, 0, len(defaults))
	for i := range defaults {
		if required[defaults[i].Name] {
			defaults[i].Optional = false
		}
		catalog[defaults[i].Name] = defaults[i]
		knownNames = append(knownNames, defaults[i].Name)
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
				return nil, fmt.Errorf("unknown tool %q (known: %s)", name, strings.Join(knownNames, ", "))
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
		found := err == nil
		if found && spec.Name == "mcp" {
			if probeErr := probeMCP(resolved); probeErr != nil {
				found = false
				hint = fmt.Sprintf("MCP stdio self-test failed (%v); reinstall or check %s in PATH", probeErr, resolved)
			} else {
				resolved += " (mcp stdio ok)"
			}
		}
		results = append(results, CheckResult{
			Tool:         spec,
			Found:        found,
			ResolvedPath: resolved,
			InstallHint:  hint,
		})
	}
	return results, nil
}

func defaultProbeMCP(binPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binPath, "mcp")
	cmd.Stdin = strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"qakit-doctor","version":"1.0"}}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	out := stdout.String()
	if !strings.Contains(out, `"name":"qakit"`) || !strings.Contains(out, `"qakit_status"`) {
		return fmt.Errorf("unexpected MCP response")
	}
	return nil
}
