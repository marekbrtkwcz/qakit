package audit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuditRatchetDetectsCoverageThresholdDropAndBaselineGrowth(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (git not on PATH)"
		t.Skipf("git unavailable: %v", err)
	}

	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}

	runGit("init", "-q")
	writeTestFile(t, dir, "pyproject.toml", "[tool.coverage.report]\nfail_under = 85\n")
	writeTestFile(t, dir, "vitest.config.ts", "export default { test: { coverage: { thresholds: { lines: 80, branches: 75 } } } };\n")
	writeTestFile(t, dir, BaselineFileName, `{"schemaVersion":1,"entries":[{"path":"a.test.ts","rule":"skip-test","snippet":"test.skip()","count":1}]}`)
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "initial")

	// Clean state passes ratchet.
	res, err := Run(Options{Dir: dir, Ratchet: true})
	if err != nil {
		t.Fatalf("clean ratchet failed: %v", err)
	}
	if !res.Passed {
		t.Fatalf("expected clean ratchet pass, got findings: %+v", res.Findings)
	}

	// Lower Python fail_under, lower Vitest lines threshold, and grow baseline.
	writeTestFile(t, dir, "pyproject.toml", "[tool.coverage.report]\nfail_under = 60\n")
	writeTestFile(t, dir, "vitest.config.ts", "export default { test: { coverage: { thresholds: { lines: 50, branches: 75 } } } };\n")
	writeTestFile(t, dir, BaselineFileName, `{"schemaVersion":1,"entries":[{"path":"a.test.ts","rule":"skip-test","snippet":"test.skip()","count":3}]}`)

	res, err = Run(Options{Dir: dir, Ratchet: true})
	if err != nil {
		t.Fatalf("ratchet regression run failed: %v", err)
	}
	if res.Passed || len(res.Findings) != 3 {
		t.Fatalf("expected 3 ratchet regressions (fail_under, lines, baseline), got passed=%v findings=%+v", res.Passed, res.Findings)
	}
	for _, f := range res.Findings {
		if f.Rule != RuleRatchetRegression {
			t.Errorf("expected rule %s, got %+v", RuleRatchetRegression, f)
		}
	}

	// Raising thresholds passes ratchet.
	writeTestFile(t, dir, "pyproject.toml", "[tool.coverage.report]\nfail_under = 90\n")
	writeTestFile(t, dir, "vitest.config.ts", "export default { test: { coverage: { thresholds: { lines: 85, branches: 80 } } } };\n")
	writeTestFile(t, dir, BaselineFileName, `{"schemaVersion":1,"entries":[{"path":"a.test.ts","rule":"skip-test","snippet":"test.skip()","count":1}]}`)
	res, err = Run(Options{Dir: dir, Ratchet: true})
	if err != nil {
		t.Fatalf("raised ratchet failed: %v", err)
	}
	if !res.Passed {
		t.Fatalf("expected raised thresholds to pass ratchet, got %+v", res.Findings)
	}
	_ = filepath.Base(dir)
}

func TestAuditRatchetQuarantine(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (git not on PATH)"
		t.Skipf("git unavailable: %v", err)
	}
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	ratchetFindings := func() []Finding {
		t.Helper()
		res, err := Run(Options{Dir: dir, Ratchet: true})
		if err != nil {
			t.Fatalf("ratchet run: %v", err)
		}
		var out []Finding
		for _, f := range res.Findings {
			if f.Rule == RuleRatchetRegression {
				out = append(out, f)
			}
		}
		return out
	}

	runGit("init", "-q")
	writeTestFile(t, dir, "README.md", "x\n")
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "initial")

	// Creating a quarantine file where HEAD has none is a regression.
	writeTestFile(t, dir, quarantineFileName, `{"schemaVersion":1,"entries":[{"gate":"test","owner":"@a","expires":"2026-12-20","reason":"r"}]}`)
	if got := ratchetFindings(); len(got) != 1 {
		t.Fatalf("expected 1 regression for a new quarantine entry, got %+v", got)
	}

	runGit("add", "-A")
	runGit("commit", "-q", "-m", "quarantine")
	if got := ratchetFindings(); len(got) != 0 {
		t.Fatalf("committed quarantine must pass ratchet, got %+v", got)
	}

	// Extending expires is a regression even with the same entry count.
	writeTestFile(t, dir, quarantineFileName, `{"schemaVersion":1,"entries":[{"gate":"test","owner":"@a","expires":"2027-01-10","reason":"r"}]}`)
	if got := ratchetFindings(); len(got) != 1 {
		t.Fatalf("expected 1 regression for an extended expiry, got %+v", got)
	}

	// Shortening or removing entries passes.
	writeTestFile(t, dir, quarantineFileName, `{"schemaVersion":1,"entries":[]}`)
	if got := ratchetFindings(); len(got) != 0 {
		t.Fatalf("removing quarantine entries must pass ratchet, got %+v", got)
	}
}

// Regression: the base waiver count used a raw `git grep "qakit-waiver:"`
// (matching strings and comments that are not active waivers) while the
// current count came from the scanner, so new waivers hid behind the inflated
// base; with --since the current count was additionally reduced to changed
// lines. Both sides are now measured by the same scanner.
func TestAuditRatchetWaiverCountComparesLikeWithLike(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (git not on PATH)"
		t.Skipf("git unavailable: %v", err)
	}
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	waiverGrowth := func(opts Options) bool {
		t.Helper()
		opts.Dir, opts.Ratchet = dir, true
		res, err := Run(opts)
		if err != nil {
			t.Fatalf("ratchet run: %v", err)
		}
		for _, f := range res.Findings {
			if f.Rule == RuleRatchetRegression && strings.Contains(f.Snippet, "waiver count grew") {
				return true
			}
		}
		return false
	}

	// Base: text mentioning "qakit-waiver:" that is not an active waiver.
	writeTestFile(t, dir, "src/hint.test.ts", "const hint = 'add qakit-waiver: owner=@x expires=2099-01-01 reason=\"y\"';\n// see qakit-waiver: docs\ntest('a', () => { expect(hint).toBeTruthy(); });\n")
	runGit("init", "-q", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "base")
	runGit("checkout", "-q", "-b", "feature")

	// Working tree: one real, active waiver on a skipped test.
	writeTestFile(t, dir, "src/new.test.ts", "// qakit-waiver: owner=@x expires=2099-01-01 reason=\"flaky upstream\"\ntest.skip('b', () => { expect(1).toBe(1); });\n")
	if !waiverGrowth(Options{}) {
		t.Fatal("expected a waiver-count regression against HEAD (0 active -> 1)")
	}
	if !waiverGrowth(Options{Since: "main"}) {
		t.Fatal("expected a waiver-count regression with --since main")
	}

	// Committing it moves the HEAD base, so the plain ratchet passes again.
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "waiver")
	if waiverGrowth(Options{}) {
		t.Fatal("no regression expected once the waiver is committed")
	}
}

func TestAuditRatchetDetectsDeletedTests(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=tester",
			"GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=tester",
			"GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	writeTestFile(t, dir, "tests/cart.spec.ts", `test("adds item", () => {});
test("applies coupon", () => {});
`)
	writeTestFile(t, dir, "tests/test_billing.py", `def test_charge():
    assert 1 == 1

def test_refund():
    assert 2 == 2
`)
	writeTestFile(t, dir, "pkg/order_test.go", `package pkg
import "testing"
func TestCreateOrder(t *testing.T) {}
`)

	runGit("init", "-q", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "initial tests")

	// Silently delete one JS test, one Python test, and the whole Go test file.
	writeTestFile(t, dir, "tests/cart.spec.ts", `test("adds item", () => {});
`)
	writeTestFile(t, dir, "tests/test_billing.py", `def test_charge():
    assert 1 == 1
`)
	if err := os.Remove(filepath.Join(dir, "pkg", "order_test.go")); err != nil {
		t.Fatalf("remove order_test.go: %v", err)
	}

	res, err := Run(Options{Dir: dir, Ratchet: true, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected ratchet failure when tests were deleted")
	}

	got := map[string]bool{}
	for _, f := range res.Findings {
		if f.Rule == RuleRatchetRegression && strings.Contains(f.Snippet, "test count dropped") {
			got[f.Path] = true
		}
	}
	for _, want := range []string{"tests/cart.spec.ts", "tests/test_billing.py", "pkg/order_test.go"} {
		if !got[want] {
			t.Errorf("missing test-count ratchet regression for %s; findings=%+v", want, res.Findings)
		}
	}
}

func TestAuditRatchetBlocksAddingAuditDisable(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=tester",
			"GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=tester",
			"GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	writeTestFile(t, dir, ".qakit.json", `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"web-e2e","adapters":["agy"],"audit":{"disable":["fragile-selector"]},"files":{}}`)
	runGit("init", "-q", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "base")

	// Adding a new rule to audit.disable must fail --ratchet.
	writeTestFile(t, dir, ".qakit.json", `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"web-e2e","adapters":["agy"],"audit":{"disable":["fragile-selector","hard-sleep"]},"files":{}}`)
	res, err := Run(Options{Dir: dir, Ratchet: true, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Passed {
		t.Fatal("expected ratchet failure when hard-sleep was added to audit.disable")
	}
	found := false
	for _, f := range res.Findings {
		if f.Rule == RuleRatchetRegression && strings.Contains(f.Snippet, `audit.disable added rule "hard-sleep"`) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected audit.disable ratchet regression, got %+v", res.Findings)
	}

	// Removing a disabled rule (tightening the gate) must pass --ratchet.
	writeTestFile(t, dir, ".qakit.json", `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"web-e2e","adapters":["agy"],"files":{}}`)
	res2, err := Run(Options{Dir: dir, Ratchet: true, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run (tightened): %v", err)
	}
	if !res2.Passed {
		t.Errorf("removing a disabled rule must pass ratchet, got %+v", res2.Findings)
	}
}
