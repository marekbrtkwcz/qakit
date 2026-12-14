package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeAuditFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func findingsOfRule(res Result, rule Rule) []Finding {
	var out []Finding
	for _, f := range res.Findings {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}

func TestAuditDuplicateTestAcrossFiles(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "tests/a/login.spec.ts", `import { test } from "@playwright/test";
test("login works", async () => {});
`)
	writeAuditFile(t, dir, "tests/b/login.spec.ts", `import { test } from "@playwright/test";
test("login works", async () => {});
`)
	writeAuditFile(t, dir, "tests/a/other.spec.ts", `import { test } from "@playwright/test";
test("logout works", async () => {});
`)
	// Same package (directory): the duplicate shadows within the package.
	writeAuditFile(t, dir, "internal/auth/login_test.go", `package auth

import "testing"

func TestLogin(t *testing.T) {}
`)
	writeAuditFile(t, dir, "internal/auth/session_test.go", `package auth

import "testing"

func TestLogin(t *testing.T) {}
`)
	// Different package: Go test names are package-scoped, so NOT a duplicate.
	writeAuditFile(t, dir, "internal/user/login_test.go", `package user

import "testing"

func TestLogin(t *testing.T) {}
`)

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	dups := findingsOfRule(res, RuleDuplicateTest)
	// "login works" in two spec files + TestLogin twice in internal/auth = 4
	// findings; TestLogin in internal/user is package-scoped and not flagged.
	if len(dups) != 4 {
		t.Fatalf("expected 4 duplicate-test findings, got %+v", dups)
	}
	paths := map[string]int{}
	for _, f := range dups {
		paths[f.Path]++
	}
	for _, p := range []string{"tests/a/login.spec.ts", "tests/b/login.spec.ts", "internal/auth/login_test.go", "internal/auth/session_test.go"} {
		if paths[p] != 1 {
			t.Errorf("expected one duplicate finding in %s, got %d", p, paths[p])
		}
	}
	if paths["internal/user/login_test.go"] != 0 {
		t.Errorf("cross-package Go test name must not be flagged, got %d", paths["internal/user/login_test.go"])
	}
	if len(findingsOfRule(res, RuleDuplicateTest)) == 0 || res.Passed {
		t.Fatalf("duplicates must fail the audit, got passed=%v", res.Passed)
	}

	// A waiver on one occurrence classifies that occurrence; the other file
	// still reports. Waive both Go files and the JS pair stays unwaived.
	dir2 := t.TempDir()
	writeAuditFile(t, dir2, "tests/a/x.spec.ts", `import { test } from "@playwright/test";
// qakit-waiver: owner=@alice expires=2999-12-31 reason="legacy"
test("dup", async () => {});
`)
	writeAuditFile(t, dir2, "tests/b/x.spec.ts", `import { test } from "@playwright/test";
test("dup", async () => {});
`)
	res2, err := Run(Options{Dir: dir2, Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	dups2 := findingsOfRule(res2, RuleDuplicateTest)
	if len(dups2) != 1 || dups2[0].Path != "tests/b/x.spec.ts" {
		t.Fatalf("expected only the unwaived occurrence to remain, got %+v", dups2)
	}
	waivedDups := 0
	for _, w := range res2.Waivers {
		if w.Rule == RuleDuplicateTest {
			waivedDups++
		}
	}
	if waivedDups != 1 {
		t.Fatalf("expected the waived duplicate occurrence in waivers, got %+v", res2.Waivers)
	}

	// Disabled via Options.Disable: no findings at all.
	res3, err := Run(Options{Dir: dir, Disable: []string{"duplicate-test"}, Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if len(findingsOfRule(res3, RuleDuplicateTest)) != 0 {
		t.Fatalf("disabled duplicate-test must produce no findings, got %+v", findingsOfRule(res3, RuleDuplicateTest))
	}
}

func TestAuditMissingTimeout(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Spec without any timeout and no playwright config -> finding.
	dir := t.TempDir()
	writeAuditFile(t, dir, "tests/login.spec.ts", `import { test, expect } from "@playwright/test";
test("login", async ({ page }) => {
  await page.goto("/login");
});
`)
	res, err := Run(Options{Dir: dir, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	mt := findingsOfRule(res, RuleMissingTimeout)
	if len(mt) != 1 || mt[0].Path != "tests/login.spec.ts" || mt[0].Line != 2 {
		t.Fatalf("expected one missing-timeout finding at tests/login.spec.ts:2, got %+v", mt)
	}

	// A config-level timeout covers the specs -> no finding.
	dir2 := t.TempDir()
	writeAuditFile(t, dir2, "tests/login.spec.ts", `import { test } from "@playwright/test";
test("login", async ({ page }) => {});
`)
	writeAuditFile(t, dir2, "playwright.config.ts", `export default { timeout: 30_000 };`)
	res2, err := Run(Options{Dir: dir2, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(findingsOfRule(res2, RuleMissingTimeout)); n != 0 {
		t.Fatalf("config timeout must suppress missing-timeout, got %+v", findingsOfRule(res2, RuleMissingTimeout))
	}

	// A spec with its own setTimeout -> no finding.
	dir3 := t.TempDir()
	writeAuditFile(t, dir3, "tests/login.spec.ts", `import { test } from "@playwright/test";
test("login", async ({ page }) => { test.setTimeout(10_000); });
`)
	res3, err := Run(Options{Dir: dir3, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(findingsOfRule(res3, RuleMissingTimeout)); n != 0 {
		t.Fatalf("setTimeout in the spec must suppress missing-timeout, got %+v", findingsOfRule(res3, RuleMissingTimeout))
	}

	// Disabled rule -> nothing.
	res4, err := Run(Options{Dir: dir, Disable: []string{"missing-timeout"}, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(findingsOfRule(res4, RuleMissingTimeout)); n != 0 {
		t.Fatalf("disabled missing-timeout must produce no findings, got %d", n)
	}
}

func TestExplainCoversNewRules(t *testing.T) {
	for _, r := range []Rule{RuleDuplicateTest, RuleMissingTimeout} {
		exp, err := ExplainRule(string(r))
		if err != nil {
			t.Fatalf("explain %s: %v", r, err)
		}
		if exp.Summary == "" || exp.Fix == "" || !strings.Contains(exp.Why, "") {
			t.Fatalf("explain %s must be complete, got %+v", r, exp)
		}
	}
	// Unknown rule still errors.
	if _, err := ExplainRule("nope"); err == nil {
		t.Fatal("expected an error for an unknown rule")
	}
}
