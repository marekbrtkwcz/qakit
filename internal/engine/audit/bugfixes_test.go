package audit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuditStringLiteralsAndNewRules(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"strings_test.go": `package sample
import "testing"
func TestStrings(t *testing.T) {
	_ = "//nolint:errcheck"
	_ = "// eslint-disable-next-line"
}
func FuzzThing(f *testing.F) {
	f.Skip("not ready")
}
func helper(tb testing.TB) {
	tb.SkipNow()
}
`,
		"waiver_in_string.test.ts": `import { test } from "vitest";
test.skip("qakit-waiver: owner=@a expires=2099-01-01 reason=fake", () => {});
`,
		"jsx_suppress.tsx": `export const C = () => <div>{/* @ts-expect-error */}</div>;
`,
		"star_code.py": `*args = [1, 2, 3]
`,
		".github/workflows/ci.yml": `jobs:
  test:
    steps:
      - continue-on-error: true
        run: npm test
`,
	}

	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := map[string]Rule{}
	for _, f := range res.Findings {
		if f.Path == "strings_test.go" && f.Rule == RuleSuppressLint {
			t.Fatalf("unexpected lint suppression finding inside Go string literal: %+v", f)
		}
		if f.Path == "waiver_in_string.test.ts" && f.Status != StatusUnwaived {
			t.Fatalf("waiver inside string literal must not be accepted: %+v", f)
		}
		got[f.Path+":"+string(f.Rule)] = f.Rule
	}

	for _, want := range []string{
		"strings_test.go:skip-test",
		"waiver_in_string.test.ts:skip-test",
		"jsx_suppress.tsx:suppress-type",
		".github/workflows/ci.yml:ci-continue-on-error",
	} {
		if _, ok := got[want]; !ok {
			t.Fatalf("missing expected finding %s; got findings: %+v", want, res.Findings)
		}
	}
}

func TestAuditFailsOnMalformedManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte("{invalid json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := Run(Options{Dir: dir}); err == nil {
		t.Fatalf("expected audit.Run to fail on malformed .qakit.json instead of silently dropping audit.exclude")
	}
}

func TestAuditLexerRegexNestedTemplateAndCRLF(t *testing.T) {
	dir := t.TempDir()
	js := "const re1 = /\"/;\n" +
		"const re2 = /\\/\\*/;\n" +
		"const msg = `${fn(`inner`)}`;\n" +
		"const s = \"line1\\\r\nstill-in-string test.skip('fake')\";\n" +
		"test.skip('real skip after regex and nested template', () => {});\n"
	if err := os.WriteFile(filepath.Join(dir, "lexer.test.ts"), []byte(js), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	res, err := Run(Options{Dir: dir})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Findings) != 1 || res.Findings[0].Line != 6 {
		t.Fatalf("expected exactly 1 finding on line 6 (real skip), got %+v", res.Findings)
	}
}
