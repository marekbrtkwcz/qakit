package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBaselineAcceptsKnownAndFailsOnNewFindings(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.spec.ts", "test.skip(\"old\", () => {});\ntest.skip(\"dup\", () => {});\n")

	first, err := Run(Options{Dir: dir})
	if err != nil || first.Passed || len(first.Findings) != 2 || first.Baseline != "" {
		t.Fatalf("expected 2 findings and no baseline, got %+v (err %v)", first, err)
	}
	if err := WriteBaseline(filepath.Join(dir, BaselineFileName), NewBaseline(first)); err != nil {
		t.Fatalf("WriteBaseline: %v", err)
	}

	// 1. With the baseline the same findings pass, even after lines shift and
	//    indentation changes (fingerprints ignore line numbers and whitespace).
	writeTestFile(t, dir, "a.spec.ts", "// new header\n\n  test.skip(\"old\",   () => {});\ntest.skip(\"dup\", () => {});\n")
	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed || res.Baselined != 2 || len(res.Findings) != 0 || res.StaleBaseline != 0 || res.Unwaived != 0 {
		t.Fatalf("baselined findings should pass: %+v", res)
	}
	if res.Baseline != filepath.Join(dir, BaselineFileName) {
		t.Fatalf("Baseline = %q", res.Baseline)
	}

	// 2. A new skip fails, including a second copy of an already-baselined line.
	writeTestFile(t, dir, "a.spec.ts", "test.skip(\"old\", () => {});\ntest.skip(\"dup\", () => {});\ntest.skip(\"dup\", () => {});\n")
	writeTestFile(t, dir, "b.spec.ts", "it.only(\"new\", () => {});\n")
	res, err = Run(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || len(res.Findings) != 2 || res.Baselined != 2 || res.Unwaived != 2 {
		t.Fatalf("new findings must fail past the baseline: %+v", res)
	}

	// 3. Fixed findings are reported as stale baseline entries.
	writeTestFile(t, dir, "a.spec.ts", "test(\"fixed\", () => { expect(status).toBe(200); });\n")
	if err := os.Remove(filepath.Join(dir, "b.spec.ts")); err != nil {
		t.Fatal(err)
	}
	res, err = Run(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed || res.StaleBaseline != 2 || res.Baselined != 0 {
		t.Fatalf("expected 2 stale baseline entries, got %+v", res)
	}

	// 4. IgnoreBaseline reports everything again.
	writeTestFile(t, dir, "a.spec.ts", "test.skip(\"old\", () => {});\n")
	res, err = Run(Options{Dir: dir, IgnoreBaseline: true})
	if err != nil || res.Passed || res.Baseline != "" || res.Baselined != 0 {
		t.Fatalf("IgnoreBaseline must report every finding: %+v (err %v)", res, err)
	}
}

func TestBaselineLoadErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, BaselineFileName), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct{ content, want string }{
		"invalid json":   {"{", "parse audit baseline"},
		"wrong schema":   {`{"schemaVersion":9,"entries":[]}`, "unsupported schemaVersion"},
		"zero count":     {`{"schemaVersion":1,"entries":[{"path":"a.ts","rule":"skip-test","snippet":"x","count":0}]}`, "count >= 1"},
		"missing fields": {`{"schemaVersion":1,"entries":[{"count":1}]}`, "needs path, rule"},
	} {
		t.Run(name, func(t *testing.T) {
			write(tc.content)
			if _, err := Run(Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}

	// An explicit baseline path that does not exist is an error, not a silent no-op.
	if _, err := Run(Options{Dir: t.TempDir(), BaselinePath: "missing.json"}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected a missing-baseline error, got %v", err)
	}
}

func TestPruneBaselineDropsStaleAndNeverAcceptsNew(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.spec.ts", "test.skip(\"old1\", () => {});\ntest.skip(\"old2\", () => {});\n")

	initial, err := Run(Options{Dir: dir, IgnoreBaseline: true})
	if err != nil {
		t.Fatalf("initial Run: %v", err)
	}
	bPath := ResolveBaselinePath(dir, "")
	if err := WriteBaseline(bPath, NewBaseline(initial)); err != nil {
		t.Fatalf("WriteBaseline: %v", err)
	}

	// Fix old1, keep old2, and introduce a brand-new skip.
	writeTestFile(t, dir, "a.spec.ts", "test.skip(\"old2\", () => {});\ntest.skip(\"brand-new\", () => {});\n")
	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatalf("Run with baseline: %v", err)
	}
	if res.StaleBaseline != 1 || res.Baselined != 1 || len(res.Findings) != 1 {
		t.Fatalf("expected 1 stale, 1 baselined, 1 new finding, got %+v", res)
	}

	pruned := PruneBaseline(res)
	if len(pruned.Entries) != 1 || !strings.Contains(pruned.Entries[0].Snippet, "old2") {
		t.Fatalf("PruneBaseline must keep only old2 and never add brand-new, got %+v", pruned.Entries)
	}
}

func TestRunAppliesManifestAuditExclude(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "fixtures.spec.ts", "test.skip(\"fixture\", () => {});\n")
	writeTestFile(t, dir, ".qakit.json", `{
  "schemaVersion": 1,
  "qakitVersion": "dev",
  "preset": "ai-overlay",
  "adapters": ["agy"],
  "audit": {"exclude": ["fixtures.spec.ts"]},
  "files": {}
}`)

	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Passed || len(res.Findings) != 0 {
		t.Fatalf("expected manifest audit.exclude to skip fixtures.spec.ts, got %+v", res.Findings)
	}
}
