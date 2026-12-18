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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	for _, command := range []string{"list", "diff"} {
		t.Run(command, func(t *testing.T) {
			_, _, err := runQakit(t, command, "extra", "--plain")
			if err == nil || !strings.Contains(err.Error(), "unknown command") && !strings.Contains(err.Error(), "accepts 0 arg") {
				t.Fatalf("%s extra: expected a NoArgs error, got %v", command, err)
			}
		})
	}
}

// audit --sarif writes the report even when findings make the command exit 2,
// because CI uploads it precisely in that case.
func TestAuditSARIFWrittenOnFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.spec.ts"), []byte("test.skip(\"x\", () => {});\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(t.TempDir(), "reports", "audit.sarif")

	_, _, err := runQakit(t, "audit", "--dir", dir, "--plain", "--sarif", report)
	if code := cli.ExitCodeOf(err); code != cli.ExitCodeDrift {
		t.Fatalf("ExitCodeOf = %d, want %d (err: %v)", code, cli.ExitCodeDrift, err)
	}
	raw, rerr := os.ReadFile(report)
	if rerr != nil {
		t.Fatalf("SARIF report not written: %v", rerr)
	}
	if !strings.Contains(string(raw), `"ruleId": "skip-test"`) || !strings.Contains(string(raw), `"uri": "bad.spec.ts"`) {
		t.Fatalf("unexpected SARIF report:\n%s", raw)
	}
}

// --write-baseline accepts current findings (exit 0); a later audit fails only
// on new findings and reports the baseline in its summary.
func TestAuditWriteBaselineThenOnlyNewFindingsFail(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.spec.ts"), []byte("test.skip(\"old\", () => {});\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := runQakit(t, "audit", "--dir", dir, "--plain", "--write-baseline")
	if err != nil || !strings.Contains(out, "1 existing finding(s) accepted") {
		t.Fatalf("write-baseline: err=%v out:\n%s", err, out)
	}

	out, _, err = runQakit(t, "audit", "--dir", dir, "--plain")
	if err != nil || !strings.Contains(out, "Baseline: 1 known finding(s) accepted") {
		t.Fatalf("baselined audit should pass: err=%v out:\n%s", err, out)
	}

	if err := os.WriteFile(filepath.Join(dir, "new.spec.ts"), []byte("it.only(\"new\", () => {});\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err = runQakit(t, "audit", "--dir", dir, "--plain")
	if cli.ExitCodeOf(err) != cli.ExitCodeDrift || !strings.Contains(out, "new.spec.ts:1") || strings.Contains(out, "old.spec.ts:1") {
		t.Fatalf("only the new finding should fail: err=%v out:\n%s", err, out)
	}

	if _, _, err := runQakit(t, "audit", "--dir", dir, "--plain", "--no-baseline"); cli.ExitCodeOf(err) != cli.ExitCodeDrift {
		t.Fatalf("--no-baseline must report every finding, got %v", err)
	}
	if _, _, err := runQakit(t, "audit", "--dir", dir, "--no-baseline", "--write-baseline"); err == nil {
		t.Fatalf("--no-baseline and --write-baseline must be mutually exclusive")
	}
}
