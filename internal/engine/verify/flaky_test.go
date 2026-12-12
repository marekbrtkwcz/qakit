package verify

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFlakyGatesClassification(t *testing.T) {
	runs := []GateRun{
		{Gate: "lint", Round: 1, ExitCode: 0},
		{Gate: "tests", Round: 1, ExitCode: 0},
		{Gate: "broken", Round: 1, ExitCode: 2},
		{Gate: "late", Round: 1, ExitCode: 1},
		{Gate: "lint", Round: 2, ExitCode: 0},
		{Gate: "tests", Round: 2, ExitCode: 1},
		{Gate: "broken", Round: 2, ExitCode: 2},
		{Gate: "late", Round: 2, ExitCode: 0},
	}
	// Consistently passing (lint) and consistently failing (broken) gates are
	// not flaky; a fail->pass flip (late) is as flaky as pass->fail (tests).
	if got, want := flakyGates(runs), []string{"tests", "late"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("flakyGates = %v, want %v", got, want)
	}
	if got := flakyGates(nil); got != nil {
		t.Fatalf("flakyGates(nil) = %v, want nil", got)
	}
}

func TestVerifyReportsFlakyGate(t *testing.T) {
	dir := t.TempDir()
	verifyTestManifest(t, dir, "api-only")
	marker := filepath.Join(t.TempDir(), "flip-marker")

	helper := func(name, behavior string) GateCommand {
		return GateCommand{
			Name:    name,
			Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"},
			Env: []string{
				"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=" + behavior,
				"QAKIT_VERIFY_FLIP_MARKER=" + marker,
			},
		}
	}

	res, err := Run(Options{
		Dir:           dir,
		presetGatesFn: staticGates(helper("stable", "pass"), helper("wobbly", "flip")),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Passed || res.Failed != 1 {
		t.Fatalf("a flaky gate must fail verify: %+v", res)
	}
	if !reflect.DeepEqual(res.FlakyGates, []string{"wobbly"}) {
		t.Fatalf("FlakyGates = %v, want [wobbly]", res.FlakyGates)
	}
}
