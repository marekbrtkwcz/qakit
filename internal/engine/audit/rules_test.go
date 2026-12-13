package audit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuditDetectsTautologyEmptyCatchEmptyTestAndRunnerWeakening(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"tests/app.test.ts": `import { expect, test } from "vitest";
test("tautology", () => {
  expect(true).toBe(true);
});
test("swallowed error", () => {
  try { doWork(); } catch (e) {}
});
test("empty body", () => {});
`,
		"src/app.ts": `export function ok() {
  // Production files must not trigger test-only rules like empty catch/tautology.
  try { return true; } catch {}
}
`,
		"tests/test_sample.py": `def test_tautology():
    assert True

def test_empty_body():
    pass

def test_swallowed():
    try:
        risky()
    except Exception:
        pass
`,
		"package.json": `{
  "scripts": {
    "test": "vitest run --passWithNoTests"
  }
}
`,
		"pyproject.toml": `[tool.pytest.ini_options]
addopts = "-q -k 'not slow'"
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

	got := map[string]bool{}
	for _, f := range res.Findings {
		if f.Path == "src/app.ts" {
			t.Fatalf("unexpected finding in non-test file src/app.ts: %+v", f)
		}
		got[f.Path+":"+string(f.Rule)] = true
	}

	for _, want := range []string{
		"tests/app.test.ts:tautology-assert",
		"tests/app.test.ts:empty-catch",
		"tests/app.test.ts:empty-test",
		"tests/test_sample.py:tautology-assert",
		"tests/test_sample.py:empty-test",
		"tests/test_sample.py:empty-catch",
		"package.json:runner-weakening",
		"pyproject.toml:runner-weakening",
	} {
		if !got[want] {
			t.Fatalf("missing expected finding %s; got findings: %+v", want, res.Findings)
		}
	}
}
