package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// MutationOptions configures `qakit mutation run`.
type MutationOptions struct {
	Dir string
	// Threshold is the minimum mutation score in percent (0-100). 0 disables
	// the gate (report only). Below threshold the run fails.
	Threshold float64
	// Command overrides the tool command derived from the preset (shell-split),
	// e.g. "npx stryker run --reporters clearText,json". For tests and custom tools.
	Command string
	// Timeout bounds the mutation run (default 30m — mutation testing is slow).
	Timeout time.Duration
	Context context.Context
}

// MutationResult summarizes one mutation run.
type MutationResult struct {
	Dir        string   `json:"dir"`
	Preset     string   `json:"preset"`
	Tool       string   `json:"tool"` // stryker | mutmut | gremlins | custom
	Command    []string `json:"command"`
	Score      *float64 `json:"score,omitempty"` // percent
	Threshold  float64  `json:"threshold"`
	Passed     bool     `json:"passed"` // score >= threshold (always true when threshold == 0)
	ExitCode   int      `json:"exitCode"`
	DurationMs int64    `json:"durationMs"`
	Output     string   `json:"output,omitempty"` // tail
}

// mutationToolForPreset maps the active preset to the mutation runner the
// mutation module configures (stryker.config.json / mutmut_config.py / .gremlins.yml).
func mutationToolForPreset(preset string) (tool string, cmd []string) {
	switch preset {
	case "vitest", "web-e2e":
		return "stryker", []string{"npx", "stryker", "run"}
	case "python-pytest":
		return "mutmut", []string{"mutmut", "run"}
	case "go-api":
		return "gremlins", []string{"gremlins", "unleash"}
	}
	return "", nil
}

// MutationRun runs the mutation-testing tool for the active preset and gates
// on the score. The mutation module must be attached. The score is read from
// the tool's JSON report when available (Stryker: reports/mutation/mutation.json)
// and otherwise parsed from the output ("mutation score: 82.5%"); an
// unparseable score is a loud error, never a silent pass.
func MutationRun(opts MutationOptions) (MutationResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	if opts.Threshold < 0 || opts.Threshold > 100 {
		return MutationResult{}, fmt.Errorf("threshold must be between 0 and 100, got %v", opts.Threshold)
	}

	m, err := manifest.Load(dir)
	if err != nil {
		return MutationResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	hasModule := false
	for _, mod := range m.Modules {
		if strings.EqualFold(strings.TrimSpace(mod), "mutation") {
			hasModule = true
		}
	}
	if !hasModule {
		return MutationResult{}, fmt.Errorf("the mutation module is not attached — run 'qakit add mutation' first")
	}
	preset := strings.ToLower(strings.TrimSpace(m.Preset))
	tool, cmd := mutationToolForPreset(preset)
	if opts.Command != "" {
		tool = "custom"
		cmd = strings.Fields(opts.Command)
	}
	if len(cmd) == 0 {
		return MutationResult{}, fmt.Errorf("preset %q has no mutation runner (supported: vitest/web-e2e=stryker, python-pytest=mutmut, go-api=gremlins) — or pass --command", m.Preset)
	}

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}

	res := MutationResult{Dir: dir, Preset: m.Preset, Tool: tool, Command: cmd, Threshold: opts.Threshold}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ec := exec.CommandContext(cctx, cmd[0], cmd[1:]...)
	ec.Dir = dir
	start := time.Now()
	out, runErr := ec.CombinedOutput()
	res.DurationMs = time.Since(start).Milliseconds()
	res.ExitCode = 0
	if ec.ProcessState != nil {
		res.ExitCode = ec.ProcessState.ExitCode()
	}
	if runErr != nil && ec.ProcessState == nil {
		return MutationResult{}, fmt.Errorf("run mutation tool %s: %w", strings.Join(cmd, " "), runErr)
	}
	if cctx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
		return res, fmt.Errorf("mutation run timed out after %s (raise --timeout)", timeout)
	}
	res.Output = truncateTail(string(out), 4096)

	score, serr := extractMutationScore(dir, tool, string(out))
	if serr != nil {
		return res, serr
	}
	res.Score = &score
	res.Passed = opts.Threshold == 0 || score >= opts.Threshold
	return res, nil
}

var (
	// "Mutation score: 82.5%" / "mutation score 82" (stryker clearText, gremlins).
	mutationScoreRe = regexp.MustCompile(`(?i)mutation\s+score[^0-9]*([0-9]+(?:\.[0-9]+)?)`)
	// bare "82.5%" as a last resort
	mutationPctRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*%`)
)

// extractMutationScore prefers the tool's JSON report and falls back to the
// output text. An unparseable score is an error, never a silent pass.
func extractMutationScore(dir, tool, output string) (float64, error) {
	if tool == "stryker" {
		for _, p := range []string{"reports/mutation/mutation.json", "reports/mutation/mutation-report.json"} {
			raw, err := os.ReadFile(joinPath(dir, p))
			if err != nil {
				continue
			}
			var doc struct {
				Metrics struct {
					MutationScore float64 `json:"mutationScore"`
				} `json:"metrics"`
			}
			if json.Unmarshal(raw, &doc) == nil && doc.Metrics.MutationScore > 0 {
				return doc.Metrics.MutationScore, nil
			}
		}
	}
	if m := mutationScoreRe.FindStringSubmatch(output); m != nil {
		var v float64
		if _, err := fmt.Sscanf(m[1], "%g", &v); err == nil {
			return v, nil
		}
	}
	if m := mutationPctRe.FindAllStringSubmatch(output, -1); len(m) > 0 {
		var v float64
		if _, err := fmt.Sscanf(m[len(m)-1][1], "%g", &v); err == nil {
			return v, nil
		}
	}
	return 0, fmt.Errorf("could not parse a mutation score from the %s output (expected a JSON report or a 'mutation score: N%%' line)", tool)
}

func joinPath(dir, rel string) string {
	return filepath.Join(dir, filepath.FromSlash(rel))
}

func truncateTail(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return "...\n" + s[len(s)-max:]
}
