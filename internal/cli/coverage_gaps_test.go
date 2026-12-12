package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

// CP-04: audit --plain renders ASCII badges, the summary, and the waiver hint.
func TestAuditPlainRendersFindings(t *testing.T) {
	dir := t.TempDir()
	content := `test.skip("unwaived", () => {});
// qakit-waiver: owner=@alice expires=2020-01-01 reason="expired"
it.fixme("expired", () => {});
`
	if err := os.WriteFile(filepath.Join(dir, "bad.spec.ts"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := runQakit(t, "audit", "--dir", dir, "--plain")
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("ExitCodeOf = %d, want %d (err: %v)", code, cli.ExitCodeDrift, err)
	}
	for _, want := range []string{"UNWAIVED", "EXPIRED-WAIVER", "bad.spec.ts:1", "Summary: 1 unwaived", "qakit-waiver: owner=@name"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("plain audit output missing %q:\n%s", want, stdout)
		}
	}
	if strings.ContainsAny(stdout, "💡🔎") {
		t.Errorf("plain audit output must not contain emoji:\n%s", stdout)
	}
}

// NB-01: diff on a directory without .qakit.json fails without printing usage.
func TestDiffWithoutManifestErrors(t *testing.T) {
	stdout, stderr, err := runQakit(t, "diff", "--dir", t.TempDir(), "--plain")
	if err == nil {
		t.Fatalf("expected an error for a dir without manifest, stdout:\n%s", stdout)
	}
	if !strings.Contains(err.Error(), ".qakit.json") && !strings.Contains(strings.ToLower(err.Error()), "manifest") {
		t.Fatalf("error should mention the manifest, got %v", err)
	}
	if strings.Contains(stdout+stderr, "Usage:") {
		t.Fatalf("usage must not be printed on runtime errors:\n%s%s", stdout, stderr)
	}
}

// NB-02: list and diff reject positional arguments.
func TestListAndDiffRejectPositionalArgs(t *testing.T) {
	for _, command := range []string{"list", "diff"} {
		t.Run(command, func(t *testing.T) {
			_, _, err := runQakit(t, command, "extra", "--plain")
			if err == nil || !strings.Contains(err.Error(), "unknown command") && !strings.Contains(err.Error(), "accepts 0 arg") {
				t.Fatalf("%s extra: expected a NoArgs error, got %v", command, err)
			}
		})
	}
}
