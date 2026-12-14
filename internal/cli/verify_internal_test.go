package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Ctrl-C must reach the engine: the CLI wires a signal context into
// VerifyOptions.Context, so cancelling it stops the run with exit code 130
// and a cancelled report instead of a green or failing verdict.
func TestVerifyCommandContextCancelsRun(t *testing.T) {
	dir := t.TempDir()
	err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.1",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{{
				Name:    "slow",
				Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
			}},
		},
		Files: map[string]manifest.FileEntry{},
	})
	if err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "sleep")

	ctx, cancel := context.WithCancel(context.Background())
	old := notifyContext
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		return ctx, func() {}
	}
	defer func() { notifyContext = old }()

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"verify", "--dir", dir, "--plain"})

	done := make(chan error, 1)
	go func() { done <- cmd.Execute() }()
	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="allow slow helper gate subprocess to start before triggering cancel"
	time.Sleep(300 * time.Millisecond) // let the slow gate start
	cancel()

	err = <-done
	if err == nil {
		t.Fatalf("expected a cancellation error, got nil\noutput:\n%s", stdout.String())
	}
	if code := ExitCodeOf(err); code != ExitCodeVerifyCancelled {
		t.Fatalf("expected exit code %d, got %d (%v)", ExitCodeVerifyCancelled, code, err)
	}
	if !strings.Contains(stdout.String(), "cancelled") {
		t.Fatalf("expected a cancelled note in the output, got:\n%s", stdout.String())
	}
	if strings.Contains(stdout.String(), "All gates green") {
		t.Fatalf("a cancelled run must not read as green:\n%s", stdout.String())
	}
}
