package engine

import (
	"strings"
	"testing"
)

func TestReportEmptyWhenMissing(t *testing.T) {
	dir := t.TempDir()
	res, err := Report(ReportOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Report failed: %v", err)
	}
	if res.Exists || res.TotalRuns != 0 {
		t.Fatalf("expected missing history, got %+v", res)
	}
	if ShouldRecordHistory(dir, false) {
		t.Fatal("ShouldRecordHistory should be false before opt-in")
	}
	if !ShouldRecordHistory(dir, true) {
		t.Fatal("ShouldRecordHistory should be true when explicit")
	}
}

func TestHistoryRecordAndReportAggregatesTrends(t *testing.T) {
	dir := t.TempDir()

	if err := RecordAuditHistory(dir, AuditResult{Passed: true, Waived: 2}); err != nil {
		t.Fatalf("RecordAuditHistory #1: %v", err)
	}
	if !ShouldRecordHistory(dir, false) {
		t.Fatal("ShouldRecordHistory should become true once history.jsonl exists")
	}
	if err := RecordVerifyHistory(dir, VerifyResult{
		Preset:           "go-api",
		Passed:           false,
		FlakyGates:       []string{"test"},
		QuarantinedGates: []string{"e2e"},
		Gates: []GateRun{
			{Gate: "vet", ExitCode: 0, DurationMs: 120},
			{Gate: "test", ExitCode: 1, DurationMs: 450},
			{Gate: "e2e", ExitCode: 1, Quarantined: true, DurationMs: 900},
		},
	}); err != nil {
		t.Fatalf("RecordVerifyHistory: %v", err)
	}
	if err := RecordAuditHistory(dir, AuditResult{Passed: true, Waived: 5}); err != nil {
		t.Fatalf("RecordAuditHistory #2: %v", err)
	}

	res, err := Report(ReportOptions{Dir: dir, Last: 10})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if !res.Exists || res.TotalRuns != 3 || res.WindowRuns != 3 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if res.PassedRuns != 2 || res.FailedRuns != 1 {
		t.Fatalf("expected 2 passed / 1 failed, got %d / %d", res.PassedRuns, res.FailedRuns)
	}
	if len(res.TopFlakyGates) != 1 || res.TopFlakyGates[0].Gate != "test" || res.TopFlakyGates[0].Count != 1 {
		t.Fatalf("unexpected TopFlakyGates: %+v", res.TopFlakyGates)
	}
	if len(res.TopFailedGates) != 1 || res.TopFailedGates[0].Gate != "test" {
		t.Fatalf("unexpected TopFailedGates (quarantined e2e should not count as failed): %+v", res.TopFailedGates)
	}
	if len(res.TopQuarantined) != 1 || res.TopQuarantined[0].Gate != "e2e" {
		t.Fatalf("unexpected TopQuarantined: %+v", res.TopQuarantined)
	}
	if res.Waivers.Samples != 2 || res.Waivers.First != 2 || res.Waivers.Latest != 5 || res.Waivers.Delta != 3 {
		t.Fatalf("unexpected Waivers trend: %+v", res.Waivers)
	}

	windowed, err := Report(ReportOptions{Dir: dir, Last: 2})
	if err != nil {
		t.Fatalf("Report windowed: %v", err)
	}
	if windowed.TotalRuns != 3 || windowed.WindowRuns != 2 {
		t.Fatalf("expected TotalRuns=3 WindowRuns=2, got %+v", windowed)
	}
}

func TestReportCompareWindows(t *testing.T) {
	dir := t.TempDir()
	// before-window: 2 runs, 1 passed, flaky "web"; after-window: 2 runs, 0 passed, flaky "web" + new flaky "api", failed "db".
	entries := []HistoryEntry{
		{Command: "verify", Passed: true, FlakyGates: []string{"web"}},
		{Command: "verify", Passed: false, FailedGates: []string{"web"}, FlakyGates: []string{"web"}},
		{Command: "verify", Passed: false, FailedGates: []string{"db", "api"}, FlakyGates: []string{"web", "api"}},
		{Command: "verify", Passed: false, FailedGates: []string{"db"}, FlakyGates: []string{"api"}},
	}
	for _, e := range entries {
		if err := AppendHistory(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Report(ReportOptions{Dir: dir, Compare: 2})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Compare
	if c == nil {
		t.Fatal("compare result missing")
	}
	if c.Before.Runs != 2 || c.After.Runs != 2 || c.Before.Passed != 1 || c.After.Passed != 0 {
		t.Fatalf("windows wrong: %+v", c)
	}
	if c.Before.PassRate != 50 || c.After.PassRate != 0 || c.PassRateDelta != -50 {
		t.Fatalf("pass rates wrong: %+v", c)
	}
	// "api" is newly flaky and newly failed; "db" is a new failure.
	if strings.Join(c.NewFlaky, ",") != "api" || strings.Join(c.NewFailures, ",") != "api,db" {
		t.Fatalf("new flaky/failures wrong: %+v", c)
	}
	if !c.Regressed {
		t.Fatal("must be flagged regressed")
	}

	// Not enough history -> loud error.
	small := t.TempDir()
	if err := AppendHistory(small, HistoryEntry{Command: "verify", Passed: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := Report(ReportOptions{Dir: small, Compare: 2}); err == nil {
		t.Fatal("compare with <2 runs must error")
	}
}
