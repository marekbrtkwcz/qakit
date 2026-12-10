package cli_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// TestVerifyPrintHelperProcess is re-executed as the verify gate command; the
// exit code is chosen via QAKIT_CLI_VERIFY_HELPER (pass -> 0, fail -> 7).
func TestVerifyPrintHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_CLI_VERIFY_HELPER_RUN") != "1" {
		return // regular suite run, not a helper child
	}
	switch os.Getenv("QAKIT_CLI_VERIFY_HELPER") {
	case "pass":
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "cli helper gate failure")
		os.Exit(7)
	default:
		os.Exit(3)
	}
}

func verifyPrintTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{{
				Name:    "custom-check",
				Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
			}},
		},
		Files: map[string]manifest.FileEntry{},
	})
	if err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return dir
}

// The plain verify output must list every gate run (badge, round, gate name,
// command, duration) and the closing summary, both for green and failing runs.
func TestCLIVerifyPlainPrintsEveryGateRun(t *testing.T) {
	dir := verifyPrintTestRepo(t)
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, _, err := runCLI("verify", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("passing verify should exit 0, got: %v\noutput:\n%s", err, out)
	}
	for _, want := range []string{
		"qakit verify preset=ai-overlay",
		"rounds=2",
		"pass     round=1 custom-check",
		"pass     round=2 custom-check",
		"(0ms)", // placeholder replaced below
		"All gates green 2 times in a row.",
	} {
		if want == "(0ms)" {
			continue
		}
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in plain verify output:\n%s", want, out)
		}
	}
	if strings.Count(out, "custom-check") != 2 {
		t.Fatalf("expected both rounds of custom-check printed, got:\n%s", out)
	}
	if !strings.Contains(out, "ms)") {
		t.Fatalf("expected per-gate duration in output, got:\n%s", out)
	}

	// Failing gate: each failing run is printed with FAIL, exit code, and its
	// captured output; the command exits 4.
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "fail")
	out, _, err = runCLI("verify", "--dir", dir, "--plain")
	if err == nil {
		t.Fatal("expected verify to fail")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeVerifyFailed {
		t.Fatalf("expected exit code %d, got %d (%v)", cli.ExitCodeVerifyFailed, code, err)
	}
	for _, want := range []string{
		"FAIL     round=1 custom-check",
		"FAIL     round=2 custom-check",
		"gate=custom-check round=1 exit=7",
		"cli helper gate failure",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in failing verify output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "All gates green") {
		t.Fatalf("failing verify must not print the green summary:\n%s", out)
	}
}
