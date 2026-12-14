package engine

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const junitRun1 = `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="run1" tests="2">
  <testcase classname="LoginSpec" name="valid login" time="1.500"/>
  <testcase classname="LoginSpec" name="wrong password" time="0.250"/>
</testsuite>
`

const junitRun2 = `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="run2" tests="2">
  <testcase classname="LoginSpec" name="valid login" time="1.700">
    <failure message="expected 200, got 500">stack trace line</failure>
  </testcase>
  <testcase classname="LoginSpec" name="reset flow" time="0.100">
    <skipped message="not configured"/>
  </testcase>
</testsuite>
`

func writeJUnit(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func readAllureResults(t *testing.T, dir string) map[string]map[string]any {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), "-result.json") {
			t.Fatalf("unexpected file in Allure dir: %s", e.Name())
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var r map[string]any
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatalf("result file %s is not valid JSON: %v", e.Name(), err)
		}
		out[r["fullName"].(string)] = r
	}
	return out
}

func TestWriteAllureResults(t *testing.T) {
	dir := t.TempDir()
	f1 := writeJUnit(t, dir, "run1.xml", junitRun1)
	f2 := writeJUnit(t, dir, "run2.xml", junitRun2)
	outDir := filepath.Join(dir, "allure-results")

	n, err := WriteAllureResults([]string{f1, f2}, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("expected 3 unique cases exported, got %d", n)
	}
	results := readAllureResults(t, outDir)

	// "valid login" passed in run1 and failed in run2: failed + flaky.
	flaky := results["LoginSpec > valid login"]
	if flaky == nil || flaky["status"] != "failed" {
		t.Fatalf("flaky case must export as failed, got %+v", flaky)
	}
	det, _ := flaky["statusDetails"].(map[string]any)
	if det == nil || det["flaky"] != true || !strings.Contains(det["message"].(string), "expected 200") {
		t.Fatalf("flaky case must carry statusDetails.flaky + error, got %+v", det)
	}
	labels, _ := flaky["labels"].([]any)
	hasFlakyLabel := false
	for _, l := range labels {
		lm := l.(map[string]any)
		if lm["name"] == "flaky" && lm["value"] == "true" {
			hasFlakyLabel = true
		}
		if lm["name"] == "suite" && lm["value"] != "LoginSpec" {
			t.Fatalf("suite label must be the classname, got %+v", lm)
		}
	}
	if !hasFlakyLabel {
		t.Fatalf("flaky case must carry a flaky label, got %+v", labels)
	}
	// historyId follows the Allure convention: md5 of fullName.
	wantHistory := md5.Sum([]byte("LoginSpec > valid login"))
	if flaky["historyId"] != hex.EncodeToString(wantHistory[:]) {
		t.Fatalf("historyId must be md5(fullName), got %v", flaky["historyId"])
	}
	if flaky["stop"].(float64) != 1700 {
		t.Fatalf("stop must carry the max duration in ms, got %v", flaky["stop"])
	}

	// Passed and skipped cases export with their own statuses.
	if results["LoginSpec > wrong password"]["status"] != "passed" {
		t.Fatalf("passing case must export as passed, got %+v", results["LoginSpec > wrong password"])
	}
	if results["LoginSpec > reset flow"]["status"] != "skipped" {
		t.Fatalf("skipped case must export as skipped, got %+v", results["LoginSpec > reset flow"])
	}

	// Re-export is deterministic: same uuids, no duplicates.
	n2, err := WriteAllureResults([]string{f1, f2}, outDir)
	if err != nil || n2 != 3 {
		t.Fatalf("re-export: n=%d err=%v", n2, err)
	}
	if got := readAllureResults(t, outDir); len(got) != 3 {
		t.Fatalf("re-export must not duplicate result files, got %d", len(got))
	}

	// A testsuite timestamp places the case on a real timeline.
	tsDir := t.TempDir()
	tsJUnit := `<?xml version="1.0"?>
<testsuite name="s" timestamp="2026-02-03T10:00:00Z" tests="1">
  <testcase classname="Cart" name="adds item" time="2.5"/>
</testsuite>
`
	f3 := writeJUnit(t, tsDir, "ts.xml", tsJUnit)
	tsOut := filepath.Join(tsDir, "out")
	if _, err := WriteAllureResults([]string{f3}, tsOut); err != nil {
		t.Fatal(err)
	}
	tsResults := readAllureResults(t, tsOut)
	c := tsResults["Cart > adds item"]
	// 2026-02-03T10:00:00Z in epoch ms; stop = start + 2500ms.
	if c["start"].(float64) != 1770112800000 || c["stop"].(float64) != 1770112802500 {
		t.Fatalf("timestamp must drive start/stop, got start=%v stop=%v", c["start"], c["stop"])
	}

	// Errors: no input, and input without any test case.
	if _, err := WriteAllureResults(nil, outDir); err == nil {
		t.Fatal("empty input must error")
	}
	empty := writeJUnit(t, dir, "empty.xml", `<?xml version="1.0"?><testsuite name="e" tests="0"></testsuite>`)
	if _, err := WriteAllureResults([]string{empty}, filepath.Join(dir, "out2")); err == nil {
		t.Fatal("input without test cases must error")
	}
}

func TestReportAllureRequiresJUnit(t *testing.T) {
	dir := t.TempDir()
	if _, err := Report(ReportOptions{Dir: dir, AllureDir: filepath.Join(dir, "allure")}); err == nil ||
		!strings.Contains(err.Error(), "--allure requires --junit") {
		t.Fatalf("expected the requires-junit error, got %v", err)
	}

	f1 := writeJUnit(t, dir, "run1.xml", junitRun1)
	res, err := Report(ReportOptions{Dir: dir, JUnitPaths: []string{f1}, AllureDir: filepath.Join(dir, "allure")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Allure == nil || res.Allure.Results != 2 {
		t.Fatalf("expected 2 exported results in the report result, got %+v", res.Allure)
	}
}
