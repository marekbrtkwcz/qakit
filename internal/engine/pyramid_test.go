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

func writePyramidFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func pyramidLayer(t *testing.T, res PyramidSummary, layer string) PyramidLayer {
	t.Helper()
	for _, l := range res.Layers {
		if l.Layer == layer {
			return l
		}
	}
	t.Fatalf("layer %q missing from %+v", layer, res.Layers)
	return PyramidLayer{}
}

// Word boundaries: "capitalize" must not land in api, production code under
// perf/ must not count as a perf test, and a Playwright request-fixture test
// under tests/api/ is api, not e2e.
func TestAnalyzePyramidClassification(t *testing.T) {
	dir := t.TempDir()
	writePyramidFile(t, dir, "src/utils/capitalize.test.ts", `test("capitalizes", () => {});`)
	writePyramidFile(t, dir, "src/perf/metrics.ts", `export function computeMetrics(): number { return 42; }`)
	writePyramidFile(t, dir, "tests/api/users.test.ts", `import { test, expect } from "@playwright/test";
test("lists users via APIRequestContext", async ({ request }) => {});`)
	writePyramidFile(t, dir, "src/security/auth.test.ts", `test("rejects weak tokens", () => {});`)
	writePyramidFile(t, dir, "src/utils/mysecurityutil.test.ts", `test("helper", () => {});`)
	writePyramidFile(t, dir, "e2e/checkout.spec.ts", `import { test } from "@playwright/test";
test("checkout flow", async ({ page }) => {});`)

	res, err := AnalyzePyramid(dir)
	if err != nil {
		t.Fatalf("AnalyzePyramid: %v", err)
	}
	if got := pyramidLayer(t, res, "unit"); got.Files != 2 || got.Cases != 2 {
		t.Errorf("capitalize.test.ts and mysecurityutil.test.ts must be unit (2 files, 2 cases), got %+v", got)
	}
	if got := pyramidLayer(t, res, "api"); got.Files != 2 || got.Cases != 2 {
		t.Errorf("tests/api/ + security/ must be api (2 files, 2 cases), got %+v", got)
	}
	if got := pyramidLayer(t, res, "e2e"); got.Files != 1 || got.Cases != 1 {
		t.Errorf("e2e/checkout.spec.ts must be e2e, got %+v", got)
	}
	if got := pyramidLayer(t, res, "perf"); got.Files != 0 || got.Cases != 0 {
		t.Errorf("production code src/perf/metrics.ts must not count as perf, got %+v", got)
	}
	if res.TotalFiles != 5 {
		t.Errorf("expected 5 counted files (metrics.ts excluded), got %d", res.TotalFiles)
	}
}

// A k6 script (non-test-named file under k6/) still counts as one perf case.
func TestAnalyzePyramidK6ScriptCounts(t *testing.T) {
	dir := t.TempDir()
	writePyramidFile(t, dir, "k6/smoke.ts", `import http from "k6/http";
export default function () { http.get("https://example.test"); }`)
	writePyramidFile(t, dir, "k6/lib/helpers.ts", `export function tag(name: string): string { return name; }`)

	res, err := AnalyzePyramid(dir)
	if err != nil {
		t.Fatalf("AnalyzePyramid: %v", err)
	}
	if got := pyramidLayer(t, res, "perf"); got.Files != 1 || got.Cases != 1 {
		t.Errorf("expected only k6/smoke.ts as 1 perf case (helper excluded), got %+v", got)
	}
}

// Case counting must not overcount: /re/.test(, comments mentioning "it (",
// and Go's TestMain are not test cases; test.only/test.skip are.
func TestAnalyzePyramidCaseCounting(t *testing.T) {
	dir := t.TempDir()
	writePyramidFile(t, dir, "src/one.test.ts", `// it ( looks like a test but is a comment
/* test("block comment") */
const re = /re/;
re.test("string");
test("real test", () => {});
test.only("focused", () => {});
test.skip("skipped", () => {});
it("another real", () => {});`)
	writePyramidFile(t, dir, "src/math_test.go", `package math

func TestMain(m *testing.M) { os.Exit(m.Run()) }
func TestAdd(t *testing.T) {}
func TestSub(t *testing.T) {}`)
	writePyramidFile(t, dir, "tests/login.feature", `Feature: login
  Scenario: valid credentials
  Scenario Outline: invalid passwords
    Examples:
      | password |
      | wrong    |`)
	writePyramidFile(t, dir, "tests/calc/CalcTests.cs", `public class CalcTests {
  [TestMethod] public void Adds() {}
  [TestInitialize] public void Setup() {}
  [Fact] public void TheoryCase() {}
}`)
	writePyramidFile(t, dir, "tests/OrderTest.java", `class OrderTest {
  @Test void plain() {}
  @ParameterizedTest void params() {}
}`)

	res, err := AnalyzePyramid(dir)
	if err != nil {
		t.Fatalf("AnalyzePyramid: %v", err)
	}
	// None of these paths carry a layer keyword, so everything lands in unit:
	// one.test.ts = 4 JS cases (test, test.only, test.skip, it — the comment,
	// block comment, and /re/.test( are not counted), math_test.go = 2 Go
	// cases (TestMain excluded), login.feature = 2 scenarios, CalcTests.cs = 2
	// ([TestMethod] + [Fact], [TestInitialize] excluded), OrderTest.java = 2
	// (@Test + @ParameterizedTest).
	unit := pyramidLayer(t, res, "unit")
	if unit.Files != 5 || unit.Cases != 12 {
		t.Errorf("unit layer: expected 5 files / 12 cases, got %+v", unit)
	}
	if res.TotalFiles != 5 || res.TotalCases != 12 {
		t.Errorf("expected 5 files / 12 cases total, got files=%d cases=%d (%+v)", res.TotalFiles, res.TotalCases, res.Layers)
	}
}

// An unreadable test file is an error (same policy as trace), not a silent skip.
func TestAnalyzePyramidUnreadableTestFileFails(t *testing.T) {
	dir := t.TempDir()
	writePyramidFile(t, dir, "src/ok.test.ts", `test("ok", () => {});`)
	link := filepath.Join(dir, "src", "broken.test.ts")
	if err := os.Symlink(filepath.Join(dir, "src", "does-not-exist.ts"), link); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="Windows without symlink privilege; covered on Linux and macOS CI"
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := AnalyzePyramid(dir); err == nil || !strings.Contains(err.Error(), "read test file") {
		t.Fatalf("expected a read error for the dangling symlink, got: %v", err)
	}
}
