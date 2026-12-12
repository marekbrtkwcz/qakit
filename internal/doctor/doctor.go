package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/pyenv"
	"github.com/marekbrtkwcz/qakit/internal/version"
)

// defaultProbeTimeout bounds a single tool probe.
const defaultProbeTimeout = 5 * time.Second

// probeFuncs injects version and MCP probes without package-level mutable state.
type probeFuncs struct {
	version func(binary, flag string) string
	mcp     func(binPath string) error
}

func (p probeFuncs) withDefaults() probeFuncs {
	if p.version == nil {
		p.version = defaultProbeVersion
	}
	if p.mcp == nil {
		p.mcp = defaultProbeMCP
	}
	return p
}

// ToolSpec defines a binary to check and OS-specific install hints.
type ToolSpec struct {
	Name     string `json:"name"`
	Binary   string `json:"binary"`
	Category string `json:"category"` // "runtime" or "ai-cli"
	Optional bool   `json:"optional"`
	// VersionCommand probes the installed version (e.g. "--version"); empty skips the probe.
	VersionCommand string `json:"versionCommand,omitempty"`
	// MinVersion is the lowest acceptable version for required checks (e.g. "23.6").
	MinVersion  string            `json:"minVersion,omitempty"`
	InstallHint map[string]string `json:"-"` // goos -> command
}

// CheckResult holds the outcome of checking a single tool.
type CheckResult struct {
	Tool         ToolSpec `json:"tool"`
	Found        bool     `json:"found"`
	ResolvedPath string   `json:"resolvedPath,omitempty"`
	InstallHint  string   `json:"installHint,omitempty"`
	// Version is the probed version string ("" when no probe ran or it failed).
	Version string `json:"version,omitempty"`
	// VersionOK is false when the tool was found but is older than MinVersion.
	VersionOK bool `json:"versionOK"`
}

// Satisfied reports whether the tool can be used for required work:
// found and, when a minimum version is set, not older than it.
func (r CheckResult) Satisfied() bool {
	return r.Found && r.VersionOK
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
			// Node 20.19 is the floor for the Node presets: current Vite
			// releases require >=20.19 (tsc/Playwright/k6 tooling work on 18,
			// but the bundled Vite does not). The api-only preset raises this
			// to 23.6, which runs native TypeScript test files (node --test
			// *.ts) without flags.
			VersionCommand: "--version",
			MinVersion:     "20.19",
			InstallHint: map[string]string{
				"windows": "winget install --id OpenJS.NodeJS.LTS -e",
				"darwin":  "brew install node",
				"linux":   "curl -fsSL https://deb.nodesource.com/setup_lts.x | sudo -E bash - && sudo apt-get install -y nodejs",
			},
		},
		{
			Name:           "python",
			Binary:         "python3",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			MinVersion:     "3.11",
			InstallHint: map[string]string{
				"windows": "winget install --id Python.Python.3.12 -e",
				"darwin":  "brew install python",
				"linux":   "sudo apt-get install -y python3 python3-venv",
			},
		},
		{
			// Required for python-pytest projects locked with uv.lock: verify
			// runs ruff/mypy/pytest through `uv run --frozen`.
			Name:           "uv",
			Binary:         "uv",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "winget install --id astral-sh.uv -e",
				"darwin":  "brew install uv",
				"linux":   "curl -LsSf https://astral.sh/uv/install.sh | sh",
			},
		},
		{
			// Required for python-pytest projects locked with poetry.lock:
			// verify runs ruff/mypy/pytest through `poetry run`.
			Name:     "poetry",
			Binary:   "poetry",
			Category: "runtime",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "pipx install poetry",
				"darwin":  "pipx install poetry",
				"linux":   "pipx install poetry",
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
			Name:     "copilot",
			Binary:   "copilot",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "See https://docs.github.com/en/copilot/reference/custom-agents-configuration (Copilot CLI in preview; VS Code has Copilot built in)",
				"darwin":  "See https://docs.github.com/en/copilot/reference/custom-agents-configuration (Copilot CLI in preview; VS Code has Copilot built in)",
				"linux":   "See https://docs.github.com/en/copilot/reference/custom-agents-configuration (Copilot CLI in preview; VS Code has Copilot built in)",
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
	return runWithRequired(names, nil, nil, goos, lookup, probeFuncs{})
}

// RunForDir checks tools and, when dir contains a .qakit.json manifest, promotes
// the runtimes required by that preset and attached modules from optional to required.
func RunForDir(names []string, dir, goos string, lookup LookupFunc) ([]CheckResult, *manifest.Manifest, error) {
	return runForDirWithProbes(names, dir, goos, lookup, probeFuncs{})
}

func runForDirWithProbes(names []string, dir, goos string, lookup LookupFunc, p probeFuncs) ([]CheckResult, *manifest.Manifest, error) {
	var loaded *manifest.Manifest
	var required map[string]bool
	var minOverrides map[string]string
	if strings.TrimSpace(dir) != "" {
		m, err := manifest.Load(dir)
		if err == nil {
			loaded = &m
			required, minOverrides = requiredToolsForManifest(m)
			if strings.EqualFold(strings.TrimSpace(m.Preset), "python-pytest") {
				// The project is locked with uv or Poetry: verify runs its
				// tools through that manager, so it is required here.
				if mgr := pyenv.LockfileManager(dir); mgr != "" {
					required[string(mgr)] = true
				}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("load %s: %w", manifest.FileName, err)
		}
	}
	results, err := runWithRequired(names, required, minOverrides, goos, lookup, p)
	return results, loaded, err
}

func requiredToolsForManifest(m manifest.Manifest) (map[string]bool, map[string]string) {
	tools, minOverrides := RequiredToolsForPreset(m.Preset)
	req := make(map[string]bool, len(tools)+1)
	for _, t := range tools {
		req[t] = true
	}
	for _, mod := range m.Modules {
		if strings.ToLower(strings.TrimSpace(mod)) == "mcp-config" {
			req["mcp"] = true
		}
	}
	return req, minOverrides
}

// RequiredToolsForPreset returns the tools a preset needs (sorted) and the
// minimum versions that override a tool's default floor. It is the single
// source of truth for preset requirements: doctor checks them and
// `qakit list --verbose` displays them.
func RequiredToolsForPreset(preset string) ([]string, map[string]string) {
	tools := []string{"git"}
	var minOverrides map[string]string
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "go-api":
		tools = append(tools, "go")
	case "python-pytest":
		tools = append(tools, "python")
	case "api-only":
		tools = append(tools, "node")
		// Only api-only runs native TypeScript test files (node --test *.ts),
		// which needs Node 23.6+. The other Node presets stay on the 20.19 floor.
		minOverrides = map[string]string{"node": "23.6"}
	case "web-e2e", "vitest", "pact", "llm-evals", "qa-tooling":
		tools = append(tools, "node")
	case "perf-k6":
		tools = append(tools, "k6", "node")
	}
	return tools, minOverrides
}

func runWithRequired(names []string, required map[string]bool, minOverrides map[string]string, goos string, lookup LookupFunc, p probeFuncs) ([]CheckResult, error) {
	p = p.withDefaults()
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
			// A preset can raise a tool's minimum version above the catalog default.
			if min, ok := minOverrides[defaults[i].Name]; ok {
				defaults[i].MinVersion = min
			}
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
		probeBin := spec.Binary
		resolved, err := lookup(probeBin)
		if err != nil && spec.Name == "python" {
			// Windows (and some Linux setups) expose Python as "python" instead of "python3".
			if alt, altErr := lookup("python"); altErr == nil {
				probeBin = "python"
				resolved, err = alt, nil
			}
		}
		hint := spec.InstallHint[goos]
		if hint == "" {
			hint = spec.InstallHint["linux"]
		}
		found := err == nil
		if found && spec.Name == "mcp" {
			if probeErr := p.mcp(resolved); probeErr != nil {
				found = false
				hint = fmt.Sprintf("MCP stdio self-test failed (%v); reinstall or check %s in PATH", probeErr, resolved)
			} else {
				resolved += " (mcp stdio ok)"
			}
		}
		probedVersion := ""
		versionOK := true
		if found && spec.VersionCommand != "" {
			if v := p.version(probeBin, spec.VersionCommand); v != "" {
				probedVersion = v
				if spec.MinVersion != "" && !version.AtLeast(v, spec.MinVersion) {
					versionOK = false
					hint = fmt.Sprintf("%s found as %s but %s+ is required; upgrade it", probeBin, v, spec.MinVersion)
				}
			}
		}
		results = append(results, CheckResult{
			Tool:         spec,
			Found:        found,
			ResolvedPath: resolved,
			InstallHint:  hint,
			Version:      probedVersion,
			VersionOK:    versionOK,
		})
	}
	return results, nil
}

// defaultProbeVersion runs "<binary> <flag>" and returns the first version-like
// token (e.g. "23.6.0" from "v23.6.0\n"), or "" when the probe fails.
func defaultProbeVersion(binary, flag string) string {
	return probeVersionWithTimeout(binary, flag, defaultProbeTimeout)
}

func probeVersionWithTimeout(binary, flag string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, flag).Output()
	if err != nil {
		return ""
	}
	for _, field := range strings.Fields(string(out)) {
		if v := strings.TrimPrefix(field, "v"); looksDottedNumber(v) {
			return v
		}
	}
	return ""
}

func looksDottedNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if _, err := strconv.Atoi(part); err != nil {
			return false
		}
	}
	return true
}

func defaultProbeMCP(binPath string) error {
	return probeMCPWithTimeout(binPath, defaultProbeTimeout)
}

func probeMCPWithTimeout(binPath string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, binPath, "mcp")
	// Probe both protocol eras: server/discover is the stateless handshake of the
	// newest revision (no version literal here — internal/mcp imports doctor, so
	// importing it back would be a cycle), initialize is what older clients send.
	cmd.Stdin = strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"qakit-doctor","version":"1.0"}}}` + "\n" +
			`{"jsonrpc":"2.0","id":3,"method":"tools/list"}` + "\n",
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
	// The stateless handshake must answer with a result envelope and the list of
	// supported revisions.
	if !strings.Contains(out, `"resultType":"complete"`) || !strings.Contains(out, `"supportedVersions":["`) {
		return fmt.Errorf("MCP server/discover is not answered (no resultType/supportedVersions); the binary is too old for this doctor")
	}
	return nil
}

// RepoWarnings inspects repository-level configuration for common pitfalls that
// do not prevent binary lookups from succeeding (e.g. git-hooks attached while
// git core.hooksPath is not pointed at .githooks). It never modifies the repo.
func RepoWarnings(dir string, m *manifest.Manifest) []string {
	if m == nil || !hasManifestModule(m.Modules, "git-hooks") {
		return nil
	}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultProbeTimeout)
	defer cancel()

	// Only warn when dir is actually inside a Git work tree.
	inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
	if err != nil || strings.TrimSpace(string(inTree)) != "true" {
		return nil
	}

	rawOut, _ := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output()
	raw := strings.TrimSpace(string(rawOut))
	norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
	if norm == ".githooks" {
		return nil
	}
	if raw == "" {
		return []string{"git-hooks module is attached, but git core.hooksPath is not set to .githooks (hooks are inactive); run 'git config core.hooksPath .githooks'"}
	}
	return []string{fmt.Sprintf("git-hooks module is attached, but git core.hooksPath is %q instead of .githooks (qakit hooks are inactive); run 'git config core.hooksPath .githooks'", raw)}
}

func hasManifestModule(modules []string, name string) bool {
	for _, mod := range modules {
		if strings.EqualFold(strings.TrimSpace(mod), name) {
			return true
		}
	}
	return false
}

// FixResult describes one automatic repair applied by FixRepoIssues.
type FixResult struct {
	Action  string `json:"action"`
	Detail  string `json:"detail"`
	Applied bool   `json:"applied"`
}

// FixRepoIssues repairs common repository configuration problems detected by
// RepoWarnings and overlay reference warnings. It only touches repository-local
// configuration (git config, CLAUDE.md/GEMINI.md references); it never modifies
// system state. Returns the list of applied fixes.
func FixRepoIssues(dir string, m *manifest.Manifest) []FixResult {
	var fixes []FixResult
	if m == nil {
		return fixes
	}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	// Fix 1: git-hooks module attached but core.hooksPath not pointing at .githooks.
	if hasManifestModule(m.Modules, "git-hooks") {
		ctx, cancel := context.WithTimeout(context.Background(), defaultProbeTimeout)
		defer cancel()
		inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
		if err == nil && strings.TrimSpace(string(inTree)) == "true" {
			rawOut, _ := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output()
			raw := strings.TrimSpace(string(rawOut))
			norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
			if norm != ".githooks" {
				cmd := exec.CommandContext(ctx, "git", "-C", dir, "config", "core.hooksPath", ".githooks")
				if out, err := cmd.CombinedOutput(); err != nil {
					fixes = append(fixes, FixResult{
						Action:  "git-hooks",
						Detail:  fmt.Sprintf("failed to set core.hooksPath: %s", strings.TrimSpace(string(out))),
						Applied: false,
					})
				} else {
					fixes = append(fixes, FixResult{
						Action:  "git-hooks",
						Detail:  "set git core.hooksPath=.githooks (qakit git hooks are now active)",
						Applied: true,
					})
				}
			}
		}
	}

	// Fix 2: CLAUDE.md exists without referencing AGENTS.md.
	if path := filepath.Join(dir, "CLAUDE.md"); fileExists(path) {
		if data, err := os.ReadFile(path); err == nil && !bytes.Contains(data, []byte("AGENTS.md")) {
			fixed := append(data, []byte("\n@AGENTS.md\n")...)
			if err := os.WriteFile(path, fixed, 0o644); err != nil {
				fixes = append(fixes, FixResult{
					Action:  "claude-md",
					Detail:  fmt.Sprintf("failed to update CLAUDE.md: %v", err),
					Applied: false,
				})
			} else {
				fixes = append(fixes, FixResult{
					Action:  "claude-md",
					Detail:  "added '@AGENTS.md' reference to CLAUDE.md",
					Applied: true,
				})
			}
		}
	}

	// Fix 3: GEMINI.md exists without referencing AGENTS.md.
	if path := filepath.Join(dir, "GEMINI.md"); fileExists(path) {
		if data, err := os.ReadFile(path); err == nil && !bytes.Contains(data, []byte("AGENTS.md")) {
			fixed := append(data, []byte("\n@./AGENTS.md\n")...)
			if err := os.WriteFile(path, fixed, 0o644); err != nil {
				fixes = append(fixes, FixResult{
					Action:  "gemini-md",
					Detail:  fmt.Sprintf("failed to update GEMINI.md: %v", err),
					Applied: false,
				})
			} else {
				fixes = append(fixes, FixResult{
					Action:  "gemini-md",
					Detail:  "added '@./AGENTS.md' reference to GEMINI.md",
					Applied: true,
				})
			}
		}
	}

	return fixes
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
