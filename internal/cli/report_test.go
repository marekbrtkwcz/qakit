package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestReportCLIEmptyAndPopulated(t *testing.T) {
	dir := t.TempDir()

	// Empty repo -> exit 0 with helpful hint.
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report empty: %v", err)
	}
	if !strings.Contains(out.String(), "No local history recorded yet") {
		t.Fatalf("unexpected empty output:\n%s", out.String())
	}

	// Record one audit run and query --json.
	if err := engine.RecordAuditHistory(dir, engine.AuditResult{Passed: true, Waived: 3}); err != nil {
		t.Fatalf("RecordAuditHistory: %v", err)
	}
	cmd2 := NewRootCmd()
	out.Reset()
	cmd2.SetOut(&out)
	cmd2.SetErr(&bytes.Buffer{})
	cmd2.SetArgs([]string{"report", "--dir", dir, "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("report json: %v", err)
	}
	var res engine.ReportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal report json: %v", err)
	}
	if !res.Exists || res.TotalRuns != 1 || res.Waivers.Latest != 3 {
		t.Fatalf("unexpected report payload: %+v", res)
	}
}

// `report --summary` and `--github-summary` give the CI step summary the
// flaky/quarantine trends — the same surface `qakit check` already has.
func TestReportCLISummaryAndGitHubSummary(t *testing.T) {
	dir := t.TempDir()
	if err := engine.AppendHistory(dir, engine.HistoryEntry{
		Timestamp:   "2026-12-15T09:00:00Z",
		Command:     "verify",
		Passed:      false,
		FailedGates: []string{"tests"},
		FlakyGates:  []string{"lint"},
	}); err != nil {
		t.Fatalf("seed history: %v", err)
	}

	summaryPath := filepath.Join(t.TempDir(), "trend.md")
	ghPath := filepath.Join(t.TempDir(), "step-summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", ghPath)

	var out bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--summary", summaryPath, "--github-summary", "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --summary --github-summary: %v", err)
	}

	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatalf("the Markdown summary must be written: %v", err)
	}
	for _, want := range []string{
		"## qakit report — " + dir,
		"| 1 | 1 | 0 | 1 | 0.0% |",
		"**Flaky gates:** `lint` (1x)",
		"**Failed gates:** `tests` (1x)",
		"### Recent runs",
		"**FAIL**",
	} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("the Markdown summary is missing %q:\n%s", want, summary)
		}
	}

	gh, err := os.ReadFile(ghPath)
	if err != nil {
		t.Fatalf("the GitHub step summary must be appended: %v", err)
	}
	if !strings.Contains(string(gh), "qakit report") {
		t.Errorf("the GitHub step summary must carry the report:\n%s", gh)
	}

	// A repository without history renders an explicit section, not an
	// error, so a CI job can attach the summary unconditionally.
	emptySummary := filepath.Join(t.TempDir(), "empty.md")
	var out2 bytes.Buffer
	cmd = NewRootCmd()
	cmd.SetOut(&out2)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", t.TempDir(), "--summary", emptySummary})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --summary without history must pass: %v", err)
	}
	empty, err := os.ReadFile(emptySummary)
	if err != nil || !strings.Contains(string(empty), "no local history") {
		t.Errorf("a repository without history must render the explicit section (err: %v):\n%s", err, empty)
	}
}

// `report --junit ... --allure <dir>` exports Allure 2 result files (one per
// unique test case) from the JUnit input; --allure without --junit is an error.
func TestReportCLIAllureExport(t *testing.T) {
	dir := t.TempDir()
	junit := `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="run1" tests="2">
  <testcase classname="LoginSpec" name="valid login" time="1.5"/>
  <testcase classname="LoginSpec" name="wrong password" time="0.2">
    <failure message="expected 200, got 401"/>
  </testcase>
</testsuite>
`
	junitPath := filepath.Join(dir, "run1.xml")
	if err := os.WriteFile(junitPath, []byte(junit), 0o644); err != nil {
		t.Fatal(err)
	}
	allureDir := filepath.Join(dir, "allure-results")

	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--junit", junitPath, "--allure", allureDir, "--plain"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --allure: %v", err)
	}
	if !strings.Contains(out.String(), "Allure results: 2 result file(s)") {
		t.Fatalf("plain output must report the export:\n%s", out.String())
	}
	entries, err := os.ReadDir(allureDir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected 2 Allure result files, got %d err=%v", len(entries), err)
	}

	// JSON mode carries the export in the payload.
	cmd2 := NewRootCmd()
	out.Reset()
	cmd2.SetOut(&out)
	cmd2.SetErr(&bytes.Buffer{})
	cmd2.SetArgs([]string{"report", "--dir", dir, "--junit", junitPath, "--allure", allureDir, "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("report --allure --json: %v", err)
	}
	var res engine.ReportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out.String())
	}
	if res.Allure == nil || res.Allure.Results != 2 || res.Allure.Dir != allureDir {
		t.Fatalf("unexpected allure payload: %+v", res.Allure)
	}

	// --allure without --junit fails loudly.
	cmd3 := NewRootCmd()
	cmd3.SetOut(&bytes.Buffer{})
	cmd3.SetErr(&bytes.Buffer{})
	cmd3.SetArgs([]string{"report", "--dir", dir, "--allure", allureDir})
	if err := cmd3.Execute(); err == nil || !strings.Contains(err.Error(), "--allure requires --junit") {
		t.Fatalf("expected the requires-junit error, got %v", err)
	}
}

// `report --compare N` compares the latest N runs with the N before them.
func TestReportCLICompare(t *testing.T) {
	dir := t.TempDir()
	for _, e := range []engine.HistoryEntry{
		{Command: "verify", Passed: true},
		{Command: "verify", Passed: true},
		{Command: "verify", Passed: false, FailedGates: []string{"db"}},
		{Command: "verify", Passed: false, FailedGates: []string{"db"}, FlakyGates: []string{"api"}},
	} {
		if err := engine.AppendHistory(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--compare", "2", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --compare: %v", err)
	}
	var res engine.ReportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out.String())
	}
	if res.Compare == nil || res.Compare.After.PassRate != 0 || res.Compare.Before.PassRate != 100 {
		t.Fatalf("unexpected compare: %+v", res.Compare)
	}
	if len(res.Compare.NewFlaky) != 1 || res.Compare.NewFlaky[0] != "api" || !res.Compare.Regressed {
		t.Fatalf("unexpected compare details: %+v", res.Compare)
	}
}

func TestReportCLIJSONWritesHTMLAndSummary(t *testing.T) {
	dir := t.TempDir()
	if err := engine.AppendHistory(dir, engine.HistoryEntry{Command: "verify", Passed: true}); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(dir, "out", "report.html")
	mdPath := filepath.Join(dir, "out", "summary.md")

	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"report", "--dir", dir, "--json", "--html", htmlPath, "--summary", mdPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report --json --html --summary: %v", err)
	}
	var res engine.ReportResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal report JSON: %v\n%s", err, out.String())
	}
	if res.TotalRuns != 1 {
		t.Fatalf("expected 1 run in JSON, got %+v", res)
	}
	htmlBytes, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(htmlBytes), "<!DOCTYPE html>") {
		t.Fatalf("expected HTML report at %s, err=%v", htmlPath, err)
	}
	mdBytes, err := os.ReadFile(mdPath)
	if err != nil || len(mdBytes) == 0 {
		t.Fatalf("expected Markdown summary at %s, err=%v", mdPath, err)
	}
}
