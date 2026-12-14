package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzeJUnitDetectsFlakyAndSlowestCases(t *testing.T) {
	dir := t.TempDir()
	run1 := `<?xml version="1.0" encoding="UTF-8"?>
<testsuites>
  <testsuite name="checkout">
    <testcase classname="checkout.spec.ts" name="applies coupon" time="1.200"/>
    <testcase classname="checkout.spec.ts" name="renders cart" time="0.400"/>
    <testcase classname="checkout.spec.ts" name="skipped case" time="0.000"><skipped/></testcase>
  </testsuite>
</testsuites>`
	run2 := `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="checkout">
  <testcase classname="checkout.spec.ts" name="applies coupon" time="2.500">
    <failure message="expected 42 to equal 40">AssertionError: expected 42 to equal 40</failure>
  </testcase>
  <testcase classname="checkout.spec.ts" name="renders cart" time="0.500"/>
</testsuite>`

	f1 := filepath.Join(dir, "run1.xml")
	f2 := filepath.Join(dir, "run2.xml")
	if err := os.WriteFile(f1, []byte(run1), 0o644); err != nil {
		t.Fatalf("write run1: %v", err)
	}
	if err := os.WriteFile(f2, []byte(run2), 0o644); err != nil {
		t.Fatalf("write run2: %v", err)
	}

	// Directory expansion should pick up both XML files.
	ja, err := AnalyzeJUnit([]string{dir})
	if err != nil {
		t.Fatalf("AnalyzeJUnit: %v", err)
	}
	if len(ja.Files) != 2 || ja.TotalCases != 5 || ja.UniqueCases != 3 {
		t.Fatalf("unexpected summary: %+v", ja)
	}
	if len(ja.FlakyCases) != 1 {
		t.Fatalf("FlakyCases = %+v, want 1", ja.FlakyCases)
	}
	fc := ja.FlakyCases[0]
	if fc.ID != "checkout.spec.ts > applies coupon" || fc.Passes != 1 || fc.Failures != 1 || !strings.Contains(fc.LastError, "expected 42") {
		t.Errorf("unexpected flaky case: %+v", fc)
	}
	if len(ja.SlowestCases) < 2 || ja.SlowestCases[0].ID != "checkout.spec.ts > applies coupon" || ja.SlowestCases[0].MaxDurationSec != 2.5 {
		t.Errorf("unexpected slowest cases: %+v", ja.SlowestCases)
	}
}

func TestAnalyzeJUnitErrors(t *testing.T) {
	emptyDir := t.TempDir()
	if _, err := AnalyzeJUnit([]string{emptyDir}); err == nil {
		t.Fatal("expected error for directory with no XML files")
	}
	badFile := filepath.Join(emptyDir, "bad.xml")
	if err := os.WriteFile(badFile, []byte("<notjunit/>"), 0o644); err != nil {
		t.Fatalf("write bad xml: %v", err)
	}
	if _, err := AnalyzeJUnit([]string{badFile}); err == nil {
		t.Fatal("expected error for unexpected root element")
	}
}

func TestReportGateDurationDriftAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	samples := []VerifyResult{
		{Passed: true, Gates: []GateRun{{Gate: "e2e", DurationMs: 1000}, {Gate: "lint", DurationMs: 200}}},
		{Passed: true, Gates: []GateRun{{Gate: "e2e", DurationMs: 1050}, {Gate: "lint", DurationMs: 210}}},
		{Passed: true, Gates: []GateRun{{Gate: "e2e", DurationMs: 1000}, {Gate: "lint", DurationMs: 190}}},
		// Latest run: e2e jumps from ~1000ms to 2000ms (+100% -> regression), lint stays ~200ms.
		{Passed: true, Gates: []GateRun{{Gate: "e2e", DurationMs: 2000}, {Gate: "lint", DurationMs: 205}}},
	}
	for _, s := range samples {
		if err := RecordVerifyHistory(dir, s); err != nil {
			t.Fatalf("RecordVerifyHistory: %v", err)
		}
	}

	junitFile := filepath.Join(dir, "junit.xml")
	junitXML := `<testsuite name="s"><testcase classname="a.spec.ts" name="t1" time="1.0"/><testcase classname="a.spec.ts" name="t1" time="1.5"><failure message="boom"/></testcase></testsuite>`
	if err := os.WriteFile(junitFile, []byte(junitXML), 0o644); err != nil {
		t.Fatalf("write junit: %v", err)
	}

	res, err := Report(ReportOptions{Dir: dir, Last: 10, JUnitPaths: []string{junitFile}})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if len(res.GateDurations) != 2 {
		t.Fatalf("GateDurations = %+v, want 2", res.GateDurations)
	}
	if res.GateDurations[0].Gate != "e2e" || !res.GateDurations[0].Regression || res.GateDurations[0].DriftPct <= 30 {
		t.Errorf("expected e2e duration regression first, got %+v", res.GateDurations[0])
	}
	if res.GateDurations[1].Gate != "lint" || res.GateDurations[1].Regression {
		t.Errorf("expected lint without regression, got %+v", res.GateDurations[1])
	}

	var md bytes.Buffer
	if err := WriteReportMarkdown(&md, res); err != nil {
		t.Fatalf("WriteReportMarkdown: %v", err)
	}
	text := md.String()
	for _, want := range []string{"Gate duration trends", "(REGRESSION)", "JUnit test-case diagnostics", "a.spec.ts > t1"} {
		if !strings.Contains(text, want) {
			t.Errorf("markdown missing %q:\n%s", want, text)
		}
	}
}
