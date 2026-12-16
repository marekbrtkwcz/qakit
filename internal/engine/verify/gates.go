package verify

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/pyenv"
)

// GateCommand is a single named verification gate.
type GateCommand struct {
	Name    string
	Command []string
	// Env holds extra KEY=VALUE entries for the child process (empty inherits the parent env).
	Env []string
	// Paths scopes the gate for --changed runs (empty always runs).
	Paths []string
	// Tags labels the gate for --tags selection (empty always runs).
	Tags []string
}

func defaultPresetGates(preset string) []GateCommand {
	switch preset {
	case "api-only", "vitest", "pact", "llm-evals", "qa-tooling", "web-scraping":
		return []GateCommand{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "tests", Command: []string{"npm", "test"}},
		}
	case "web-e2e":
		return []GateCommand{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "tests", Command: []string{"npx", "playwright", "test"}},
		}
	case "mobile-e2e":
		return []GateCommand{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			// Device-free gates only: unit tests plus a Maestro flow dry-run.
			// On-device runs (wdio/Appium) need a device farm and are CI-conditional.
			{Name: "tests", Command: []string{"npm", "test"}},
			{Name: "smoke", Command: []string{"npm", "run", "smoke"}},
		}
	case "perf-k6":
		return []GateCommand{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			// Unit tests cover the in-script kill switch (K6_VUS cap in
			// k6/profiles.ts) — the authoritative limit, no k6 binary needed.
			{Name: "tests", Command: []string{"npm", "test"}},
			{Name: "smoke", Command: []string{"npm", "run", "smoke"}},
		}
	case "go-api":
		return []GateCommand{
			{Name: "vet", Command: []string{"go", "vet", "./..."}},
			// -count=1 bypasses the Go test cache: round 2 must really re-run
			// the tests, not replay a cached "(ok)" result.
			{Name: "tests", Command: []string{"go", "test", "-count=1", "./..."}},
		}
	case "python-pytest":
		return []GateCommand{
			{Name: "lint", Command: []string{"ruff", "check", "."}},
			{Name: "typecheck", Command: []string{"mypy", "src", "tests"}},
			{Name: "tests", Command: []string{"pytest", "-q"}},
		}
	case "python-playwright":
		return []GateCommand{
			{Name: "lint", Command: []string{"ruff", "check", "."}},
			{Name: "typecheck", Command: []string{"mypy", "tests"}},
			{Name: "tests", Command: []string{"pytest", "-q"}},
		}
	case "java-junit", "java-playwright":
		// One gate: `mvn verify` already runs the test phase, so a separate
		// `mvn test` gate would execute the suite twice per round.
		return []GateCommand{
			{Name: "tests", Command: []string{"mvn", "-q", "-B", "verify"}},
		}
	case "dotnet-playwright":
		return []GateCommand{
			{Name: "build", Command: []string{"dotnet", "build"}},
			{Name: "tests", Command: []string{"dotnet", "test", "--no-build"}},
		}
	default:
		// ai-overlay ships skills and roles only; there are no code gates to run.
		return nil
	}
}

// resolveManifestGates prefers explicit verify.gates configured in .qakit.json
// and falls back to the active preset's default gates.
func resolveManifestGates(m manifest.Manifest, dir string, presetGatesFn func(string) []GateCommand, lookPathFn func(string) (string, error)) []GateCommand {
	if m.Verify != nil && len(m.Verify.Gates) > 0 {
		out := make([]GateCommand, 0, len(m.Verify.Gates))
		for _, g := range m.Verify.Gates {
			out = append(out, GateCommand{
				Name:    g.Name,
				Command: g.Command,
				Env:     g.Env,
				Paths:   g.Paths,
				Tags:    g.Tags,
			})
		}
		return out
	}
	return resolvePresetGates(strings.ToLower(strings.TrimSpace(m.Preset)), dir, presetGatesFn, lookPathFn)
}

// resolvePresetGates returns the preset's gates for dir, appending an optional
// repo-configured golangci-lint gate when .golangci.yml and the binary are both
// present. Any preset that ships code gates picks it up, so a polyglot
// repository runs the linter it configured instead of only the preset defaults.
func resolvePresetGates(preset, dir string, presetGatesFn func(string) []GateCommand, lookPathFn func(string) (string, error)) []GateCommand {
	if presetGatesFn == nil {
		presetGatesFn = defaultPresetGates
	}
	gates := presetGatesFn(preset)
	if (preset == "python-pytest" || preset == "python-playwright") && len(gates) > 0 {
		// Run ruff/mypy/pytest where the project installed them (uv, Poetry,
		// .venv) instead of requiring an activated virtual environment.
		runner := pyenv.Detect(dir, lookPathFn)
		out := make([]GateCommand, len(gates))
		for i, g := range gates {
			g.Command = runner.Wrap(g.Command)
			out[i] = g
		}
		return out
	}
	if len(gates) > 0 && hasGolangCILint(dir, lookPathFn) {
		out := make([]GateCommand, 0, len(gates)+1)
		out = append(out, gates...)
		out = append(out, GateCommand{Name: "lint", Command: []string{"golangci-lint", "run", "./..."}})
		return out
	}
	return gates
}

func hasGolangCILint(dir string, lookPathFn func(string) (string, error)) bool {
	if lookPathFn == nil {
		lookPathFn = exec.LookPath
	}
	hasConfig := false
	for _, name := range []string{".golangci.yml", ".golangci.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			hasConfig = true
			break
		}
	}
	if !hasConfig {
		return false
	}
	_, err := lookPathFn("golangci-lint")
	return err == nil
}

// flakyGates returns, in first-run order, the gates whose pass/fail outcome
// differs between rounds of one complete run.
func flakyGates(runs []GateRun) []string {
	passed := map[string]bool{}
	failed := map[string]bool{}
	var order []string
	for _, r := range runs {
		if !passed[r.Gate] && !failed[r.Gate] {
			order = append(order, r.Gate)
		}
		if r.ExitCode == 0 {
			passed[r.Gate] = true
		} else {
			failed[r.Gate] = true
		}
	}
	var out []string
	for _, g := range order {
		if passed[g] && failed[g] {
			out = append(out, g)
		}
	}
	return out
}

// filterGates narrows gates to the requested names, preserving the repository
// order and rejecting unknown names (a typo must never silently run everything).
func filterGates(gates []GateCommand, names []string) ([]GateCommand, error) {
	wanted := make([]string, 0, len(names))
	for _, name := range names {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			wanted = append(wanted, trimmed)
		}
	}
	if len(wanted) == 0 {
		return gates, nil
	}

	byName := make(map[string]GateCommand, len(gates))
	available := make([]string, 0, len(gates))
	for _, g := range gates {
		key := strings.TrimSpace(g.Name)
		if _, ok := byName[key]; !ok {
			byName[key] = g
			available = append(available, key)
		}
	}

	keep := make(map[string]bool, len(wanted))
	for _, name := range wanted {
		if _, ok := byName[name]; !ok {
			if len(available) == 0 {
				return nil, fmt.Errorf("no gates are configured for this repository, so --gate %q cannot match anything", name)
			}
			return nil, fmt.Errorf("unknown gate %q (available: %s)", name, strings.Join(available, ", "))
		}
		keep[name] = true
	}

	selected := make([]GateCommand, 0, len(keep))
	for _, g := range gates {
		if keep[g.Name] {
			selected = append(selected, g)
			delete(keep, g.Name)
		}
	}
	return selected, nil
}

// gateTimeout resolves the per-gate timeout from QAKIT_VERIFY_TIMEOUT.
// Accepts Go duration syntax ("30m", "45s"); a bare number means seconds.
func gateTimeout() (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv("QAKIT_VERIFY_TIMEOUT"))
	if raw == "" {
		return defaultGateTimeout, nil
	}
	if d, err := time.ParseDuration(raw); err == nil {
		if d <= 0 {
			return 0, fmt.Errorf("QAKIT_VERIFY_TIMEOUT must be positive, got %q", raw)
		}
		return d, nil
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0, fmt.Errorf("QAKIT_VERIFY_TIMEOUT must be positive, got %q", raw)
		}
		return time.Duration(secs) * time.Second, nil
	}
	return 0, fmt.Errorf("invalid QAKIT_VERIFY_TIMEOUT %q (use Go duration syntax like \"30m\" or a positive number of seconds)", raw)
}
