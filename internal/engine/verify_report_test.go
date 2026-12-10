package engine

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
)

// verifyReportSample builds a two-round result with one failing gate run whose
// output carries ANSI color codes and a raw control character (both must not
// corrupt the XML report).
func verifyReportSample() VerifyResult {
	return VerifyResult{
		Dir:             ".",
		Preset:          "api-only",
		Modules:         []string{"hooks"},
		Rounds:          2,
		ConfiguredGates: []string{"lint", "tests"},
		Passed:          false,
		Failed:          1,
		Gates: []GateRun{
			{Gate: "lint", Command: []string{"npm", "run", "lint"}, Round: 1, DurationMs: 1500},
			{
				Gate:       "tests",
				Command:    []string{"npm", "test"},
				Round:      1,
				ExitCode:   1,
				DurationMs: 200,
				Output:     "\x1b[31mboom\x1b[0m bad assertion\x00",
			},
			{Gate: "lint", Command: []string{"npm", "run", "lint"}, Round: 2, DurationMs: 900},
		},
	}
}

func TestWriteJUnitReport(t *testing.T) {
	res := verifyReportSample()

	var buf bytes.Buffer
	if err := WriteJUnit(&buf, res); err != nil {
		t.Fatalf("WriteJUnit failed: %v", err)
	}
	raw := buf.Bytes()
	if !bytes.HasPrefix(raw, []byte(xml.Header)) {
		t.Fatalf("expected an XML declaration, got:\n%s", raw)
	}
	if bytes.ContainsRune(raw, 0x1b) || bytes.ContainsRune(raw, 0x00) {
		t.Fatalf("report must strip ANSI codes and control characters:\n%q", raw)
	}

	var doc junitTestSuites
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("report is not well-formed XML: %v\n%s", err, raw)
	}
	if doc.Tests != 3 || doc.Failures != 1 {
		t.Fatalf("expected 3 tests / 1 failure at the top level, got %+v", doc)
	}
	if len(doc.Suites) != 2 {
		t.Fatalf("expected one testsuite per round, got %d", len(doc.Suites))
	}
	if doc.Suites[0].Tests != 2 || doc.Suites[0].Failures != 1 || doc.Suites[0].Time != "1.700" {
		t.Fatalf("unexpected round 1 suite: %+v", doc.Suites[0])
	}
	if doc.Suites[1].Tests != 1 || doc.Suites[1].Failures != 0 {
		t.Fatalf("unexpected round 2 suite: %+v", doc.Suites[1])
	}

	var failing *junitTestCase
	for i := range doc.Suites[0].Cases {
		if doc.Suites[0].Cases[i].Name == "tests" {
			failing = &doc.Suites[0].Cases[i]
		}
	}
	if failing == nil || failing.Failure == nil {
		t.Fatalf("expected the tests testcase to carry a <failure>, got %+v", doc.Suites[0].Cases)
	}
	if !strings.Contains(failing.Failure.Message, "exited with status 1") {
		t.Fatalf("unexpected failure message: %q", failing.Failure.Message)
	}
	if !strings.Contains(failing.Failure.Body, "boom bad assertion") {
		t.Fatalf("expected the gate output in the failure body, got %q", failing.Failure.Body)
	}
	if !strings.Contains(failing.SystemOut, "$ npm test") {
		t.Fatalf("expected the command in system-out, got %q", failing.SystemOut)
	}
	if failing.Classname != "qakit.verify.tests" || failing.Time != "0.200" {
		t.Fatalf("unexpected testcase attributes: %+v", failing)
	}

	// A timeout is reported as a timeout failure, not as a plain exit code.
	timeout := res
	timeout.Gates = []GateRun{{Gate: "tests", Command: []string{"npm", "test"}, Round: 1, ExitCode: -1, TimedOut: true, DurationMs: 600000}}
	buf.Reset()
	if err := WriteJUnit(&buf, timeout); err != nil {
		t.Fatalf("WriteJUnit failed: %v", err)
	}
	if !strings.Contains(buf.String(), `type="timeout"`) || !strings.Contains(buf.String(), "timed out") {
		t.Fatalf("expected a timeout failure type, got:\n%s", buf.String())
	}
}

func TestWriteSARIFReport(t *testing.T) {
	res := verifyReportSample()

	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "1.2.3"); err != nil {
		t.Fatalf("WriteSARIF failed: %v", err)
	}
	if bytes.ContainsRune(buf.Bytes(), 0x1b) {
		t.Fatalf("report must strip ANSI codes:\n%s", buf.String())
	}

	var doc struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name    string `json:"name"`
					Version string `json:"version"`
					Rules   []struct {
						ID               string `json:"id"`
						ShortDescription struct {
							Text string `json:"text"`
						} `json:"shortDescription"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Invocations []struct {
				ExecutionSuccessful bool           `json:"executionSuccessful"`
				Properties          map[string]any `json:"properties"`
			} `json:"invocations"`
			Results []struct {
				RuleID     string         `json:"ruleId"`
				Level      string         `json:"level"`
				Message    map[string]any `json:"message"`
				Properties map[string]any `json:"properties"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, buf.String())
	}
	if doc.Version != "2.1.0" || !strings.Contains(doc.Schema, "sarif-2.1.0") {
		t.Fatalf("unexpected SARIF header: %+v", doc)
	}
	if len(doc.Runs) != 1 {
		t.Fatalf("expected exactly one run, got %d", len(doc.Runs))
	}
	run := doc.Runs[0]
	if run.Tool.Driver.Name != "qakit verify" || run.Tool.Driver.Version != "1.2.3" {
		t.Fatalf("unexpected driver: %+v", run.Tool.Driver)
	}
	if len(run.Tool.Driver.Rules) != 2 || run.Tool.Driver.Rules[0].ID != "lint" || run.Tool.Driver.Rules[1].ID != "tests" {
		t.Fatalf("expected one rule per configured gate, got %+v", run.Tool.Driver.Rules)
	}
	if run.Tool.Driver.Rules[1].ShortDescription.Text != "$ npm test" {
		t.Fatalf("expected the rule to document its command, got %+v", run.Tool.Driver.Rules[1])
	}
	if len(run.Invocations) != 1 || run.Invocations[0].ExecutionSuccessful {
		t.Fatalf("expected a failed invocation, got %+v", run.Invocations)
	}
	if run.Invocations[0].Properties["aborted"] != false || run.Invocations[0].Properties["preset"] != "api-only" {
		t.Fatalf("unexpected invocation properties: %+v", run.Invocations[0].Properties)
	}
	if len(run.Results) != 1 {
		t.Fatalf("expected exactly one finding for the failing run, got %+v", run.Results)
	}
	result := run.Results[0]
	if result.RuleID != "tests" || result.Level != "error" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Properties["round"] != float64(1) || result.Properties["exitCode"] != float64(1) {
		t.Fatalf("expected round/exitCode properties, got %+v", result.Properties)
	}
	if out, _ := result.Properties["output"].(string); !strings.Contains(out, "boom") {
		t.Fatalf("expected the gate output in the finding, got %+v", result.Properties)
	}

	// A green run has no findings but stays a valid SARIF document.
	green := verifyReportSample()
	green.Passed = true
	green.Failed = 0
	for i := range green.Gates {
		green.Gates[i].ExitCode = 0
		green.Gates[i].Output = ""
	}
	buf.Reset()
	if err := WriteSARIF(&buf, green, "1.2.3"); err != nil {
		t.Fatalf("WriteSARIF failed: %v", err)
	}
	var greenDoc struct {
		Runs []struct {
			Invocations []struct {
				ExecutionSuccessful bool `json:"executionSuccessful"`
			} `json:"invocations"`
			Results []any `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &greenDoc); err != nil {
		t.Fatalf("green report is not valid JSON: %v", err)
	}
	if len(greenDoc.Runs) != 1 || len(greenDoc.Runs[0].Results) != 0 || !greenDoc.Runs[0].Invocations[0].ExecutionSuccessful {
		t.Fatalf("expected a successful invocation with no findings, got %s", buf.String())
	}
}
