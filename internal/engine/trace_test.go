package engine

import (
	"os"
	"path/filepath"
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

	// Cover CP-002 in a Python test: default mode should pass (NB-001 is warning only),
	// while Strict mode should still fail (uncovered NB-001 + orphaned NB-099).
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
		t.Fatalf("expected non-strict Trace to pass when all CP-* are covered, got %+v", res2)
	}

	resStrict, err := Trace(TraceOptions{Dir: dir, Strict: true})
	if err != nil {
		t.Fatalf("Trace (strict): %v", err)
	}
	if resStrict.Passed {
		t.Fatal("expected strict Trace to fail on uncovered NB-001 and orphaned NB-099")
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
