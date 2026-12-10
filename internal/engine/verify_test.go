package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"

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
	origGates := presetGates
	t.Cleanup(func() { presetGates = origGates })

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
	presetGates = func(string) []GateCommand {
		return []GateCommand{helperGate("gate-a", "pass"), helperGate("gate-b", "pass")}
	}
	res, err := Verify(VerifyOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed || res.Failed != 0 || len(res.Gates) != 4 || res.Rounds != 2 {
		t.Fatalf("expected 4 green gate runs over 2 rounds, got %+v", res)
	}

	// 2. A failing gate is reported with its round and exit code.
	presetGates = func(string) []GateCommand {
		return []GateCommand{helperGate("gate-a", "pass"), helperGate("gate-b", "fail")}
	}
	res, err = Verify(VerifyOptions{Dir: dir})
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
	presetGates = func(string) []GateCommand {
		return []GateCommand{{Name: "broken", Command: []string{"qakit-definitely-missing-binary-xyz"}}}
	}
	res, err = Verify(VerifyOptions{Dir: dir})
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

	res, err := Verify(VerifyOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed || len(res.Gates) != 0 || res.Note == "" || !strings.Contains(res.Note, "ai-overlay") {
		t.Fatalf("expected a no-gates note for ai-overlay, got %+v", res)
	}
}
