package verify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine/dirlock"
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

// Options configures the verify workflow.
type Options struct {
	Dir string
	// Gates limits the run to the named gates (empty runs every resolved gate).
	// Unknown names are an error, never a silent no-op.
	Gates []string
	// Tags narrows the run to gates tagged with any of these labels
	// (case-insensitive, comma-separated on the CLI). Untagged gates always
	// run; a tag matching no gate is an error, never a silent no-op.
	Tags []string
	// ShardIndex and ShardCount split the resolved gate list across CI jobs:
	// shard i of n runs the gates at positions (index mod n) == i-1, so the
	// union of shards 1..n is the full list (0/0 disables sharding).
	ShardIndex int
	ShardCount int
	// ChangedBase narrows the run to gates whose "paths" globs match files
	// changed relative to this git revision ("" disables the filter). Gates
	// without paths always run.
	ChangedBase string
	// FailFast stops the run after the first failing gate run instead of
	// finishing the remaining gates and the second round.
	FailFast bool
	// Rounds overrides how many consecutive rounds to run (0 uses the default
	// verifyRounds = 2 for "green twice in a row"). Negative values are an error.
	Rounds int
	// Timeout overrides the per-gate timeout (0 falls back to QAKIT_VERIFY_TIMEOUT
	// or defaultGateTimeout). Negative values are an error.
	Timeout time.Duration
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
	// It also requires every .qakit.quarantine.json entry to match HEAD, so
	// an agent cannot quarantine (silence) a failing gate on its own.
	RequireCommittedGates bool
	// Now overrides the current clock when checking .qakit.quarantine.json
	// expiry dates (zero uses time.Now().UTC()).
	Now time.Time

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
	Cancelled bool `json:"cancelled,omitempty"`
	// Quarantined reports that this gate failed while covered by an active
	// (unexpired) entry in .qakit.quarantine.json, so it did not fail the run.
	Quarantined bool   `json:"quarantined,omitempty"`
	Output      string `json:"output,omitempty"` // tail, capped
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
	// QuarantinedGates lists gates that failed during this run while covered by
	// an active entry in .qakit.quarantine.json (non-blocking).
	QuarantinedGates []string `json:"quarantinedGates,omitempty"`
	// ExpiredQuarantine lists gates whose .qakit.quarantine.json entry has
	// expired (today > expires). Expired quarantine entries fail the run until
	// removed or stabilized.
	ExpiredQuarantine []string `json:"expiredQuarantine,omitempty"`
	// Shard reports the applied shard selection ("i/n"), empty when off. A
	// passing shard is not a passing suite: only the union of all shards is.
	Shard string `json:"shard,omitempty"`
	// Tags reports the applied --tags selection, empty when off. A tagged run
	// is not a full-suite run: SkippedGates names the gates left out.
	Tags []string `json:"tags,omitempty"`
	// SkippedGates lists gates dropped from the run by --shard or --changed
	// selection, so a green run never implies they were verified.
	SkippedGates []string `json:"skippedGates,omitempty"`
	// GatesFrom names the manifest directory the effective verify block was
	// inherited from via "extends" (empty when the gates are the repo's own).
	GatesFrom string `json:"gatesFrom,omitempty"`
	// Skipped reports that selection removed this entire run — a workspace
	// untouched by `verify --recursive --changed`: nothing was executed and
	// nothing was verified, so Passed stays false and Note explains why.
	Skipped bool   `json:"skipped,omitempty"`
	Note    string `json:"note,omitempty"`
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
	if opts.Rounds < 0 {
		return Result{}, fmt.Errorf("rounds must be positive, got %d", opts.Rounds)
	}
	if opts.Timeout < 0 {
		return Result{}, fmt.Errorf("timeout must be positive, got %s", opts.Timeout)
	}
	rounds := opts.Rounds
	if rounds == 0 {
		rounds = verifyRounds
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

	// Check the workspace's own gates against its HEAD before any inherited
	// block replaces them: inherited gates are checked against the HEAD of
	// the manifest they come from, never against the workspace's.
	if opts.RequireCommittedGates {
		if err := checkCommittedGates(opts.Dir, prev); err != nil {
			return Result{}, err
		}
	}

	// Monorepo inheritance ("extends"): a workspace that defines no gates of
	// its own runs the nearest ancestor's verify block. The provenance lands
	// in Result.GatesFrom so a JSON consumer can tell inherited gates from
	// the workspace's own.
	gatesFrom := ""
	if strings.TrimSpace(prev.Extends) != "" {
		inh, ierr := manifest.ResolveInheritance(opts.Dir)
		if ierr != nil {
			return Result{}, ierr
		}
		if inh.Verify != nil && (prev.Verify == nil || len(prev.Verify.Gates) == 0) {
			prev.Verify = inh.Verify
			gatesFrom = inh.VerifyFrom
			if opts.RequireCommittedGates {
				src, lerr := manifest.Load(gatesFrom)
				if lerr != nil {
					return Result{}, fmt.Errorf("load inherited %s from %s: %w", manifest.FileName, gatesFrom, lerr)
				}
				if cerr := checkCommittedGates(gatesFrom, src); cerr != nil {
					return Result{}, cerr
				}
			}
		}
	}

	// Validate custom gates here, not in manifest.Load: a malformed gate must
	// fail verify, but not unrelated commands (status, sync, doctor) that load
	// the same manifest.
	if prev.Verify != nil {
		seenGates := make(map[string]bool, len(prev.Verify.Gates))
		for _, g := range prev.Verify.Gates {
			if err := g.Validate(); err != nil {
				return Result{}, fmt.Errorf("invalid verify gate in %s: %w", manifest.FileName, err)
			}
			if seenGates[g.Name] {
				return Result{}, fmt.Errorf("invalid verify gate in %s: duplicate gate name %q", manifest.FileName, g.Name)
			}
			seenGates[g.Name] = true
		}
	}
	gates, err := filterGates(resolveManifestGates(prev, opts.Dir, opts.presetGatesFn, opts.lookPathFn), opts.Gates)
	if err != nil {
		return Result{}, err
	}
	// Selection applies after the explicit --gate filter and before anything
	// runs: SkippedGates names what did not execute, so a green shard or
	// tagged run can never be read as a green suite. --tags runs FIRST so its
	// unknown-tag check sees the full resolved gate list, not a list already
	// narrowed by --shard/--changed (a tag living on another shard is not
	// "unknown").
	shard, skipped := "", []string(nil)
	if len(normalizeTags(opts.Tags)) > 0 {
		var skippedTags []string
		var terr error
		gates, skippedTags, terr = applyTags(gates, opts.Tags)
		if terr != nil {
			return Result{}, terr
		}
		skipped = append(skipped, skippedTags...)
	}
	if opts.ShardCount > 0 || opts.ShardIndex > 0 {
		var skippedShard []string
		var serr error
		gates, skippedShard, serr = applyShard(gates, opts.ShardIndex, opts.ShardCount)
		if serr != nil {
			return Result{}, serr
		}
		skipped = append(skipped, skippedShard...)
		shard = fmt.Sprintf("%d/%d", opts.ShardIndex, opts.ShardCount)
	}
	if opts.ChangedBase != "" {
		// Paths are resolved relative to this directory: git reports
		// repository-root-relative paths, gate "paths" globs are written
		// relative to the workspace.
		changed, cerr := ChangedFilesIn(opts.Dir, opts.ChangedBase)
		if cerr != nil {
			return Result{}, cerr
		}
		var skippedChanged []string
		gates, skippedChanged = applyChanged(gates, changed)
		skipped = append(skipped, skippedChanged...)
	}
	qf, err := LoadQuarantine(opts.Dir)
	if err != nil {
		return Result{}, err
	}
	if err := validateQuarantineHorizon(qf, opts.Now); err != nil {
		return Result{}, err
	}
	if opts.RequireCommittedGates {
		if err := checkCommittedQuarantine(opts.Dir, qf); err != nil {
			return Result{}, err
		}
	}
	activeQuarantine, expiredQuarantine := partitionQuarantine(qf, opts.Now)
	res := Result{
		Dir:               opts.Dir,
		Preset:            prev.Preset,
		Modules:           prev.Modules,
		Rounds:            rounds,
		FailFast:          opts.FailFast,
		Shard:             shard,
		Tags:              normalizeTags(opts.Tags),
		GatesFrom:         gatesFrom,
		Passed:            len(expiredQuarantine) == 0,
		ExpiredQuarantine: expiredQuarantine,
	}
	if len(gates) == 0 {
		// No gates means nothing was verified. Passed stays false so JSON
		// consumers (MCP agents) cannot read it as a success; the CLI still
		// exits 0 for this case (nothing failed — nothing ran) but prints an
		// explicit "nothing was verified" line. Rounds is zeroed so the
		// output cannot claim "green 2x".
		res.Passed = false
		res.Rounds = 0
		if len(skipped) > 0 {
			res.SkippedGates = skipped
			res.Note = fmt.Sprintf("every gate was filtered out by selection; skipped: %s", strings.Join(skipped, ", "))
		} else {
			res.Note = fmt.Sprintf("no verification gates configured for preset %q; attach a domain preset to get typecheck/test gates", prev.Preset)
		}
		return res, nil
	}
	if len(skipped) > 0 {
		res.SkippedGates = skipped
		res.Note = fmt.Sprintf("%d gate(s) skipped by shard/changed/tags selection: %s", len(skipped), strings.Join(skipped, ", "))
	}
	for _, g := range gates {
		res.ConfiguredGates = append(res.ConfiguredGates, g.Name)
	}
	timeout := opts.Timeout
	if timeout == 0 {
		var err error
		timeout, err = gateTimeout()
		if err != nil {
			return Result{}, err
		}
	}

	if opts.Hooks.OnPlan != nil {
		opts.Hooks.OnPlan(gates, rounds)
	}

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	quarantinedHit := map[string]bool{}
	for round := 1; round <= rounds; round++ {
		for _, g := range gates {
			// A cancellation that arrives between two gates must stop the run
			// too — no gate is started after the caller gave up.
			if ctx.Err() != nil {
				return cancelledResult(res, round), nil
			}
			run, runErr := runGate(ctx, opts.Dir, g, round, timeout, opts.Hooks)
			if runErr != nil {
				return Result{}, runErr
			}
			if run.Cancelled {
				res.Gates = append(res.Gates, run)
				return cancelledResult(res, round), nil
			}
			if run.ExitCode != 0 {
				if _, ok := activeQuarantine[g.Name]; ok {
					run.Quarantined = true
					if !quarantinedHit[g.Name] {
						quarantinedHit[g.Name] = true
						res.QuarantinedGates = append(res.QuarantinedGates, g.Name)
					}
					res.Gates = append(res.Gates, run)
					continue
				}
				res.Gates = append(res.Gates, run)
				res.Passed = false
				res.Failed++
				if opts.FailFast {
					// --fail-fast: later gates and rounds never run, so a slow
					// suite cannot bury the first real failure.
					res.Aborted = true
					res.Rounds = round
					return res, nil
				}
				continue
			}
			res.Gates = append(res.Gates, run)
		}
	}

	res.FlakyGates = flakyGates(res.Gates)
	return res, nil
}

// cancelledResult marks a run stopped by the caller's Context: the gate list is
// incomplete, so Passed stays false and Rounds counts only the rounds that
// actually started a gate.
func cancelledResult(res Result, _ int) Result {
	executed := 0
	if n := len(res.Gates); n > 0 {
		executed = res.Gates[n-1].Round
	}
	res.Passed = false
	res.Cancelled = true
	res.Rounds = executed
	res.Note = "verification was cancelled before every gate ran; the result is incomplete"
	return res
}

// runGate executes one gate command in the target directory, bounded by the
// gate timeout (defaultGateTimeout, overridable via QAKIT_VERIFY_TIMEOUT) and
// by the caller's ctx (a cancelled request kills the gate's process tree).
func runGate(parent context.Context, dir string, gate GateCommand, round int, overrideTimeout time.Duration, hooks Hooks) (GateRun, error) {
	if len(gate.Command) == 0 {
		return GateRun{}, fmt.Errorf("gate %q has an empty command", gate.Name)
	}
	timeout := overrideTimeout
	if timeout == 0 {
		var err error
		timeout, err = gateTimeout()
		if err != nil {
			return GateRun{}, err
		}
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
	err := cmd.Start()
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
	timedOut := ctx.Err() == context.DeadlineExceeded && parent.Err() == nil
	cancel()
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
		run.Output = "...\n" + trimLeftUTF8(output[len(output)-verifyOutputTail:])
	} else if stream.truncated {
		run.Output = "...\n" + trimLeftUTF8(output)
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
	if timedOut {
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
