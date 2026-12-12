package verify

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

	"github.com/marekbrtkwcz/qakit/internal/engine/dirlock"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/pyenv"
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
			})
		}
		return out
	}
	return resolvePresetGates(strings.ToLower(strings.TrimSpace(m.Preset)), dir, presetGatesFn, lookPathFn)
}

// resolvePresetGates returns the preset's gates for dir, appending optional
// repo-configured gates such as golangci-lint when .golangci.yml and the binary
// are both present.
func resolvePresetGates(preset, dir string, presetGatesFn func(string) []GateCommand, lookPathFn func(string) (string, error)) []GateCommand {
	if presetGatesFn == nil {
		presetGatesFn = defaultPresetGates
	}
	gates := presetGatesFn(preset)
	if preset == "python-pytest" && len(gates) > 0 {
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
	if preset == "go-api" && len(gates) > 0 && hasGolangCILint(dir, lookPathFn) {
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

// Options configures the verify workflow.
type Options struct {
	Dir string
	// Gates limits the run to the named gates (empty runs every resolved gate).
	// Unknown names are an error, never a silent no-op.
	Gates []string
	// FailFast stops the run after the first failing gate run instead of
	// finishing the remaining gates and the second round.
	FailFast bool
	// Context cancels the run (MCP notifications/cancelled, Ctrl-C). A nil
	// Context is context.Background(). Cancelling kills the running gate's
	// process tree and stops the remaining gates; the result then reports
	// Cancelled instead of pretending the suite passed.
	Context context.Context
	// Hooks receives live progress events while gates run. All fields are
	// optional; a zero Hooks keeps verify silent.
	Hooks Hooks
	// RequireCommittedGates refuses to run custom verify.gates from
	// .qakit.json unless they match the committed HEAD version. The MCP
	// server sets it so an agent cannot edit the manifest and run arbitrary
	// commands through qakit_verify; preset default gates are unaffected.
	RequireCommittedGates bool

	// Test-only dependency injection (defaults to defaultPresetGates and exec.LookPath).
	presetGatesFn func(string) []GateCommand
	lookPathFn    func(string) (string, error)
}

// Hooks lets a caller follow a verify run while it happens. Every field
// is optional and skipped when nil; callbacks are never invoked concurrently
// (gate stdout and stderr share one writer).
type Hooks struct {
	// OnPlan fires once, after the gate list is resolved and before the first
	// run, so a caller can compute a progress total (len(gates)*rounds).
	OnPlan func(gates []GateCommand, rounds int)
	// OnStart fires before a gate run starts.
	OnStart func(gate GateCommand, round int)
	// OnOutput fires for every complete output line, without the line ending.
	OnOutput func(gate string, round int, line string)
	// OnFinish fires once per gate run with the recorded result.
	OnFinish func(run GateRun)
}

// GateRun records one executed gate.
type GateRun struct {
	Gate       string   `json:"gate"`
	Command    []string `json:"command"`
	Round      int      `json:"round"`
	ExitCode   int      `json:"exitCode"`
	DurationMs int64    `json:"durationMs"`
	TimedOut   bool     `json:"timedOut,omitempty"`
	// Cancelled reports that the caller's Context was cancelled while this
	// gate ran, so its exit code is meaningless (the process tree was killed).
	Cancelled bool   `json:"cancelled,omitempty"`
	Output    string `json:"output,omitempty"` // tail, capped
}

// Result summarizes a verify run.
type Result struct {
	Dir             string    `json:"dir"`
	Preset          string    `json:"preset"`
	Modules         []string  `json:"modules,omitempty"`
	Rounds          int       `json:"rounds"`
	ConfiguredGates []string  `json:"configuredGates,omitempty"`
	Gates           []GateRun `json:"gates"`
	Passed          bool      `json:"passed"`
	Failed          int       `json:"failed"`
	FailFast        bool      `json:"failFast,omitempty"`
	// Aborted reports that FailFast stopped the run after the first failing
	// gate run, so later gates and rounds never executed.
	Aborted bool `json:"aborted,omitempty"`
	// Cancelled reports that the caller cancelled the run: the gate list is
	// incomplete and Passed is false, never a stale success.
	Cancelled bool `json:"cancelled,omitempty"`
	// FlakyGates lists gates that passed in one round and failed in another
	// without any edit in between: a nondeterministic test (timing, order,
	// shared state) to stabilize, not product logic to fix.
	FlakyGates []string `json:"flakyGates,omitempty"`
	Note       string   `json:"note,omitempty"`
}

// Run executes the active preset's quality gates twice in a row ("green twice")
// and reports every gate execution. The preset and its modules are read from
// .qakit.json, so verify always matches what sync would install. opts.Gates
// narrows the run to named gates, opts.FailFast stops on the first failure, and
// opts.Hooks streams progress while gates execute.
func Run(opts Options) (Result, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	// Lock only the manifest read: gates can run for minutes, and holding the
	// per-directory mutex for the whole run would block qakit_status and other
	// MCP tools on the same repository.
	dirlock.MaybePrune()
	unlock := dirlock.Lock(opts.Dir)
	prev, err := manifest.Load(opts.Dir)
	unlock()
	if err != nil {
		return Result{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	if opts.RequireCommittedGates {
		if err := checkCommittedGates(opts.Dir, prev); err != nil {
			return Result{}, err
		}
	}

	// Validate custom gates here, not in manifest.Load: a malformed gate must
	// fail verify, but not unrelated commands (status, sync, doctor) that load
	// the same manifest.
	if prev.Verify != nil {
		for _, g := range prev.Verify.Gates {
			if err := g.Validate(); err != nil {
				return Result{}, fmt.Errorf("invalid verify gate in %s: %w", manifest.FileName, err)
			}
		}
	}
	gates, err := filterGates(resolveManifestGates(prev, opts.Dir, opts.presetGatesFn, opts.lookPathFn), opts.Gates)
	if err != nil {
		return Result{}, err
	}
	res := Result{
		Dir:      opts.Dir,
		Preset:   prev.Preset,
		Modules:  prev.Modules,
		Rounds:   verifyRounds,
		FailFast: opts.FailFast,
		Passed:   true,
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
	if opts.Hooks.OnPlan != nil {
		opts.Hooks.OnPlan(gates, verifyRounds)
	}

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	for round := 1; round <= verifyRounds; round++ {
		for _, g := range gates {
			// A cancellation that arrives between two gates must stop the run
			// too — no gate is started after the caller gave up.
			if ctx.Err() != nil {
				return cancelledResult(res, round), nil
			}
			run, runErr := runGate(ctx, opts.Dir, g, round, opts.Hooks)
			if runErr != nil {
				return Result{}, runErr
			}
			res.Gates = append(res.Gates, run)
			if run.Cancelled {
				return cancelledResult(res, round), nil
			}
			if run.ExitCode != 0 {
				res.Passed = false
				res.Failed++
				if opts.FailFast {
					// --fail-fast: later gates and rounds never run, so a slow
					// suite cannot bury the first real failure.
					res.Aborted = true
					res.Rounds = round
					return res, nil
				}
			}
		}
	}

	res.FlakyGates = flakyGates(res.Gates)
	return res, nil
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

// cancelledResult marks a run stopped by the caller's Context: the gate list is
// incomplete, so Passed stays false and Rounds counts only the rounds that
// actually started a gate.
func cancelledResult(res Result, round int) Result {
	executed := round
	if n := len(res.Gates); n > 0 {
		executed = res.Gates[n-1].Round
	}
	res.Passed = false
	res.Cancelled = true
	res.Rounds = executed
	res.Note = "verification was cancelled before every gate ran; the result is incomplete"
	return res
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
		if _, ok := byName[g.Name]; !ok {
			byName[g.Name] = g
			available = append(available, g.Name)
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

// runGate executes one gate command in the target directory, bounded by the
// gate timeout (defaultGateTimeout, overridable via QAKIT_VERIFY_TIMEOUT) and
// by the caller's ctx (a cancelled request kills the gate's process tree).
func runGate(parent context.Context, dir string, gate GateCommand, round int, hooks Hooks) (GateRun, error) {
	if len(gate.Command) == 0 {
		return GateRun{}, fmt.Errorf("gate %q has an empty command", gate.Name)
	}
	timeout, err := gateTimeout()
	if err != nil {
		return GateRun{}, err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	finish := func(run GateRun) (GateRun, error) {
		if hooks.OnFinish != nil {
			hooks.OnFinish(run)
		}
		return run, nil
	}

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
	// One writer for stdout and stderr: exec dedupes identical writers, so the
	// streamed lines stay in order, and the buffer still holds the tail.
	stream := newLineStreamer(gate.Name, round, hooks)
	cmd.Stdout = stream
	cmd.Stderr = stream

	if hooks.OnStart != nil {
		hooks.OnStart(gate, round)
	}

	start := time.Now()
	err = cmd.Start()
	if err != nil {
		duration := time.Since(start).Milliseconds()
		return finish(GateRun{
			Gate:       gate.Name,
			Command:    gate.Command,
			Round:      round,
			ExitCode:   -1,
			DurationMs: duration,
			Output:     strings.TrimSpace(err.Error()),
		})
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
	stream.flush()
	duration := time.Since(start).Milliseconds()
	out := stream.Bytes()

	run := GateRun{
		Gate:       gate.Name,
		Command:    gate.Command,
		Round:      round,
		DurationMs: duration,
	}
	appendOutput := func(s string) {
		run.Output = strings.TrimSpace(strings.TrimSpace(run.Output) + "\n" + strings.TrimSpace(s))
	}
	output := strings.TrimSpace(string(out))
	if len(output) > verifyOutputTail {
		run.Output = "...\n" + output[len(output)-verifyOutputTail:]
	} else if stream.truncated {
		run.Output = "...\n" + output
	} else {
		run.Output = output
	}
	if parent.Err() != nil {
		// The caller cancelled mid-gate (MCP notifications/cancelled, Ctrl-C,
		// or caller deadline): the tree was killed, so the exit code belongs to
		// the killer, not to the gate. Report it as cancelled instead of a bogus
		// failure or gate timeout.
		run.Cancelled = true
		run.ExitCode = -1
		appendOutput("gate cancelled by the caller and killed; its result is not a test verdict")
		return finish(run)
	}
	if ctx.Err() == context.DeadlineExceeded {
		run.TimedOut = true
		run.ExitCode = -1
		appendOutput(fmt.Sprintf("gate timed out after %s and was killed (raise QAKIT_VERIFY_TIMEOUT if this gate legitimately needs longer)", timeout))
		return finish(run)
	}
	if err != nil {
		var exitErr *exec.ExitError
		switch {
		case cmd.ProcessState != nil:
			// The process did exit: report its real exit code. Wait can still
			// return an error here (e.g. WaitDelay expired because a leftover
			// background child keeps the output pipes open) — that must not
			// turn a successful gate into exit -1.
			run.ExitCode = cmd.ProcessState.ExitCode()
			if !errors.As(err, &exitErr) {
				appendOutput(err.Error())
			}
		case errors.As(err, &exitErr):
			run.ExitCode = exitErr.ExitCode()
		default:
			// The command could not be started at all.
			run.ExitCode = -1
			appendOutput(err.Error())
		}
	}
	return finish(run)
}

// streamerBufLimit bounds the in-memory tail retained by lineStreamer so a
// noisy gate cannot exhaust memory in long-lived processes (e.g. `qakit mcp`).
const streamerBufLimit = verifyOutputTail * 2

// pendingLimit bounds the unconsumed pending buffer: a gate that emits
// megabytes without a newline must not grow it without bound.
const pendingLimit = 64 * 1024

// lineStreamer buffers a bounded tail of a gate's output while forwarding
// complete lines to VerifyHooks.OnOutput, so callers can show progress live.
type lineStreamer struct {
	buf       bytes.Buffer
	truncated bool
	pending   []byte
	gate      string
	round     int
	hooks     Hooks
}

func newLineStreamer(gate string, round int, hooks Hooks) *lineStreamer {
	return &lineStreamer{gate: gate, round: round, hooks: hooks}
}

func (s *lineStreamer) appendTail(p []byte) {
	if len(p) >= streamerBufLimit {
		s.buf.Reset()
		s.buf.Write(p[len(p)-streamerBufLimit:])
		s.truncated = true
		return
	}
	if s.buf.Len()+len(p) > streamerBufLimit {
		excess := s.buf.Len() + len(p) - streamerBufLimit
		keep := append([]byte(nil), s.buf.Bytes()[excess:]...)
		s.buf.Reset()
		s.buf.Write(keep)
		s.truncated = true
	}
	s.buf.Write(p)
}

func (s *lineStreamer) Write(p []byte) (int, error) {
	s.appendTail(p)
	if s.hooks.OnOutput == nil {
		return len(p), nil
	}
	s.pending = append(s.pending, p...)
	for {
		idx := bytes.IndexByte(s.pending, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(string(s.pending[:idx]), "\r")
		s.pending = s.pending[idx+1:]
		s.hooks.OnOutput(s.gate, s.round, line)
	}
	// Bound the pending buffer AFTER line splitting: a single Write larger
	// than the limit with multiple complete lines must not drop them.
	if len(s.pending) > pendingLimit {
		s.pending = append([]byte(nil), s.pending[len(s.pending)-pendingLimit:]...)
	}
	return len(p), nil
}

// flush emits a trailing line that never got its newline.
func (s *lineStreamer) flush() {
	if s.hooks.OnOutput != nil && len(s.pending) > 0 {
		s.hooks.OnOutput(s.gate, s.round, strings.TrimRight(string(s.pending), "\r"))
		s.pending = nil
	}
}

func (s *lineStreamer) Bytes() []byte { return s.buf.Bytes() }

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
