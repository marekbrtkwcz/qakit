package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// `watch --max-runs 1` performs exactly one run and exits 0 (CI smoke mode).
func TestCLIWatchMaxRunsOnce(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Verify: &manifest.VerifyConfig{Gates: []manifest.VerifyGate{{
			Name:    "tests",
			Command: []string{os.Args[0], "-test.run=TestVerifyPrintHelperProcess"},
		}}},
		Files: map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, dir, "add", ".")
	runGitCLI(t, dir, "commit", "-q", "-m", "initial")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_VERIFY_HELPER", "pass")

	out, errout, err := runCLI("watch", "--dir", dir, "--max-runs", "1", "--interval", "50ms", "--plain")
	if err != nil {
		t.Fatalf("watch --max-runs 1: %v\n%s", err, out)
	}
	for _, want := range []string{"run 1", "stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("watch stdout is missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(errout, "tests") {
		t.Errorf("watch stderr progress must name the gate:\n%s", errout)
	}

	// Outside a git repository watch fails loudly instead of looping.
	plain := t.TempDir()
	if err := manifest.Save(plain, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLI("watch", "--dir", plain, "--max-runs", "1"); err == nil {
		t.Fatal("watch without git must fail loudly")
	}
}
