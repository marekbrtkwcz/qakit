package audit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
