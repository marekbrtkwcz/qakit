package doctor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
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
			Name:     "qakit",
			Binary:   "qakit",
			Category: "runtime",
			Optional: true,
			// Optional outside a managed repository; requiredToolsForManifest
			// promotes it (see below) because the git hooks and the Claude Stop
			// hook shell out to this binary and block when it is missing.
			InstallHint: map[string]string{
				"windows": "scoop install https://github.com/marekbrtkwcz/qakit/releases/latest/download/qakit.json (or: go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest)",
				"darwin":  "brew install --formula https://github.com/marekbrtkwcz/qakit/releases/latest/download/qakit.rb (or: go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest)",
				"linux":   "brew install --formula https://github.com/marekbrtkwcz/qakit/releases/latest/download/qakit.rb (or: go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest)",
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
			Name:           "bun",
			Binary:         "bun",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			MinVersion:     "1.2",
			InstallHint: map[string]string{
				"windows": "winget install --id Oven-sh.Bun -e",
				"darwin":  "brew install oven-sh/tap/bun",
				"linux":   "curl -fsSL https://bun.sh/install | bash",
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
			// Required for java-junit projects: the preset gates run mvn.
			Name:           "java",
			Binary:         "java",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "-version",
			MinVersion:     "17",
			InstallHint: map[string]string{
				"windows": "winget install --id EclipseAdoptium.Temurin.17.JDK -e",
				"darwin":  "brew install --cask temurin@17",
				"linux":   "sudo apt-get install -y openjdk-17-jdk",
			},
		},
		{
			// Required for java-junit projects: the preset gates run mvn.
			Name:           "mvn",
			Binary:         "mvn",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			MinVersion:     "3.9",
			InstallHint: map[string]string{
				"windows": "winget install --id Apache.Maven -e",
				"darwin":  "brew install maven",
				"linux":   "sudo apt-get install -y maven",
			},
		},
		{
			// Required for dotnet-playwright projects: the preset gates run dotnet.
			Name:           "dotnet",
			Binary:         "dotnet",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			MinVersion:     "8.0",
			InstallHint: map[string]string{
				"windows": "winget install --id Microsoft.DotNet.SDK.8 -e",
				"darwin":  "brew install --cask dotnet-sdk",
				"linux":   "sudo apt-get install -y dotnet-sdk-8.0",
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
			Name:     "cursor",
			Binary:   "cursor",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "winget install --id Anysphere.Cursor -e (or CLI: https://cursor.com/cli)",
				"darwin":  "brew install --cask cursor (or CLI: curl https://cursor.com/install -fsSL | bash)",
				"linux":   "curl https://cursor.com/install -fsSL | bash (or https://cursor.com/downloads)",
			},
		},
		{
			Name:     "opencode",
			Binary:   "opencode",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "npm install -g opencode-ai",
				"darwin":  "brew install anomalyco/tap/opencode",
				"linux":   "curl -fsSL https://opencode.ai/install | bash",
			},
		},
		{
			Name:     "zed",
			Binary:   "zed",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "See https://zed.dev/download (Windows builds are in preview; the agent reads AGENTS.md once installed)",
				"darwin":  "brew install --cask zed (or: curl -f https://zed.dev/install.sh | sh)",
				"linux":   "curl -f https://zed.dev/install.sh | sh",
			},
		},
		{
			Name:     "windsurf",
			Binary:   "windsurf",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "winget install --id Codeium.Windsurf -e (or https://windsurf.com/download)",
				"darwin":  "brew install --cask windsurf (or https://windsurf.com/download)",
				"linux":   "See https://windsurf.com/download (the editor reads a root AGENTS.md as always-on context)",
			},
		},
		{
			Name:     "aider",
			Binary:   "aider",
			Category: "ai-cli",
			Optional: true,
			InstallHint: map[string]string{
				"windows": "pipx install aider-chat (or: uv tool install aider-chat)",
				"darwin":  "pipx install aider-chat (or: brew install aider)",
				"linux":   "pipx install aider-chat (or: uv tool install aider-chat)",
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
		{
			// Required by the pact preset: the Pact CLI verifies provider
			// contracts (pact verify) and publishes to a broker.
			Name:           "pact",
			Binary:         "pact",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "npm install -g @pact-foundation/pact-cli",
				"darwin":  "npm install -g @pact-foundation/pact-cli",
				"linux":   "npm install -g @pact-foundation/pact-cli",
			},
		},
		{
			// Required with the mutation module on JS/TS presets:
			// `qakit mutation run` shells out to stryker.
			Name:           "stryker",
			Binary:         "stryker",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "npm install -g @stryker-mutator/core-cli (or: npx stryker run)",
				"darwin":  "npm install -g @stryker-mutator/core-cli (or: npx stryker run)",
				"linux":   "npm install -g @stryker-mutator/core-cli (or: npx stryker run)",
			},
		},
		{
			// Required with the mutation module on python-pytest.
			Name:           "mutmut",
			Binary:         "mutmut",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "pipx install mutmut",
				"darwin":  "pipx install mutmut",
				"linux":   "pipx install mutmut",
			},
		},
		{
			// Required with the mutation module on go-api.
			Name:           "gremlins",
			Binary:         "gremlins",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "go install github.com/go-gremlins/gremlins/cmd/gremlins@latest",
				"darwin":  "go install github.com/go-gremlins/gremlins/cmd/gremlins@latest",
				"linux":   "go install github.com/go-gremlins/gremlins/cmd/gremlins@latest",
			},
		},
		{
			// Required by the mobile-e2e preset: runs the YAML flows in flows/.
			Name:           "maestro",
			Binary:         "maestro",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "powershell -Command \"irm https://get.maestro.mobile.dev | iex\"",
				"darwin":  "brew tap mobile-dev-inc/tap && brew install maestro",
				"linux":   "curl -fsSL https://get.maestro.mobile.dev | bash",
			},
		},
		{
			// Optional Appium server for the mobile-e2e preset's WebdriverIO
			// specs (npm run test:mobile); Maestro flows do not need it.
			Name:           "appium",
			Binary:         "appium",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "npm install -g appium",
				"darwin":  "npm install -g appium",
				"linux":   "npm install -g appium",
			},
		},
		{
			// Optional Android Platform-Tools probe for the mobile-e2e preset:
			// local device/emulator runs need adb (maestro and Appium both
			// drive devices through it).
			Name:           "adb",
			Binary:         "adb",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "winget install --id Google.PlatformTools -e",
				"darwin":  "brew install --cask android-platform-tools",
				"linux":   "sudo apt-get install -y adb",
			},
		},
		{
			// Optional renderer for `qakit report --allure`: turns the exported
			// Allure 2 result files into HTML (allure serve/ generate).
			Name:           "allure",
			Binary:         "allure",
			Category:       "runtime",
			Optional:       true,
			VersionCommand: "--version",
			InstallHint: map[string]string{
				"windows": "scoop install allure",
				"darwin":  "brew install allure",
				"linux":   "See https://allurereport.org/docs/install/",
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
		switch strings.ToLower(strings.TrimSpace(mod)) {
		case "mcp-config":
			req["mcp"] = true
		case "mutation":
			// `qakit mutation run` needs the runner the module configures
			// for this preset, so promote it from optional to required.
			switch strings.ToLower(strings.TrimSpace(m.Preset)) {
			case "vitest", "web-e2e":
				req["stryker"] = true
			case "python-pytest":
				req["mutmut"] = true
			case "go-api":
				req["gremlins"] = true
			}
		case "git-hooks", "hooks":
			// The git hooks (.githooks/) and the Claude Stop hook shell out to
			// qakit and block when it is missing, so a checkout without the
			// binary on PATH must read as a missing required tool instead of
			// [OPTIONAL]. Without these modules nothing calls qakit from PATH
			// (CI installs its own copy), so it stays optional there.
			req["qakit"] = true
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
	case "pact":
		tools = append(tools, "node", "pact")
	case "mobile-e2e":
		tools = append(tools, "node", "maestro")
	case "web-e2e", "vitest", "llm-evals", "qa-tooling", "web-scraping":
		tools = append(tools, "node")
	case "perf-k6":
		tools = append(tools, "k6", "node")
	case "java-junit", "java-playwright":
		tools = append(tools, "java", "mvn")
	case "dotnet-playwright":
		tools = append(tools, "dotnet")
	case "python-playwright":
		tools = append(tools, "python")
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
		seen := make(map[string]bool, len(names))
		for _, raw := range names {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" || seen[name] {
				continue
			}
			spec, ok := catalog[name]
			if !ok {
				return nil, fmt.Errorf("unknown tool %q (known: %s)", name, strings.Join(knownNames, ", "))
			}
			seen[name] = true
			specs = append(specs, spec)
		}
		if len(specs) == 0 {
			return nil, fmt.Errorf("no valid tool names provided (known: %s)", strings.Join(knownNames, ", "))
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

// MinVersions returns the default minimum runtime versions enforced by doctor
// (e.g. "node" -> "20.19", "python" -> "3.11").
func MinVersions() map[string]string {
	mins := make(map[string]string)
	for _, spec := range DefaultTools() {
		if spec.MinVersion != "" {
			mins[spec.Name] = spec.MinVersion
		}
	}
	return mins
}
