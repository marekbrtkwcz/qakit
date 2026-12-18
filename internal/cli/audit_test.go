package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

func TestAuditCLICleanAndFindings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cleanFile := filepath.Join(dir, "ok.spec.ts")
	if err := os.WriteFile(cleanFile, []byte("test('ok', () => { expect(status).toBe(200); });\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Clean repo exits 0 and emits ASCII-only output in --plain mode.
	stdout, stderr, err := runQakit(t, "audit", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("clean audit failed: %v (stderr %s)", err, stderr)
	}
	if !strings.Contains(stdout, "Clean: no silent skips or expired waivers.") {
		t.Fatalf("unexpected clean audit output:\n%s", stdout)
	}

	// Add an unwaived skip and an expired waiver -> exit code 2 (ExitCodeDrift).
	badFile := filepath.Join(dir, "bad.spec.ts")
	content := `test.skip("unwaived", () => {});
// qakit-waiver: owner=@alice expires=2020-01-01 reason="expired"
it.fixme("expired", () => {});
`
	if err := os.WriteFile(badFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	jsonOut, _, err := runQakit(t, "audit", "--dir", dir, "--json")
	if err == nil {
		t.Fatalf("expected non-nil error for findings")
	}
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("ExitCodeOf = %d, want %d (err: %v)", code, cli.ExitCodeDrift, err)
	}
	var payload struct {
		Passed   bool `json:"passed"`
		Unwaived int  `json:"unwaived"`
		Expired  int  `json:"expired"`
	}
	if uerr := json.Unmarshal([]byte(jsonOut), &payload); uerr != nil {
		t.Fatalf("invalid JSON %q: %v", jsonOut, uerr)
	}
	if payload.Passed || payload.Unwaived != 1 || payload.Expired != 1 {
		t.Fatalf("unexpected audit JSON payload: %+v", payload)
	}

	// Excluding bad.spec.ts restores a clean exit 0.
	if _, _, err := runQakit(t, "audit", "--dir", dir, "--exclude", "bad.spec.ts", "--plain"); err != nil {
		t.Fatalf("expected excluded audit to pass, got: %v", err)
	}
}

// `audit --prune-expired` removes expired waiver comments and is mutually
// exclusive with the scanning/baseline flags.
func TestAuditCLIPruneExpired(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := filepath.Join(dir, "bad.spec.ts")
	content := `// qakit-waiver: owner=@alice expires=2020-01-01 reason="expired"
it.fixme("expired", () => {});
`
	if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// Dry-run reports but does not write.
	out, _, err := runQakit(t, "audit", "--dir", dir, "--prune-expired", "--dry-run", "--plain")
	if err != nil {
		t.Fatalf("dry-run prune failed: %v", err)
	}
	if !strings.Contains(out, "Would prune 1 expired waiver") || !strings.Contains(out, "[dry-run]") {
		t.Fatalf("unexpected dry-run output:\n%s", out)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), "qakit-waiver") {
		t.Fatal("dry-run must not modify the file")
	}

	// Real prune removes the comment line and keeps the code.
	out, _, err = runQakit(t, "audit", "--dir", dir, "--prune-expired", "--plain")
	if err != nil {
		t.Fatalf("prune failed: %v", err)
	}
	if !strings.Contains(out, "Pruned 1 expired waiver") {
		t.Fatalf("unexpected prune output:\n%s", out)
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "qakit-waiver") || !strings.Contains(string(b), "it.fixme") {
		t.Fatalf("prune must remove only the comment line:\n%s", b)
	}

	// Mutually exclusive with the scan modes.
	if _, _, err := runQakit(t, "audit", "--dir", dir, "--prune-expired", "--since", "HEAD"); err == nil {
		t.Fatal("--prune-expired with --since must be rejected")
	}
}
