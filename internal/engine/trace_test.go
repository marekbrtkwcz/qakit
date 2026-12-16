package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraceCoversPlansAndDetectsMissingAndOrphaned(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"docs/test-plans/TEMPLATE.md": `# Template
- CP-999 template placeholder must be ignored
`,
		"docs/test-plans/checkout.md": `# Checkout Plan
- CP-001 Complete purchase with valid card
- CP-002 Reject expired card
- NB-001 Handle empty cart gracefully
- SD-001 Enforce auth on checkout endpoint
`,
		"e2e/checkout.spec.ts": `import { test } from "@playwright/test";
test("CP-001 complete purchase", async () => {});
test("NB-099 orphan scenario", async () => {});
`,
		"api/checkout_test.go": `package api
// Covers SD-001
func TestAuth() {}
`,
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Trace(TraceOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if res.PlanFiles != 1 || res.TestFiles != 2 {
		t.Fatalf("PlanFiles=%d TestFiles=%d, want 1 and 2", res.PlanFiles, res.TestFiles)
	}
	if res.TotalPlanned != 4 || res.CoveredCount != 2 {
		t.Fatalf("TotalPlanned=%d CoveredCount=%d, want 4 and 2", res.TotalPlanned, res.CoveredCount)
	}
	if res.Passed {
		t.Fatal("expected Passed=false because CP-002 is uncovered")
	}
	if len(res.Orphaned) != 1 || res.Orphaned[0].ID != "NB-099" {
		t.Errorf("Orphaned = %+v, want [NB-099]", res.Orphaned)
	}

	// Orphaned IDs fail even in non-strict mode (broken reference), so remove
	// the orphan reference to reach a pass.
	specPath := filepath.Join(dir, "e2e", "checkout.spec.ts")
	spec, rerr := os.ReadFile(specPath)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if err := os.WriteFile(specPath, []byte(strings.ReplaceAll(string(spec), "NB-099", "XX-000")), 0o644); err != nil {
		t.Fatal(err)
	}

	// Cover CP-002 in a Python test: default mode should pass (NB-001 is warning
	// only now that the orphan is fixed), while Strict mode still fails on the
	// uncovered NB-001.
	pyTest := filepath.Join(dir, "tests", "test_checkout.py")
	if err := os.MkdirAll(filepath.Dir(pyTest), 0o755); err != nil {
		t.Fatalf("mkdir py: %v", err)
	}
	if err := os.WriteFile(pyTest, []byte("def test_expired_card():\n    # CP-002\n    pass\n"), 0o644); err != nil {
		t.Fatalf("write py: %v", err)
	}

	res2, err := Trace(TraceOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Trace (non-strict): %v", err)
	}
	if !res2.Passed {
		t.Fatalf("expected non-strict Trace to pass when all CP-* are covered and no orphans exist, got %+v", res2)
	}

	resStrict, err := Trace(TraceOptions{Dir: dir, Strict: true})
	if err != nil {
		t.Fatalf("Trace (strict): %v", err)
	}
	if resStrict.Passed {
		t.Fatal("expected strict Trace to fail on uncovered NB-001")
	}
}

func TestTraceNoPlansPasses(t *testing.T) {
	dir := t.TempDir()
	res, err := Trace(TraceOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if !res.Passed || res.PlanFiles != 0 {
		t.Fatalf("expected clean pass with 0 plan files, got %+v", res)
	}
}

func gitRunEngine(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func writeTraceFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTraceSinceScopesUncoveredToChangedPlans(t *testing.T) {
	dir := t.TempDir()
	gitRunEngine(t, dir, "init", "-q")
	gitRunEngine(t, dir, "config", "user.email", "t@t")
	gitRunEngine(t, dir, "config", "user.name", "t")
	// Base: plan has CP-001 (uncovered on purpose) and a test covers it later.
	writeTraceFile(t, dir, "docs/test-plans/base.md", "# Base\n\n- CP-001 login\n- CP-002 logout\n")
	writeTraceFile(t, dir, "tests/a.spec.ts", "test('a', () => { /* CP-001 */ });\n")
	gitRunEngine(t, dir, "add", "-A")
	gitRunEngine(t, dir, "commit", "-qm", "base")

	// PR: add a NEW plan scenario CP-003 without a test, and change the test
	// to reference a removed ID CP-099 (orphan).
	writeTraceFile(t, dir, "docs/test-plans/pr.md", "# PR\n\n- CP-003 checkout\n")
	writeTraceFile(t, dir, "tests/a.spec.ts", "test('a', () => { /* CP-001 */ });\ntest('b', () => { /* CP-099 */ });\n")
	gitRunEngine(t, dir, "add", "-A")
	gitRunEngine(t, dir, "commit", "-qm", "pr")

	// Full scan: CP-002 and CP-003 uncovered (CP fails), CP-099 orphaned.
	full, err := Trace(TraceOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if full.Passed {
		t.Fatal("full scan should fail (uncovered CP + orphan)")
	}

	// --since HEAD~1: only the changed plan file (pr.md) scopes uncovered, so
	// CP-002 (from unchanged base.md) is not reported; CP-003 still is, and the
	// orphan CP-099 still fails.
	since, err := Trace(TraceOptions{Dir: dir, Since: "HEAD~1"})
	if err != nil {
		t.Fatal(err)
	}
	if since.Passed {
		t.Fatalf("--since should still fail on CP-003 uncovered + CP-099 orphan, got %+v", since)
	}
	for _, sc := range since.Uncovered {
		if sc.ID == "CP-002" {
			t.Errorf("CP-002 from unchanged plan must not be reported with --since, got %+v", since.Uncovered)
		}
	}
	if len(since.Orphaned) != 1 || since.Orphaned[0].ID != "CP-099" {
		t.Errorf("orphaned = %+v, want [CP-099]", since.Orphaned)
	}

	// Cover CP-003 and drop the orphan: --since passes even though the
	// unchanged base plan still has uncovered CP-002.
	writeTraceFile(t, dir, "tests/a.spec.ts", "test('a', () => { /* CP-001 */ });\ntest('c', () => { /* CP-003 */ });\n")
	ok, err := Trace(TraceOptions{Dir: dir, Since: "HEAD~1"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok.Passed {
		t.Fatalf("--since should pass once changed-plan scenarios are covered and no orphans exist, got %+v", ok)
	}
}

func TestWriteCheckPRComment(t *testing.T) {
	dir := t.TempDir()
	res := CheckResult{
		Dir:      dir,
		Passed:   true,
		ExitCode: 0,
		Stages: []CheckStage{
			{Name: "audit", Status: "pass", Detail: "10 scanned, 0 findings (1 active waiver)"},
			{Name: "verify", Status: "pass", Detail: "3 gate run(s) green across 2 round(s)"},
			{Name: "trace", Status: "fail", Detail: "3/4 covered (75.0%), 1 uncovered, 1 orphaned"},
		},
	}
	res.Passed = false
	res.ExitCode = 2
	res.Trace = &TraceResult{Dir: dir, TotalPlanned: 4, CoveredCount: 3, CoveragePct: 75, Orphaned: []TraceScenario{{ID: "CP-099", TestRefs: []string{"tests/a.spec.ts:5"}}}}
	var sb strings.Builder
	if err := WriteCheckPRComment(&sb, res, dir); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, want := range []string{"qakit check", "FAIL (exit 2)", "`audit`", "`verify`", "`trace`", "orphaned `CP-099`", "tests/a.spec.ts:5", "no local history yet"} {
		if !strings.Contains(out, want) {
			t.Errorf("PR comment missing %q:\n%s", want, out)
		}
	}
}
