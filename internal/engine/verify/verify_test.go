package verify

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// TestVerifyHelperProcess is not a real test: it is re-executed as the gate
// command by TestVerify* and exits with the status named in QAKIT_VERIFY_HELPER.
func TestVerifyHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_VERIFY_HELPER_RUN") != "1" {
		return // regular suite run, not a helper child
	}
	switch os.Getenv("QAKIT_VERIFY_HELPER") {
	case "pass":
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "helper gate failure")
		os.Exit(7)
	case "flip":
		// Pass on the first call, fail on every later one: a flaky gate.
		marker := os.Getenv("QAKIT_VERIFY_FLIP_MARKER")
		if _, err := os.Stat(marker); err == nil {
			os.Exit(1)
		}
		if err := os.WriteFile(marker, nil, 0o644); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "hang":
		// Killed by the gate timeout in TestVerifyGateTimesOut.
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="helper subprocess intentionally hangs to test gate timeout"
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "hang-tree":
		// Hang while a child keeps our stdout pipe open — the timeout must
		// still end the gate (WaitDelay + whole-tree kill).
		child := exec.Command(os.Args[0], "-test.run=TestVerifyHelperProcess")
		child.Env = append(os.Environ(), "QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=hang")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(3)
		}
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="helper subprocess intentionally hangs with child process for tree-kill test"
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "bg-child":
		// Exit 0 immediately but leave a background child holding the stdout
		// pipe open: WaitDelay fires, yet the gate must report exit 0.
		child := exec.Command(os.Args[0], "-test.run=TestVerifyHelperProcess")
		child.Env = append(os.Environ(), "QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=hang")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(3)
		}
		fmt.Fprintln(os.Stdout, "started")
		os.Exit(0)
	default:
		os.Exit(3)
	}
}

func verifyTestManifest(t *testing.T, dir, preset string) {
	t.Helper()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.4.5",
		Preset:        preset,
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
}

func TestVerifyRunsGatesTwiceAndReportsFailures(t *testing.T) {
	helperGate := func(name, behavior string) GateCommand {
		return GateCommand{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
			Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=" + behavior},
		}
	}

	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	// 1. Both gates pass in both rounds.
	res, err := Run(Options{
		Dir:           dir,
		presetGatesFn: staticGates(helperGate("gate-a", "pass"), helperGate("gate-b", "pass")),
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed || res.Failed != 0 || len(res.Gates) != 4 || res.Rounds != 2 {
		t.Fatalf("expected 4 green gate runs over 2 rounds, got %+v", res)
	}

	// 2. A failing gate is reported with its round and exit code.
	res, err = Run(Options{
		Dir:           dir,
		presetGatesFn: staticGates(helperGate("gate-a", "pass"), helperGate("gate-b", "fail")),
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if res.Passed || res.Failed == 0 {
		t.Fatalf("expected failures to fail Verify, got %+v", res)
	}
	var failing []GateRun
	for _, g := range res.Gates {
		if g.ExitCode != 0 {
			failing = append(failing, g)
		}
	}
	if len(failing) != 2 || failing[0].Round != 1 || failing[1].Round != 2 {
		t.Fatalf("expected the failing gate in both rounds, got %+v", failing)
	}
	if !strings.Contains(failing[0].Output, "helper gate failure") {
		t.Fatalf("expected captured output tail, got %q", failing[0].Output)
	}

	// 3. A command that cannot start is a failed run, not a Verify error.
	res, err = Run(Options{
		Dir:           dir,
		presetGatesFn: staticGates(GateCommand{Name: "broken", Command: []string{"qakit-definitely-missing-binary-xyz"}}),
	})
	if err != nil {
		t.Fatalf("Verify must not error on a missing binary: %v", err)
	}
	if res.Passed || res.Gates[0].ExitCode != -1 {
		t.Fatalf("expected unstartable gate to fail with code -1, got %+v", res.Gates[0])
	}
}

func TestVerifyWithoutGatesReportsNote(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "ai-overlay")

	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if res.Passed || len(res.Gates) != 0 || res.Rounds != 0 || res.Note == "" || !strings.Contains(res.Note, "ai-overlay") {
		t.Fatalf("expected passed=false with a no-gates note and zero rounds for ai-overlay, got %+v", res)
	}
}

func TestVerifyGateTimesOut(t *testing.T) {
	t.Setenv("QAKIT_VERIFY_TIMEOUT", "1s")

	hangGate := GateCommand{
		Name:    "hang",
		Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
		Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=hang"},
	}
	hangTreeGate := GateCommand{
		Name:    "hang-tree",
		Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
		Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=hang-tree"},
	}

	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	for _, gate := range []GateCommand{hangGate, hangTreeGate} {
		start := time.Now()
		res, err := Run(Options{Dir: dir, presetGatesFn: staticGates(gate)})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("Verify failed: %v", err)
		}
		// 1s timeout + 2s WaitDelay per round; the tree case must not hang on
		// the grandchild's inherited stdout (that was the 26s bug).
		if elapsed > 20*time.Second {
			t.Fatalf("gate %q: verify did not stop near the timeout, took %s", gate.Name, elapsed)
		}
		if res.Passed || res.Failed != 2 || len(res.Gates) != 2 {
			t.Fatalf("gate %q: expected both rounds to fail, got %+v", gate.Name, res)
		}
		for _, g := range res.Gates {
			if !g.TimedOut || g.ExitCode != -1 {
				t.Fatalf("gate %q: expected timed-out gate run, got %+v", gate.Name, g)
			}
			if !strings.Contains(g.Output, "gate timed out after") {
				t.Fatalf("gate %q: expected timeout explanation in output, got %q", gate.Name, g.Output)
			}
		}
	}
}

func TestVerifyRejectsInvalidTimeoutEnv(t *testing.T) {
	t.Setenv("QAKIT_VERIFY_TIMEOUT", "not-a-duration")

	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	if _, err := Run(Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), "QAKIT_VERIFY_TIMEOUT") {
		t.Fatalf("expected an error naming QAKIT_VERIFY_TIMEOUT, got %v", err)
	}
}

func TestDefaultPresetGates(t *testing.T) {
	if gates := defaultPresetGates("ai-overlay"); gates != nil {
		t.Fatalf("ai-overlay must have no gates, got %+v", gates)
	}
	for _, preset := range []string{"api-only", "web-e2e", "perf-k6", "go-api", "python-pytest", "vitest", "pact", "llm-evals", "qa-tooling"} {
		if gates := defaultPresetGates(preset); len(gates) == 0 {
			t.Fatalf("preset %s must define gates", preset)
		}
	}
	// Round 2 must really re-run Go tests, not replay the test cache.
	goTests := defaultPresetGates("go-api")[1]
	want := []string{"go", "test", "-count=1", "./..."}
	if strings.Join(goTests.Command, " ") != strings.Join(want, " ") {
		t.Fatalf("go-api test gate = %v, want %v", goTests.Command, want)
	}
	// TypeScript presets include the Biome lint gate ahead of typecheck.
	for _, preset := range []string{"api-only", "web-e2e", "perf-k6", "vitest", "pact", "llm-evals", "qa-tooling"} {
		gates := defaultPresetGates(preset)
		if gates[0].Name != "lint" || strings.Join(gates[0].Command, " ") != "npm run lint" {
			t.Fatalf("%s first gate = %+v, want Biome lint gate", preset, gates[0])
		}
	}
}

func TestResolvePresetGatesIncludesGolangCILintWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	fakeLookPath := func(file string) (string, error) { return "/usr/bin/" + file, nil }

	// Without .golangci.yml, golangci-lint is not added.
	if gates := resolvePresetGates("go-api", dir, nil, fakeLookPath); len(gates) != 2 {
		t.Fatalf("expected 2 gates without .golangci.yml, got %+v", gates)
	}

	// With .golangci.yml and binary present, lint gate is appended.
	if err := os.WriteFile(dir+"/.golangci.yml", []byte("version: \"2\"\n"), 0o644); err != nil {
		t.Fatalf("write .golangci.yml: %v", err)
	}
	gates := resolvePresetGates("go-api", dir, nil, fakeLookPath)
	if len(gates) != 3 || gates[2].Name != "lint" {
		t.Fatalf("expected 3 gates with golangci-lint appended, got %+v", gates)
	}

	// Every preset that ships code gates picks up the repo's own linter, so a
	// polyglot repository does not silently skip the configuration it committed.
	for _, preset := range []string{"api-only", "vitest", "pact", "llm-evals", "qa-tooling", "perf-k6", "web-e2e"} {
		presetGates := resolvePresetGates(preset, dir, nil, fakeLookPath)
		last := presetGates[len(presetGates)-1]
		if last.Name != "lint" || strings.Join(last.Command, " ") != "golangci-lint run ./..." {
			t.Errorf("%s: expected golangci-lint appended as the last gate, got %+v", preset, presetGates)
		}
	}

	// python-pytest keeps its runner-wrapped gates: ruff, not a Go linter.
	if pyGates := resolvePresetGates("python-pytest", dir, nil, fakeLookPath); len(pyGates) != 3 || pyGates[0].Name != "lint" || !strings.Contains(pyGates[0].Command[0], "ruff") {
		t.Errorf("python-pytest: expected the ruff gate to stay first and no golangci-lint, got %+v", pyGates)
	}

	// ai-overlay ships no code gates, so a Go repository (such as qakit itself)
	// keeps the gates it declares in .qakit.json instead of an implicit lint run.
	if overlayGates := resolvePresetGates("ai-overlay", dir, nil, fakeLookPath); len(overlayGates) != 0 {
		t.Errorf("ai-overlay: expected no preset gates, got %+v", overlayGates)
	}
}

func TestVerifyUsesManifestCustomGatesOnAIOverlay(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				{
					Name:    "custom-check",
					Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
				},
			},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	t.Setenv("QAKIT_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_VERIFY_HELPER", "pass")

	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed || res.Rounds != 2 || len(res.Gates) != 2 || res.Gates[0].Gate != "custom-check" {
		t.Fatalf("expected custom manifest gates to run twice and pass on ai-overlay, got %+v", res)
	}
}

// A gate whose command exits 0 but leaves a background child holding the
// output pipes must still report exit code 0 — the WaitDelay error from
// cmd.Wait must not turn a successful gate into -1.
func TestVerifyGateBackgroundChildKeepsExitCodeZero(t *testing.T) {
	gate := GateCommand{
		Name:    "bg-child",
		Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
		Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=bg-child"},
	}

	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	start := time.Now()
	res, err := Run(Options{Dir: dir, presetGatesFn: staticGates(gate)})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Fatalf("gate was not bounded by WaitDelay, took %s", elapsed)
	}
	if len(res.Gates) == 0 {
		t.Fatalf("expected gate runs in result")
	}
	for _, g := range res.Gates {
		if g.ExitCode != 0 {
			t.Fatalf("gate %s: expected exit 0 despite background child, got %d (output: %s)", g.Gate, g.ExitCode, g.Output)
		}
	}
	if !res.Passed {
		t.Fatalf("expected verify to pass, got %+v", res)
	}
}

// staticGates returns a preset-gate resolver that always returns gates.
func staticGates(gates ...GateCommand) func(string) []GateCommand {
	return func(string) []GateCommand { return gates }
}

func verifyHelperGate(t *testing.T, name, behavior string) GateCommand {
	t.Helper()
	return GateCommand{
		Name:    name,
		Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
		Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=" + behavior},
	}
}

// --fail-fast must stop at the first failing gate run: later gates and the
// second round never execute, and the result says so instead of implying the
// remaining gates passed.
func TestVerifyFailFastStopsAfterFirstFailure(t *testing.T) {
	failing := verifyHelperGate(t, "failing", "fail")
	passing := verifyHelperGate(t, "passing", "pass")
	gatesFn := staticGates(failing, passing)

	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	res, err := Run(Options{Dir: dir, FailFast: true, presetGatesFn: gatesFn})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Aborted || res.Passed || res.Failed != 1 {
		t.Fatalf("expected an aborted run with exactly one failure, got %+v", res)
	}
	if len(res.Gates) != 1 || res.Gates[0].Gate != "failing" || res.Rounds != 1 {
		t.Fatalf("expected only the first failing run and one round, got %+v", res)
	}
	if len(res.ConfiguredGates) != 2 {
		t.Fatalf("expected both configured gates reported, got %v", res.ConfiguredGates)
	}

	// Without --fail-fast the same gates keep running to the end.
	res, err = Run(Options{Dir: dir, presetGatesFn: gatesFn})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if res.Aborted || len(res.Gates) != 4 || res.Rounds != 2 {
		t.Fatalf("expected the full 4 gate runs without --fail-fast, got %+v", res)
	}
}

// --gate narrows the run to the named gates and rejects typos with the
// available names instead of silently running everything.
func TestVerifyGateSelection(t *testing.T) {
	gatesFn := staticGates(
		verifyHelperGate(t, "lint", "pass"),
		verifyHelperGate(t, "tests", "pass"),
	)
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	res, err := Run(Options{Dir: dir, Gates: []string{" tests ", ""}, presetGatesFn: gatesFn})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if len(res.Gates) != 2 || res.ConfiguredGates[0] != "tests" {
		t.Fatalf("expected only the tests gate over two rounds, got %+v", res)
	}
	for _, g := range res.Gates {
		if g.Gate != "tests" {
			t.Fatalf("unexpected gate %q in a filtered run", g.Gate)
		}
	}
	if !res.Passed || res.Rounds != 2 {
		t.Fatalf("expected a green two-round run for the selected gate, got %+v", res)
	}

	_, err = Run(Options{Dir: dir, Gates: []string{"tset"}, presetGatesFn: gatesFn})
	if err == nil || !strings.Contains(err.Error(), "unknown gate \"tset\"") || !strings.Contains(err.Error(), "lint, tests") {
		t.Fatalf("expected an unknown-gate error listing the available gates, got %v", err)
	}

	// A preset without gates cannot match anything: the error must say that
	// instead of reporting a silent no-op.
	empty := t.TempDir()
	verifyTestManifest(t, empty, "ai-overlay")
	if _, err := Run(Options{Dir: empty, Gates: []string{"lint"}}); err == nil || !strings.Contains(err.Error(), "no gates are configured") {
		t.Fatalf("expected a no-gates error, got %v", err)
	}
}

// Live progress: hooks fire around each run and stream output lines while the
// gate is still running.
func TestVerifyHooksStreamProgress(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	var events []string
	hooks := Hooks{
		OnStart: func(gate GateCommand, round int) {
			events = append(events, fmt.Sprintf("start:%s:%d", gate.Name, round))
		},
		OnOutput: func(gate string, round int, line string) {
			events = append(events, fmt.Sprintf("out:%s:%d:%s", gate, round, line))
		},
		OnFinish: func(run GateRun) {
			events = append(events, fmt.Sprintf("finish:%s:%d:%d", run.Gate, run.Round, run.ExitCode))
		},
	}

	res, err := Run(Options{
		Dir:           dir,
		Hooks:         hooks,
		FailFast:      true,
		presetGatesFn: staticGates(verifyHelperGate(t, "failing", "fail")),
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Aborted || len(res.Gates) != 1 {
		t.Fatalf("expected a single aborted run, got %+v", res)
	}
	if len(events) < 3 || events[0] != "start:failing:1" {
		t.Fatalf("expected start before any output, got %v", events)
	}
	if last := events[len(events)-1]; last != "finish:failing:1:7" {
		t.Fatalf("expected the run to finish with exit 7, got %q (%v)", last, events)
	}
	found := false
	for _, e := range events {
		if strings.HasPrefix(e, "out:failing:1:") && strings.Contains(e, "helper gate failure") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the gate's stderr streamed as a line, got %v", events)
	}
}

// A cancelled context (MCP notifications/cancelled, Ctrl-C) must kill the
// running gate and stop the run instead of reporting a bogus verdict.
func TestVerifyCancelledContextStopsRun(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="allow helper gate subprocess to start before cancelling context"
		time.Sleep(300 * time.Millisecond)
		cancel()
	}()
	defer cancel()

	start := time.Now()
	res, err := Run(Options{
		Dir:           dir,
		Context:       ctx,
		presetGatesFn: staticGates(verifyHelperGate(t, "hang", "hang"), verifyHelperGate(t, "later", "pass")),
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("cancellation took %s; the hanging gate was not killed", elapsed)
	}
	if !res.Cancelled || res.Passed {
		t.Fatalf("expected a cancelled, not-passed result, got %+v", res)
	}
	if len(res.Gates) != 1 || !res.Gates[0].Cancelled || res.Gates[0].Gate != "hang" {
		t.Fatalf("expected only the hanging gate, recorded as cancelled, got %+v", res.Gates)
	}
	if res.Gates[0].ExitCode != -1 {
		t.Fatalf("expected exit -1 for a killed gate, got %d", res.Gates[0].ExitCode)
	}
	if res.Rounds != 1 {
		t.Fatalf("expected round 1, got %d", res.Rounds)
	}
	if !strings.Contains(res.Note, "cancelled") {
		t.Fatalf("expected an explicit cancelled note, got %q", res.Note)
	}
}

// A cancellation that arrives between two gates must stop the run before the
// next gate is started.
func TestVerifyCancelledBetweenGatesStartsNothingNew(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	ctx, cancel := context.WithCancel(context.Background())
	res, err := Run(Options{
		Dir:           dir,
		Context:       ctx,
		presetGatesFn: staticGates(verifyHelperGate(t, "first", "pass")),
		Hooks: Hooks{
			OnFinish: func(GateRun) { cancel() },
		},
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Cancelled || res.Passed {
		t.Fatalf("expected cancellation to be reported, not a pass, got %+v", res)
	}
	if len(res.Gates) != 1 {
		t.Fatalf("expected the second round to be skipped, got %d runs", len(res.Gates))
	}
	if res.Rounds != 1 {
		t.Fatalf("expected Rounds to name the interrupted round, got %d", res.Rounds)
	}
}

// OnPlan fires once with the resolved gate list, so callers can publish a
// progress total before the first gate starts.
func TestVerifyOnPlanReportsResolvedGates(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	var planGates []string
	rounds := 0
	planCalls := 0
	res, err := Run(Options{
		Dir:           dir,
		presetGatesFn: staticGates(verifyHelperGate(t, "one", "pass"), verifyHelperGate(t, "two", "pass")),
		Hooks: Hooks{
			OnPlan: func(gates []GateCommand, r int) {
				planCalls++
				rounds = r
				for _, g := range gates {
					planGates = append(planGates, g.Name)
				}
			},
		},
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if planCalls != 1 {
		t.Fatalf("expected exactly one OnPlan call, got %d", planCalls)
	}
	if strings.Join(planGates, ",") != "one,two" || rounds != verifyRounds {
		t.Fatalf("unexpected plan: gates=%v rounds=%d", planGates, rounds)
	}
	if len(res.Gates) != 2*verifyRounds {
		t.Fatalf("expected %d runs, got %d", 2*verifyRounds, len(res.Gates))
	}
}

func TestLineStreamerBoundsMemory(t *testing.T) {
	s := newLineStreamer("noisy", 1, Hooks{})
	chunk := bytes.Repeat([]byte("a"), 1024)
	for range 64 {
		if _, err := s.Write(chunk); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	if !s.truncated {
		t.Fatalf("expected truncated=true after writing 64 KiB")
	}
	if len(s.Bytes()) > streamerBufLimit {
		t.Fatalf("buffer exceeded limit: got %d, max %d", len(s.Bytes()), streamerBufLimit)
	}
}

func TestCallerDeadlineReportsCancelledNotTimedOut(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	res, err := Run(Options{
		Dir:           dir,
		Context:       ctx,
		presetGatesFn: staticGates(verifyHelperGate(t, "slow", "hang")),
	})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Cancelled {
		t.Fatalf("expected res.Cancelled=true on caller deadline, got %+v", res)
	}
	if len(res.Gates) != 1 || !res.Gates[0].Cancelled || res.Gates[0].TimedOut {
		t.Fatalf("expected gate Cancelled=true TimedOut=false, got %+v", res.Gates)
	}

	var junitBuf, sarifBuf bytes.Buffer
	if err := WriteJUnit(&junitBuf, res); err != nil {
		t.Fatalf("WriteJUnit: %v", err)
	}
	if !strings.Contains(junitBuf.String(), `type="cancelled"`) {
		t.Errorf("expected cancelled failure type in JUnit, got:\n%s", junitBuf.String())
	}
	if err := WriteSARIF(&sarifBuf, res, "1.0.0"); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	if !strings.Contains(sarifBuf.String(), `"cancelled": true`) {
		t.Errorf("expected cancelled:true in SARIF, got:\n%s", sarifBuf.String())
	}
}

// TestVerifyRejectsMalformedManifestGates verifies that verify (not
// manifest.Load) rejects custom gates with a bad env entry, an empty name, or
// an empty command, before any gate runs.
func TestVerifyRejectsMalformedManifestGates(t *testing.T) {
	for name, gate := range map[string]manifest.VerifyGate{
		"bad env":       {Name: "lint", Command: []string{"true"}, Env: []string{"NOEQUALS"}},
		"empty key":     {Name: "lint", Command: []string{"true"}, Env: []string{"=value"}},
		"empty name":    {Name: " ", Command: []string{"true"}},
		"empty command": {Name: "lint"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := manifest.Save(dir, manifest.Manifest{
				SchemaVersion: manifest.SchemaVersion,
				QakitVersion:  "0.4.5",
				Preset:        "ai-overlay",
				Adapters:      []string{"agy"},
				Files:         map[string]manifest.FileEntry{},
				Verify:        &manifest.VerifyConfig{Gates: []manifest.VerifyGate{gate}},
			}); err != nil {
				t.Fatalf("save manifest: %v", err)
			}
			_, err := Run(Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), "invalid verify gate") {
				t.Fatalf("Run error = %v, want invalid verify gate", err)
			}
		})
	}
}

func TestResolvePresetGatesRunsPythonToolsInProjectEnvironment(t *testing.T) {
	onPath := func(names ...string) func(string) (string, error) {
		return func(file string) (string, error) {
			for _, n := range names {
				if n == file {
					return "/usr/bin/" + file, nil
				}
			}
			return "", fmt.Errorf("%s not found", file)
		}
	}
	commands := func(gates []GateCommand) []string {
		out := make([]string, 0, len(gates))
		for _, g := range gates {
			out = append(out, strings.Join(g.Command, " "))
		}
		return out
	}

	// No lockfile, no venv: tools come from PATH, unchanged.
	dir := t.TempDir()
	if got := commands(resolvePresetGates("python-pytest", dir, nil, onPath("uv"))); got[0] != "ruff check ." {
		t.Fatalf("system gates = %q", got)
	}

	// uv.lock with uv on PATH: every gate runs through `uv run --frozen`.
	if err := os.WriteFile(filepath.Join(dir, "uv.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want := []string{"uv run --frozen --all-extras ruff check .", "uv run --frozen --all-extras mypy src tests", "uv run --frozen --all-extras pytest -q"}
	if got := commands(resolvePresetGates("python-pytest", dir, nil, onPath("uv"))); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("uv gates = %q, want %q", got, want)
	}

	// Other presets are never wrapped.
	if got := commands(resolvePresetGates("api-only", dir, nil, onPath("uv"))); got[0] != "npm run lint" {
		t.Fatalf("api-only gates wrapped: %q", got)
	}
}

func TestVerifyRejectsDuplicateCustomGateNames(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				{Name: "tests", Command: []string{"echo", "1"}},
				{Name: "tests", Command: []string{"echo", "2"}},
			},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), "duplicate gate name") {
		t.Fatalf("expected duplicate gate name error, got %v", err)
	}
}

func TestTrimLeftUTF8(t *testing.T) {
	s := "żółć"
	// Drop the first byte of the 2-byte UTF-8 rune 'ż' (0xC5 0xBC): trimLeftUTF8
	// must skip the stray continuation byte 0xBC so the remainder is valid UTF-8.
	got := trimLeftUTF8(s[1:])
	if got != "ółć" {
		t.Fatalf("trimLeftUTF8(%q) = %q, want %q", s[1:], got, "ółć")
	}
}

func TestVerifyRoundsAndTimeoutOptions(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")

	res, err := Run(Options{
		Dir:           dir,
		Rounds:        1,
		Timeout:       30 * time.Second,
		presetGatesFn: staticGates(verifyHelperGate(t, "ok", "pass")),
	})
	if err != nil {
		t.Fatalf("Run(Rounds=1): %v", err)
	}
	if !res.Passed || res.Rounds != 1 || len(res.Gates) != 1 {
		t.Fatalf("expected 1 passing round, got %+v", res)
	}
	if _, err := Run(Options{Dir: dir, Rounds: -1}); err == nil {
		t.Fatal("expected error for negative Rounds")
	}
	if _, err := Run(Options{Dir: dir, Timeout: -time.Second}); err == nil {
		t.Fatal("expected error for negative Timeout")
	}
}

// Monorepo inheritance: a workspace whose manifest declares "extends" and
// defines no gates of its own runs the root's verify block, and the result
// names where the gates came from.
func TestVerifyRunsInheritedGatesFromExtendsRoot(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	rootGate := manifest.VerifyGate{
		Name:    "root-gate",
		Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
	}
	if err := manifest.Save(root, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify:        &manifest.VerifyConfig{Gates: []manifest.VerifyGate{rootGate}},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save root manifest: %v", err)
	}
	if err := manifest.Save(ws, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Extends:       "..",
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save workspace manifest: %v", err)
	}
	t.Setenv("QAKIT_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_VERIFY_HELPER", "pass")

	res, err := Run(Options{Dir: ws})
	if err != nil {
		t.Fatalf("verify in an extending workspace: %v", err)
	}
	if len(res.ConfiguredGates) != 1 || res.ConfiguredGates[0] != "root-gate" {
		t.Fatalf("the workspace must run the inherited root gate, got %+v", res.ConfiguredGates)
	}
	if res.GatesFrom != root {
		t.Fatalf("the result must name the gate source directory, got %q", res.GatesFrom)
	}
	if !res.Passed || res.Rounds != 2 {
		t.Fatalf("inherited gates follow the green-twice contract, got %+v", res)
	}

	// The workspace's own gates still win over the inherited block.
	ownGate := rootGate
	ownGate.Name = "own-gate"
	if err := manifest.Save(ws, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Extends:       "..",
		Verify:        &manifest.VerifyConfig{Gates: []manifest.VerifyGate{ownGate}},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	res, err = Run(Options{Dir: ws})
	if err != nil {
		t.Fatalf("verify with own gates: %v", err)
	}
	if len(res.ConfiguredGates) != 1 || res.ConfiguredGates[0] != "own-gate" || res.GatesFrom != "" {
		t.Fatalf("own gates must win and GatesFrom stay empty, got %+v", res)
	}
}

// --tags selects tagged gates (plus all untagged ones) declared in
// .qakit.json verify.gates. The skipped gates must be named in the result, an
// unknown tag must fail loudly, and a repo without any tagged gates must
// refuse the selection instead of running only the untagged gates.
func TestVerifyTagSelection(t *testing.T) {
	helper := func(name, behavior string, tags ...string) manifest.VerifyGate {
		return manifest.VerifyGate{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
			Env:     []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=" + behavior},
			Tags:    tags,
		}
	}
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				helper("lint", "pass"),
				helper("tests-smoke", "pass", "smoke"),
				helper("tests-regression", "pass", "regression"),
			},
		},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{Dir: dir, Tags: []string{"SMOKE"}, Rounds: 1})
	if err != nil {
		t.Fatalf("tagged run: %v", err)
	}
	if !res.Passed || len(res.Gates) != 2 {
		t.Fatalf("smoke must run lint+tests-smoke once and pass, got %+v", res)
	}
	if strings.Join(res.ConfiguredGates, ",") != "lint,tests-smoke" {
		t.Fatalf("unexpected configured gates: %v", res.ConfiguredGates)
	}
	if len(res.SkippedGates) != 1 || res.SkippedGates[0] != "tests-regression" {
		t.Fatalf("the skipped gate must be named, got %v", res.SkippedGates)
	}
	if len(res.Tags) != 1 || res.Tags[0] != "smoke" {
		t.Fatalf("the result must carry the normalized tags, got %v", res.Tags)
	}
	if !strings.Contains(res.Note, "tests-regression") {
		t.Fatalf("the note must explain the skipped gate, got %q", res.Note)
	}

	// Unknown tag: an error naming the available tags, nothing runs.
	if _, err := Run(Options{Dir: dir, Tags: []string{"smok"}, Rounds: 1}); err == nil ||
		!strings.Contains(err.Error(), `unknown tag "smok"`) || !strings.Contains(err.Error(), "regression") {
		t.Fatalf("unknown tag must fail with the available tags, got %v", err)
	}

	// A preset whose default gates carry no tags refuses the selection.
	plain := t.TempDir()
	verifyTestManifest(t, plain, "api-only")
	if _, err := Run(Options{Dir: plain, Tags: []string{"smoke"}, Rounds: 1}); err == nil ||
		!strings.Contains(err.Error(), "no gates are tagged") {
		t.Fatalf("untagged preset must refuse --tags, got %v", err)
	}
}

// --tags is applied before --shard/--changed, so the unknown-tag check sees
// the full resolved gate list: a tag living on another shard is not an error,
// the shard simply skips that gate afterwards.
func TestVerifyTagsApplyBeforeShard(t *testing.T) {
	dir := t.TempDir()
	gatesFn := staticGates(
		GateCommand{Name: "lint", Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"}, Env: []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=pass"}},
		GateCommand{Name: "tests-smoke", Tags: []string{"smoke"}, Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"}, Env: []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=pass"}},
		GateCommand{Name: "tests-regression", Tags: []string{"regression"}, Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"}, Env: []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=pass"}},
	)
	verifyTestManifest(t, dir, "api-only")

	// Shard 1/2 of the tag-filtered list [lint, tests-smoke] runs lint only;
	// no "unknown tag" error even though the smoke gate lands on the other shard.
	res, err := Run(Options{Dir: dir, Tags: []string{"smoke"}, ShardIndex: 1, ShardCount: 2, Rounds: 1, presetGatesFn: gatesFn})
	if err != nil {
		t.Fatalf("tags+shard run: %v", err)
	}
	if len(res.ConfiguredGates) != 1 || res.ConfiguredGates[0] != "lint" {
		t.Fatalf("shard 1/2 after tags must run lint only, got %v", res.ConfiguredGates)
	}
	skipped := map[string]bool{}
	for _, s := range res.SkippedGates {
		skipped[s] = true
	}
	if !skipped["tests-smoke"] || !skipped["tests-regression"] {
		t.Fatalf("both tagged gates must be named as skipped, got %v", res.SkippedGates)
	}
}
