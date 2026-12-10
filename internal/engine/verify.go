package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// verifyRounds is how many times Verify runs the full gate list ("green twice
// in a row" — every gate must pass in both rounds without edits in between).
const verifyRounds = 2

// verifyOutputTail caps the captured command output recorded per gate run.
const verifyOutputTail = 4096

// GateCommand is a single named verification gate.
type GateCommand struct {
	Name    string
	Command []string
	// Env holds extra KEY=VALUE entries for the child process (empty inherits the parent env).
	Env []string
}

// presetGates maps a preset to its verification gates. Package-level so tests
// can substitute deterministic commands.
var presetGates = defaultPresetGates

func defaultPresetGates(preset string) []GateCommand {
	switch preset {
	case "api-only":
		return []GateCommand{
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "tests", Command: []string{"npm", "test"}},
		}
	case "web-e2e":
		return []GateCommand{
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "tests", Command: []string{"npx", "playwright", "test"}},
		}
	case "perf-k6":
		return []GateCommand{
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "smoke", Command: []string{"npm", "run", "smoke"}},
		}
	case "go-api":
		return []GateCommand{
			{Name: "vet", Command: []string{"go", "vet", "./..."}},
			{Name: "tests", Command: []string{"go", "test", "./..."}},
		}
	default:
		// ai-overlay ships skills and roles only; there are no code gates to run.
		return nil
	}
}

// VerifyOptions configures the verify workflow.
type VerifyOptions struct {
	Dir string
}

// GateRun records one executed gate.
type GateRun struct {
	Gate       string   `json:"gate"`
	Command    []string `json:"command"`
	Round      int      `json:"round"`
	ExitCode   int      `json:"exitCode"`
	DurationMs int64    `json:"durationMs"`
	Output     string   `json:"output,omitempty"` // tail, capped
}

// VerifyResult summarizes a verify run.
type VerifyResult struct {
	Dir             string    `json:"dir"`
	Preset          string    `json:"preset"`
	Modules         []string  `json:"modules,omitempty"`
	Rounds          int       `json:"rounds"`
	ConfiguredGates []string  `json:"configuredGates,omitempty"`
	Gates           []GateRun `json:"gates"`
	Passed          bool      `json:"passed"`
	Failed          int       `json:"failed"`
	Note            string    `json:"note,omitempty"`
}

// Verify runs the active preset's quality gates twice in a row ("green twice")
// and reports every gate execution. The preset and its modules are read from
// .qakit.json, so verify always matches what sync would install.
func Verify(opts VerifyOptions) (VerifyResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	gates := presetGates(strings.ToLower(strings.TrimSpace(prev.Preset)))
	res := VerifyResult{
		Dir:     opts.Dir,
		Preset:  prev.Preset,
		Modules: prev.Modules,
		Rounds:  verifyRounds,
		Passed:  true,
	}
	if len(gates) == 0 {
		res.Note = fmt.Sprintf("no verification gates configured for preset %q; attach a domain preset to get typecheck/test gates", prev.Preset)
		return res, nil
	}
	for _, g := range gates {
		res.ConfiguredGates = append(res.ConfiguredGates, g.Name)
	}

	for round := 1; round <= verifyRounds; round++ {
		for _, g := range gates {
			run, runErr := runGate(opts.Dir, g, round)
			if runErr != nil {
				return VerifyResult{}, runErr
			}
			res.Gates = append(res.Gates, run)
			if run.ExitCode != 0 {
				res.Passed = false
				res.Failed++
			}
		}
	}

	return res, nil
}

// runGate executes one gate command in the target directory.
func runGate(dir string, gate GateCommand, round int) (GateRun, error) {
	if len(gate.Command) == 0 {
		return GateRun{}, fmt.Errorf("gate %q has an empty command", gate.Name)
	}
	cmd := exec.Command(gate.Command[0], gate.Command[1:]...)
	cmd.Dir = dir
	if len(gate.Env) > 0 {
		cmd.Env = append(os.Environ(), gate.Env...)
	}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	duration := time.Since(start).Milliseconds()

	run := GateRun{
		Gate:       gate.Name,
		Command:    gate.Command,
		Round:      round,
		DurationMs: duration,
	}
	if output := strings.TrimSpace(string(out)); len(output) > verifyOutputTail {
		run.Output = "...\n" + output[len(output)-verifyOutputTail:]
	} else {
		run.Output = output
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			run.ExitCode = exitErr.ExitCode()
		} else {
			// The command could not be started at all.
			run.ExitCode = -1
			run.Output = strings.TrimSpace(run.Output + "\n" + err.Error())
		}
	}
	return run, nil
}
