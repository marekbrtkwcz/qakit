package audit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestRunDetectsSilentSkipsAcrossLanguagesAndCI(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	writeTestFile(t, dir, "tests/login.spec.ts", `
// test.skip("commented out prose should not trigger")
test.skip("broken login", async () => {});
it.only("focused test", () => {});
// eslint-disable-next-line no-console
console.log("hi");
// @ts-expect-error legacy type
const x: number = "bad";
`)
	writeTestFile(t, dir, "pkg/foo_test.go", `package pkg
import "testing"
func TestFoo(t *testing.T) {
	t.Skip("flaky")
}
`)
	writeTestFile(t, dir, "pkg/foo.go", `package pkg
func Foo() {
	_ = bar() //nolint:errcheck
}
`)
	writeTestFile(t, dir, "tests/test_api.py", `
@pytest.mark.skip(reason="flaky")
def test_one():
    pass

x = 1  # noqa: F401
`)
	writeTestFile(t, dir, ".github/workflows/ci.yml", `
jobs:
  test:
    steps:
      - name: flaky step
        continue-on-error: true
        run: npm test
`)

	res, err := Run(Options{Dir: dir, Now: now})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected Passed=false, got true")
	}
	if res.ScannedFiles != 5 {
		t.Fatalf("ScannedFiles = %d, want 5", res.ScannedFiles)
	}
	if res.Unwaived != 9 || len(res.Findings) != 9 {
		t.Fatalf("expected 9 unwaived findings, got unwaived=%d total=%d: %+v", res.Unwaived, len(res.Findings), res.Findings)
	}

	rulesSeen := map[Rule]int{}
	for _, f := range res.Findings {
		rulesSeen[f.Rule]++
		if f.Status != StatusUnwaived {
			t.Errorf("unexpected status %q on %s:%d", f.Status, f.Path, f.Line)
		}
	}
	if rulesSeen[RuleSkipTest] != 4 {
		t.Errorf("RuleSkipTest count = %d, want 4", rulesSeen[RuleSkipTest])
	}
	if rulesSeen[RuleSuppressLint] != 3 {
		t.Errorf("RuleSuppressLint count = %d, want 3", rulesSeen[RuleSuppressLint])
	}
	if rulesSeen[RuleSuppressType] != 1 {
		t.Errorf("RuleSuppressType count = %d, want 1", rulesSeen[RuleSuppressType])
	}
	if rulesSeen[RuleCIContinueOnError] != 1 {
		t.Errorf("RuleCIContinueOnError count = %d, want 1", rulesSeen[RuleCIContinueOnError])
	}
}

func TestRunWaiverValidationAndExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	writeTestFile(t, dir, "tests/waivers.spec.ts", `
// Active waiver on preceding line (expires today -> still valid)
// qakit-waiver: owner=@alice expires=2026-06-15 reason="upstream issue #12"
test.skip("active preceding", () => {});

// Active inline waiver
it.skip("active inline", () => {}); // qakit-waiver: owner=@bob expires=2026-12-31 reason='waiting for v2'

// Expired waiver (yesterday)
// qakit-waiver: owner=@carol expires=2026-06-14 reason="old bug"
test.fixme("expired", () => {});

// Invalid waiver (missing reason)
// qakit-waiver: owner=@dave expires=2026-12-31
// eslint-disable-next-line no-unused-vars
const unused = 1;

// Invalid waiver (bad date)
// qakit-waiver: owner=@eve expires=2026-99-99 reason="bad date"
// @ts-ignore
const bad = 2;

// Non-adjacent waiver separated by a blank line must NOT apply
// qakit-waiver: owner=@frank expires=2026-12-31 reason="too far"

test.skip("unwaived due to blank line", () => {});
`)

	res, err := Run(Options{Dir: dir, Now: now})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected Passed=false, got true")
	}
	if res.Waived != 2 || len(res.Waivers) != 2 {
		t.Fatalf("expected 2 active waivers, got %d (%+v)", res.Waived, res.Waivers)
	}
	if res.Expired != 1 {
		t.Fatalf("expected 1 expired waiver, got %d", res.Expired)
	}
	if res.Invalid != 2 {
		t.Fatalf("expected 2 invalid waivers, got %d", res.Invalid)
	}
	if res.Unwaived != 1 {
		t.Fatalf("expected 1 unwaived finding, got %d", res.Unwaived)
	}
	if len(res.Findings) != 4 {
		t.Fatalf("expected 4 failing findings, got %d: %+v", len(res.Findings), res.Findings)
	}
}

func TestRunSkipsDefaultDirsBinaryAndExcludes(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	writeTestFile(t, dir, "node_modules/pkg/index.js", `test.skip("ignored dep", () => {});`)
	writeTestFile(t, dir, ".agents/skills/qa-review/SKILL.md", `test.skip("docs prose")`)
	writeTestFile(t, dir, "legacy/old.spec.ts", `test.skip("excluded dir", () => {});`)
	writeTestFile(t, dir, "tests/binary.js", "test.skip()\x00binary")
	writeTestFile(t, dir, "tests/clean.spec.ts", `test("passes", () => { expect(1).toBe(1); });`)

	res, err := Run(Options{Dir: dir, Exclude: []string{"legacy"}, Now: now})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !res.Passed || len(res.Findings) != 0 {
		t.Fatalf("expected clean audit, got %+v", res)
	}
	if res.ScannedFiles != 1 {
		t.Fatalf("ScannedFiles = %d, want 1", res.ScannedFiles)
	}
}

func TestRunErrorsOnMissingOrNonDirPath(t *testing.T) {
	if _, err := Run(Options{Dir: filepath.Join(t.TempDir(), "does-not-exist")}); err == nil {
		t.Fatalf("expected error for missing dir")
	}
	filePath := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Dir: filePath}); err == nil {
		t.Fatalf("expected error when target is a file")
	}
}

// TestSinceRejectsOptionInjection verifies that a --since value starting with
// '-' is rejected (it would otherwise be parsed as a git option like
// --output=/path and write an arbitrary file).
func TestSinceRejectsOptionInjection(t *testing.T) {
	dir := t.TempDir()
	// Must be a git repo for changedLinesSince to run, but the validation
	// happens before any git call.
	initGitRepo(t, dir)

	for _, bad := range []string{"--output=/tmp/evil", "-o", "--upload-pack=x"} {
		_, err := Run(Options{Dir: dir, Since: bad})
		if err == nil {
			t.Fatalf("Since=%q: expected error, got nil", bad)
		}
		if !strings.Contains(err.Error(), "must not start with '-'") {
			t.Fatalf("Since=%q: unexpected error: %v", bad, err)
		}
	}
}

// TestSinceCoversUnstagedChanges verifies that --since catches skips in
// unstaged working-tree changes (not just committed ones).
func TestSinceCoversUnstagedChanges(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)

	// Commit a clean file first.
	clean := filepath.Join(dir, "clean_test.go")
	if err := os.WriteFile(clean, []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "init")

	// Now add an unstaged skip.
	skipFile := filepath.Join(dir, "skip_test.go")
	if err := os.WriteFile(skipFile, []byte("package x\nimport \"testing\"\nfunc TestX(t *testing.T) { t.Skip(\"why\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{Dir: dir, Since: "HEAD"})
	if err != nil {
		t.Fatalf("Run with Since=HEAD: %v", err)
	}
	if len(res.Findings) == 0 {
		t.Fatalf("expected finding for unstaged t.Skip, got 0 findings (scanned=%d)", res.ScannedFiles)
	}
}

// TestSinceSubdirectory verifies that --since works when --dir is a
// subdirectory of the git work tree (diff paths are root-relative).
func TestSinceSubdirectory(t *testing.T) {
	root := t.TempDir()
	initGitRepo(t, root)

	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	// Commit clean state.
	if err := os.WriteFile(filepath.Join(sub, "clean_test.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", ".")
	gitRun(t, root, "commit", "-m", "init")

	// Add unstaged skip in sub/.
	if err := os.WriteFile(filepath.Join(sub, "skip_test.go"), []byte("package x\nimport \"testing\"\nfunc TestY(t *testing.T) { t.Skip(\"nope\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{Dir: sub, Since: "HEAD"})
	if err != nil {
		t.Fatalf("Run with Dir=sub, Since=HEAD: %v", err)
	}
	if len(res.Findings) == 0 {
		t.Fatalf("expected finding in subdirectory, got 0")
	}
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitRun(t, dir, "init")
	gitRun(t, dir, "config", "user.email", "test@test")
	gitRun(t, dir, "config", "user.name", "test")
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}
