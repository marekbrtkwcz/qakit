package audit

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"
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
	writeTestFile(t, dir, "tests/clean.spec.ts", `test("passes", () => { expect(sum(1, 1)).toBe(2); });`)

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

// TestSinceUnknownRefFails verifies that an unresolvable --since ref (a typo,
// or a ref missing from a shallow CI clone) is an error, never a clean audit.
func TestSinceUnknownRefFails(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "skip_test.go"), []byte("package x\nimport \"testing\"\nfunc TestX(t *testing.T) { t.Skip(\"why\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "init")

	for _, ref := range []string{"HEAD~99", "no-such-branch"} {
		if _, err := Run(Options{Dir: dir, Since: ref}); err == nil {
			t.Fatalf("Since=%q: expected an error for an unknown ref, got a clean result", ref)
		}
	}
}

// TestSinceUsesWorkingTreeLineNumbers verifies that changed lines are mapped
// in working-tree coordinates: an old, untouched finding that moved onto a
// line number changed in HEAD must not be reported as new.
func TestSinceUsesWorkingTreeLineNumbers(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	file := filepath.Join(dir, "e_test.go")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("package x\nimport \"testing\"\n// c1\n// c2\nfunc TestOld(t *testing.T) { t.Skip(\"old debt\") }\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "base")
	// HEAD changes line 3 only.
	write("package x\nimport \"testing\"\n// c1 changed\n// c2\nfunc TestOld(t *testing.T) { t.Skip(\"old debt\") }\n")
	gitRun(t, dir, "commit", "-am", "change line 3")
	// Working tree drops lines 3-4: the untouched skip now sits on line 3.
	write("package x\nimport \"testing\"\nfunc TestOld(t *testing.T) { t.Skip(\"old debt\") }\n")

	res, err := Run(Options{Dir: dir, Since: "HEAD~1"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("untouched skip reported as changed: %+v", res.Findings)
	}
}

// TestSinceUsesMergeBase verifies that --since <branch> compares against the
// merge base, so commits made on the other branch after forking are not
// attributed to the current branch.
func TestSinceUsesMergeBase(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	gitRun(t, dir, "checkout", "-q", "-b", "base")
	if err := os.WriteFile(filepath.Join(dir, "a_test.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "init")
	gitRun(t, dir, "checkout", "-q", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "f_test.go"), []byte("package x\nimport \"testing\"\nfunc TestF(t *testing.T) { t.Skip(\"new\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-m", "feature skip")

	res, err := Run(Options{Dir: dir, Since: "base"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Findings) != 1 || res.Findings[0].Path != "f_test.go" {
		t.Fatalf("expected exactly the feature-branch skip, got %+v", res.Findings)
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

func TestParseDiffLines(t *testing.T) {
	diff := "diff --git a/a.go b/a.go\n" +
		"--- a/a.go\n+++ b/a.go\n" +
		"@@ -3 +3 @@ func x()\n-old\n+new\n" +
		"@@ -10,0 +11,2 @@\n+a\n+b\n" +
		"@@ -20,3 +22,0 @@\n-x\n-y\n-z\n" +
		"@@ garbage @@\n" +
		"diff --git a/gone.go b/gone.go\n--- a/gone.go\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-p\n-q\n"
	got := parseDiffLines(diff)
	want := map[int]bool{3: true, 11: true, 12: true}
	if len(got) != 1 || len(got["a.go"]) != len(want) {
		t.Fatalf("parseDiffLines = %v, want a.go:%v only", got, want)
	}
	for ln := range want {
		if !got["a.go"][ln] {
			t.Fatalf("line %d missing: %v", ln, got["a.go"])
		}
	}
}

func TestRunDetectsPythonSkipsAndSuppressions(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "tests/test_py.py", `import pytest
import unittest
pytestmark = pytest.mark.skip(reason="module off")
@pytest.mark.xfail
def test_a(): pass
def test_b(): pytest.importorskip("numpy")
def test_c(): pytest.xfail("later")
@pytest.mark.parametrize("v", [pytest.param(1, marks=pytest.mark.xfail)])
def test_d(v): pass
class T(unittest.TestCase):
    @unittest.expectedFailure
    def test_e(self): pass
    def test_f(self): self.skipTest("later")
    def test_g(self): raise unittest.SkipTest("later")
x = 1  # pyright: ignore[reportGeneralTypeIssues]
y = 2  # pylint: disable=unused-variable
# ruff: noqa
# flake8: noqa
# mypy: ignore-errors
z = 3  # type: ignore[assignment]
def test_ok(): assert "pytest.mark.skipped" != "xfailed"
`)

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := map[int]Rule{}
	for _, f := range res.Findings {
		if prev, dup := got[f.Line]; dup {
			t.Fatalf("line %d reported twice (%s, %s)", f.Line, prev, f.Rule)
		}
		got[f.Line] = f.Rule
	}
	want := map[int]Rule{
		3: RuleSkipTest, 4: RuleSkipTest, 6: RuleSkipTest, 7: RuleSkipTest, 8: RuleSkipTest,
		11: RuleSkipTest, 13: RuleSkipTest, 14: RuleSkipTest,
		15: RuleSuppressType, 16: RuleSuppressLint, 17: RuleSuppressLint, 18: RuleSuppressLint,
		19: RuleSuppressType,
		// "# type: ignore" stays suppress-lint so existing baselines keep matching.
		20: RuleSuppressLint,
	}
	for line, rule := range want {
		if got[line] != rule {
			t.Errorf("line %d: rule = %q, want %q", line, got[line], rule)
		}
	}
	for line, rule := range got {
		if _, ok := want[line]; !ok {
			t.Errorf("unexpected finding on line %d (%s)", line, rule)
		}
	}
}

func TestRunDetectsConditionalJSSkips(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "tests/a.test.ts", `import { describe, it, test } from "vitest";
describe("suite", { skip: notConfigured }, () => {});
test("x", { timeout: 5, skip: "later" }, () => {});
describe.skipIf(!live)("live", () => {});
it.runIf(enabled)("y", () => {});
test("z", (t) => { t.skip("later"); });
it("m", function () { this.skip(); });
test("ok", { skip: false }, () => { expect(result).toBe(200); });
const page = await db.findMany({ skip: 10, take: 5 });
`)
	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	lines := map[int]bool{}
	for _, f := range res.Findings {
		if f.Rule != RuleSkipTest {
			t.Errorf("line %d: rule %q, want skip-test", f.Line, f.Rule)
		}
		lines[f.Line] = true
	}
	for _, want := range []int{2, 3, 4, 5, 6, 7} {
		if !lines[want] {
			t.Errorf("line %d: conditional skip not reported", want)
		}
	}
	for _, clean := range []int{8, 9} {
		if lines[clean] {
			t.Errorf("line %d: false positive", clean)
		}
	}
}

func TestRunAcceptsConfigGatedOptIns(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	writeTestFile(t, dir, "tests/test_probe.py", `import os
import pytest

JWT_URL = os.environ.get("QAKIT_SEC_JWT_URL", "")
TOKEN = os.environ.get("QAKIT_SEC_TOKEN", "")


def test_jwt() -> None:
    if not JWT_URL or not TOKEN:
        # qakit-optin: env=QAKIT_SEC_JWT_URL,QAKIT_SEC_TOKEN reason="probe runs only when configured"
        pytest.skip("QAKIT_SEC_JWT_URL is not set")


def test_same_line() -> None:
    pytest.skip("off")  # qakit-optin: env=QAKIT_SEC_TOKEN reason="needs a token"
`)
	res, err := Run(Options{Dir: dir, Now: now})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Passed || len(res.Findings) != 0 {
		t.Fatalf("valid opt-ins must pass, got %+v", res.Findings)
	}
	if res.OptedIn != 2 || len(res.OptIns) != 2 {
		t.Fatalf("OptedIn = %d (%d listed), want 2", res.OptedIn, len(res.OptIns))
	}
	first := res.OptIns[0]
	if first.Status != StatusOptIn || first.Waiver == nil || !first.Waiver.OptIn ||
		strings.Join(first.Waiver.Env, ",") != "QAKIT_SEC_JWT_URL,QAKIT_SEC_TOKEN" {
		t.Fatalf("unexpected opt-in metadata: %+v / %+v", first, first.Waiver)
	}
	if res.Waived != 0 {
		t.Fatalf("opt-ins must not count as waivers, Waived = %d", res.Waived)
	}
}

func TestRunRejectsInvalidOptIns(t *testing.T) {
	cases := map[string]string{
		"missing reason": `pytest.skip("x")  # qakit-optin: env=API_BASE_URL`,
		"missing env":    `pytest.skip("x")  # qakit-optin: reason="later"`,
		"bad env name":   `pytest.skip("x")  # qakit-optin: env=api-url reason="later"`,
		"env never read": `pytest.skip("x")  # qakit-optin: env=NOT_IN_FILE reason="later"`,
		"not a skip":     `x = 1  # noqa: F401  qakit-optin: env=API_BASE_URL reason="later"`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, dir, "tests/test_x.py", "import os\nimport pytest\nBASE = os.environ.get(\"API_BASE_URL\", \"\")\n"+line+"\n")
			res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Passed || res.Invalid != 1 || len(res.OptIns) != 0 {
				t.Fatalf("invalid opt-in must fail as invalid, got passed=%v invalid=%d findings=%+v", res.Passed, res.Invalid, res.Findings)
			}
			if f := res.Findings[0]; f.Waiver == nil || f.Waiver.Error == "" {
				t.Fatalf("invalid opt-in must explain why: %+v", f)
			}
		})
	}
}

func TestRunDecodesUTF16AndHandlesLongLines(t *testing.T) {
	dir := t.TempDir()

	// 1. UTF-16 LE with BOM containing a skip.
	src := "test.skip('utf16 skip', () => {});\n"
	u16 := utf16.Encode([]rune(src))
	buf := make([]byte, 2+len(u16)*2)
	buf[0], buf[1] = 0xFF, 0xFE
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(buf[2+2*i:], v)
	}
	if err := os.WriteFile(filepath.Join(dir, "utf16.test.ts"), buf, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. File with a >1MB line followed by a skip on line 2.
	longLine := "const data = \"" + strings.Repeat("a", 1200*1024) + "\";\n"
	longSrc := longLine + "test.skip('after long line', () => {});\n"
	if err := os.WriteFile(filepath.Join(dir, "long.test.ts"), []byte(longSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Findings) != 2 {
		t.Fatalf("expected 2 findings (UTF-16 + after >1MB line), got %d: %+v", len(res.Findings), res.Findings)
	}
}

func TestTruncateSnippetPreservesValidUTF8(t *testing.T) {
	s := strings.Repeat("żółć", 40) // 40 * 8 = 320 bytes, all 2-byte UTF-8 runes
	got := truncateSnippet(s, 120)
	if !utf8.ValidString(got) {
		t.Fatalf("truncateSnippet produced invalid UTF-8: %q", got)
	}
	if len(got) > 120 || !strings.HasSuffix(got, "...") {
		t.Fatalf("unexpected truncated snippet (len=%d): %q", len(got), got)
	}
}

func TestRunSinceIgnoresDiffNoPrefixConfig(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	// User gitconfig settings that omit or change a/ and b/ diff prefixes.
	runGit("config", "diff.noprefix", "true")
	runGit("config", "diff.mnemonicPrefix", "true")

	writeTestFile(t, dir, "a.test.ts", "test('ok', () => {});\n")
	runGit("add", ".")
	runGit("commit", "-q", "-m", "init")

	writeTestFile(t, dir, "a.test.ts", "test('ok', () => {});\ntest.skip('new skip', () => {});\n")

	res, err := Run(Options{Dir: dir, Since: "HEAD", Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run(--since HEAD): %v", err)
	}
	if res.Passed || len(res.Findings) != 1 || res.Findings[0].Line != 2 {
		t.Fatalf("expected 1 finding on line 2 even with diff.noprefix=true, got %+v", res.Findings)
	}
}

func TestRunLexerIgnoresStringsAndCommentsAndReportsMultiRuleLines(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "tests/lexer.test.ts", `const a = "test.skip('in double string')";
const b = 'it.only("in single string")';
const c = `+"`describe.skip('in template')`"+`;
const d = 1; // test.skip('in trailing comment')
/*
  test.skip('in block comment');
*/
test.skip("real", () => {}); // eslint-disable-next-line
// ONLY_IN_COMMENT
test.skip("bad optin", () => {}); // qakit-optin: env=ONLY_IN_COMMENT reason="not read in code"
`)
	writeTestFile(t, dir, "tests/test_py.py", `"""
pytest.skip("in docstring")
"""
msg = "pytest.mark.skip"  # pytest.skip("in comment")
`)
	writeTestFile(t, dir, "a_test.go", "package x\nvar s = \"t.Skip(\\\"in string\\\")\"\nvar r = `t.Skip(\"in raw\")`\n")

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// Expect exactly 3 findings in lexer.test.ts:
	// - line 8: skip-test AND suppress-lint
	// - line 10: skip-test with invalid-waiver (ONLY_IN_COMMENT only appeared in a comment)
	// Zero findings in test_py.py and a_test.go.
	if len(res.Findings) != 3 {
		t.Fatalf("expected 3 findings, got %d: %+v", len(res.Findings), res.Findings)
	}
	if res.Findings[0].Line != 8 || res.Findings[0].Rule != RuleSkipTest ||
		res.Findings[1].Line != 8 || res.Findings[1].Rule != RuleSuppressLint {
		t.Fatalf("expected both skip-test and suppress-lint on line 8, got %+v", res.Findings[:2])
	}
	if res.Findings[2].Line != 10 || res.Findings[2].Status != StatusInvalidWaiver {
		t.Fatalf("expected invalid-waiver on line 10 for comment-only env var, got %+v", res.Findings[2])
	}
}
