package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// verifyRounds is how many times Verify runs the full gate list ("green twice
// in a row" — every gate must pass in both rounds without edits in between).
const verifyRounds = 2

// verifyOutputTail caps the captured command output recorded per gate run.
const verifyOutputTail = 4096

// defaultGateTimeout bounds a single gate run so a hung test can never block
// the CLI or the MCP server indefinitely. Override with QAKIT_VERIFY_TIMEOUT
// (Go duration syntax, e.g. "30m"; a bare number is read as seconds).
const defaultGateTimeout = 10 * time.Minute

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

// lookPath resolves a binary on PATH; overridable in tests.
var lookPath = exec.LookPath

func defaultPresetGates(preset string) []GateCommand {
	switch preset {
	case "api-only", "vitest", "pact", "llm-evals", "qa-tooling":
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
	case "perf-k6":
		return []GateCommand{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
			{Name: "typecheck", Command: []string{"npm", "run", "typecheck"}},
			{Name: "smoke", Command: []string{"npm", "run", "smoke"}},
		}
	case "go-api":
		return []GateCommand{
			{Name: "vet", Command: []string{"go", "vet", "./..."}},
			// -count=1 bypasses the Go test cache: round 2 must really re-run
			// the tests, not replay a cached "(ok)" result.
			{Name: "tests", Command: []string{"go", "test", "-count=1", "./..."}},
		}
	default:
		// ai-overlay ships skills and roles only; there are no code gates to run.
		return nil
	}
}

// resolveManifestGates prefers explicit verify.gates configured in .qakit.json
// and falls back to the active preset's default gates.
func resolveManifestGates(m manifest.Manifest, dir string) []GateCommand {
	if m.Verify != nil && len(m.Verify.Gates) > 0 {
		out := make([]GateCommand, 0, len(m.Verify.Gates))
		for _, g := range m.Verify.Gates {
			out = append(out, GateCommand{
				Name:    g.Name,
				Command: g.Command,
			})
		}
		return out
	}
	return resolvePresetGates(strings.ToLower(strings.TrimSpace(m.Preset)), dir)
}

// resolvePresetGates returns the preset's gates for dir, appending optional
// repo-configured gates such as golangci-lint when .golangci.yml and the binary
// are both present.
func resolvePresetGates(preset, dir string) []GateCommand {
	gates := presetGates(preset)
	if preset == "go-api" && len(gates) > 0 && hasGolangCILint(dir) {
		out := make([]GateCommand, 0, len(gates)+1)
		out = append(out, gates...)
		out = append(out, GateCommand{Name: "lint", Command: []string{"golangci-lint", "run", "./..."}})
		return out
	}
	return gates
}

func hasGolangCILint(dir string) bool {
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
	_, err := lookPath("golangci-lint")
	return err == nil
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
	TimedOut   bool     `json:"timedOut,omitempty"`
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

	gates := resolveManifestGates(prev, opts.Dir)
	res := VerifyResult{
		Dir:     opts.Dir,
		Preset:  prev.Preset,
		Modules: prev.Modules,
		Rounds:  verifyRounds,
		Passed:  true,
	}
	if len(gates) == 0 {
		// No gates means nothing was verified. Passed stays false so JSON
		// consumers (MCP agents) cannot read it as a success; the CLI still
		// exits 0 for this case (nothing failed — nothing ran) but prints an
		// explicit "nothing was verified" line. Rounds is zeroed so the
		// output cannot claim "green 2x".
		res.Passed = false
		res.Rounds = 0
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

// runGate executes one gate command in the target directory, bounded by the
// gate timeout (defaultGateTimeout, overridable via QAKIT_VERIFY_TIMEOUT).
func runGate(dir string, gate GateCommand, round int) (GateRun, error) {
	if len(gate.Command) == 0 {
		return GateRun{}, fmt.Errorf("gate %q has an empty command", gate.Name)
	}
	timeout, err := gateTimeout()
	if err != nil {
		return GateRun{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Start explicitly before spawning the timeout watcher so cmd.Process is
	// initialized before any goroutine reads it (no data race) and so we can
	// attach a platform process-tree handle (pgid on Unix, Job Object on Windows).
	cmd := exec.Command(gate.Command[0], gate.Command[1:]...)
	cmd.Dir = dir
	// WaitDelay bounds how long Wait waits for the output pipes after the
	// process is killed: without it a grandchild holding stdout open would keep
	// the gate alive long past the timeout.
	cmd.WaitDelay = 2 * time.Second
	prepareProcessGroup(cmd)
	if len(gate.Env) > 0 {
		cmd.Env = append(os.Environ(), gate.Env...)
	}
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	start := time.Now()
	err = cmd.Start()
	if err != nil {
		duration := time.Since(start).Milliseconds()
		return GateRun{
			Gate:       gate.Name,
			Command:    gate.Command,
			Round:      round,
			ExitCode:   -1,
			DurationMs: duration,
			Output:     strings.TrimSpace(err.Error()),
		}, nil
	}

	tree := attachProcessTree(cmd)
	defer tree.Close()

	watchStop := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-ctx.Done():
			tree.Kill()
		case <-watchStop:
		}
	}()

	err = cmd.Wait()
	close(watchStop)
	<-watchDone
	duration := time.Since(start).Milliseconds()
	out := outBuf.Bytes()

	run := GateRun{
		Gate:       gate.Name,
		Command:    gate.Command,
		Round:      round,
		DurationMs: duration,
	}
	appendOutput := func(s string) {
		run.Output = strings.TrimSpace(strings.TrimSpace(run.Output) + "\n" + strings.TrimSpace(s))
	}
	if output := strings.TrimSpace(string(out)); len(output) > verifyOutputTail {
		run.Output = "...\n" + output[len(output)-verifyOutputTail:]
	} else {
		run.Output = output
	}
	if ctx.Err() == context.DeadlineExceeded {
		run.TimedOut = true
		run.ExitCode = -1
		appendOutput(fmt.Sprintf("gate timed out after %s and was killed (raise QAKIT_VERIFY_TIMEOUT if this gate legitimately needs longer)", timeout))
		return run, nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			run.ExitCode = exitErr.ExitCode()
		} else {
			// The command could not be started at all.
			run.ExitCode = -1
			appendOutput(err.Error())
		}
	}
	return run, nil
}

// gateTimeout resolves the per-gate timeout from QAKIT_VERIFY_TIMEOUT.
// Accepts Go duration syntax ("30m", "45s"); a bare number means seconds.
func gateTimeout() (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv("QAKIT_VERIFY_TIMEOUT"))
	if raw == "" {
		return defaultGateTimeout, nil
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d, nil
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second, nil
	}
	return 0, fmt.Errorf("invalid QAKIT_VERIFY_TIMEOUT %q (use Go duration syntax like \"30m\" or seconds)", raw)
}
