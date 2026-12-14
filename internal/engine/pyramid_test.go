package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzePyramidDetectsInvertedPyramid(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"src/math.test.ts": `test("adds", () => {});`,
		"tests/api/users.test.ts": `test("lists users", () => {});
test("creates user", () => {});`,
		"e2e/checkout.spec.ts": `import { test } from "@playwright/test";
test("flow 1", async () => {});
test("flow 2", async () => {});
test("flow 3", async () => {});
test("flow 4", async () => {});
test("flow 5", async () => {});
`,
		"k6/smoke.ts": `export default function () {}`,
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

	res, err := Report(ReportOptions{Dir: dir, Pyramid: true})
	if err != nil {
		t.Fatalf("Report(Pyramid: true): %v", err)
	}
	if res.Pyramid == nil {
		t.Fatal("expected non-nil Pyramid summary")
	}
	if res.Pyramid.TotalFiles != 4 || res.Pyramid.TotalCases != 9 {
		t.Fatalf("unexpected totals: %+v", res.Pyramid)
	}
	if !res.Pyramid.InvertedPyramid || !strings.Contains(res.Pyramid.Warning, "inverted test pyramid") {
		t.Errorf("expected inverted pyramid warning, got %+v", res.Pyramid)
	}

	var md bytes.Buffer
	if err := WriteReportMarkdown(&md, res); err != nil {
		t.Fatalf("WriteReportMarkdown: %v", err)
	}
	if !strings.Contains(md.String(), "### Test pyramid") || !strings.Contains(md.String(), "inverted test pyramid") {
		t.Errorf("markdown missing pyramid section:\n%s", md.String())
	}
}
