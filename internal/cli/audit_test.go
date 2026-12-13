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
