package cli_test

import (
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// In non-interactive mode (CI, git hooks) a remote overlay fetch must be
// refused unless --yes is passed — and the refusal must go to stderr so --json
// stdout stays machine-readable.
func TestCLIOverlayApprovalNonInteractive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.6.2",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Overlay:       "https://example.com/qakit-overlay-does-not-exist.git",
		Files:         map[string]manifest.FileEntry{},
	})
	if err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	// No TTY (test stdin is not a file), no --yes: refused, exit 1, and the
	// refusal text must not pollute stdout in --json mode.
	stdout, stderr, err := runCLI("status", "--dir", dir, "--json")
	if err == nil {
		t.Fatalf("expected refusal without --yes in non-interactive mode")
	}
	if code := cli.ExitCodeOf(err); code != 1 {
		t.Fatalf("expected exit code 1, got %d (%v)", code, err)
	}
	if !strings.Contains(stderr, "Refusing to fetch remote overlay") {
		t.Fatalf("expected refusal on stderr, got: %q", stderr)
	}
	if strings.Contains(stdout, "Refusing to fetch remote overlay") {
		t.Fatalf("refusal leaked into stdout (breaks --json parsing):\n%s", stdout)
	}

	// With --yes the fetch is attempted (and fails here only because the
	// source is unreachable — the refusal must be gone).
	_, stderr, err = runCLI("status", "--dir", dir, "--json", "--yes")
	if err == nil {
		t.Fatalf("expected clone error for unreachable source, got nil")
	}
	if strings.Contains(stderr, "Refusing to fetch remote overlay") {
		t.Fatalf("--yes must skip the refusal prompt, got: %q", stderr)
	}
	if !strings.Contains(stderr, "clone overlay") && !strings.Contains(err.Error(), "clone overlay") {
		t.Fatalf("expected a clone error after --yes, got: %v", err)
	}
}
