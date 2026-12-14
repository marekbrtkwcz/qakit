package engine

import (
	"strings"
	"testing"
)

// RecordCheckHistory feeds `qakit report`: a check run must land as one
// history entry carrying the preset, audit counts, verify duration, and the
// gates that really failed (deduplicated across rounds, never a quarantined
// or cancelled gate), and the Markdown summary must render those trends.
func TestRecordCheckHistoryAndReportMarkdown(t *testing.T) {
	dir := t.TempDir()

	failing := CheckResult{
		Passed: false,
		Status: &StatusResult{Preset: "go-api"},
		Audit:  &AuditResult{Findings: make([]AuditFinding, 2), Waived: 3, Expired: 1},
		Verify: &VerifyResult{
			Preset: "ignored-when-status-has-one",
			Gates: []GateRun{
				{Gate: "unit", Round: 1, ExitCode: 1, DurationMs: 10},
				{Gate: "unit", Round: 2, ExitCode: 1, DurationMs: 20},
				{Gate: "e2e", Round: 1, ExitCode: 1, DurationMs: 5, Quarantined: true},
				{Gate: "lint", Round: 1, ExitCode: 1, DurationMs: 5, Cancelled: true},
				{Gate: "build", Round: 1, ExitCode: 0, DurationMs: 7},
			},
			FlakyGates:       []string{"unit"},
			QuarantinedGates: []string{"e2e"},
		},
	}
	if err := RecordCheckHistory(dir, failing); err != nil {
		t.Fatalf("RecordCheckHistory: %v", err)
	}
	// A check that only ran verify takes the preset from the verify result.
	passing := CheckResult{Passed: true, Verify: &VerifyResult{Preset: "go-api"}}
	if err := RecordCheckHistory(dir, passing); err != nil {
		t.Fatalf("RecordCheckHistory: %v", err)
	}

	res, err := Report(ReportOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if res.TotalRuns != 2 || res.PassedRuns != 1 || res.FailedRuns != 1 {
		t.Fatalf("expected 2 runs (1 passed, 1 failed), got %+v", res)
	}
	var first HistoryEntry
	for _, e := range res.Recent {
		if !e.Passed {
			first = e
		}
	}
	if first.Command != "check" || first.Preset != "go-api" || first.DurationMs != 47 ||
		first.AuditFindings != 2 || first.Waived != 3 || first.Expired != 1 {
		t.Fatalf("failing check recorded wrong summary: %+v", first)
	}
	if strings.Join(first.FailedGates, ",") != "unit" {
		t.Fatalf("only the really failed gate counts, once: got %v", first.FailedGates)
	}
	for _, e := range res.Recent {
		if e.Passed && e.Preset != "go-api" {
			t.Fatalf("a verify-only check must take the verify preset, got %+v", e)
		}
	}

	var sb strings.Builder
	if err := WriteReportMarkdown(&sb, res); err != nil {
		t.Fatalf("WriteReportMarkdown: %v", err)
	}
	md := sb.String()
	for _, want := range []string{
		"## qakit report — " + dir,
		"| 2 | 2 | 1 | 1 | 50.0% |",
		"**Flaky gates:** `unit` (1x)",
		"**Failed gates:** `unit` (1x)",
		"**Quarantined gates:** `e2e` (1x)",
		"**FAIL** | flaky: unit; failed: unit; quarantined: e2e; findings: 2; waived: 3 |",
		"**PASS** |  |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown summary is missing %q:\n%s", want, md)
		}
	}
}

func TestWriteReportMarkdownWithoutHistory(t *testing.T) {
	dir := t.TempDir()
	res, err := Report(ReportOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	var sb strings.Builder
	if err := WriteReportMarkdown(&sb, res); err != nil {
		t.Fatalf("WriteReportMarkdown: %v", err)
	}
	md := sb.String()
	if !strings.Contains(md, "no local history") || !strings.Contains(md, "`"+res.HistoryPath+"`") ||
		!strings.Contains(md, "qakit check --record") {
		t.Fatalf("an empty history must say how to opt in, got:\n%s", md)
	}
}
