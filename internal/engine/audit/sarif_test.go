package audit

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestWriteSARIFFindingsAndWaivers(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "tests/a.spec.ts", `test.skip("unwaived", () => {});
// qakit-waiver: owner=@alice expires=2026-12-31 reason="upstream #12"
it.skip("waived", () => {});
`)
	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "1.2.3"); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name    string                `json:"name"`
					Version string                `json:"version"`
					Rules   []struct{ ID string } `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI       string `json:"uri"`
							URIBaseID string `json:"uriBaseId"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				Suppressions []struct {
					Kind          string `json:"kind"`
					Justification string `json:"justification"`
				} `json:"suppressions"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
		t.Fatalf("SARIF is not valid JSON: %v\n%s", err, buf.String())
	}
	if log.Version != "2.1.0" || len(log.Runs) != 1 {
		t.Fatalf("unexpected SARIF envelope:\n%s", buf.String())
	}
	run := log.Runs[0]
	if run.Tool.Driver.Name != "qakit audit" || run.Tool.Driver.Version != "1.2.3" || len(run.Tool.Driver.Rules) != len(allSARIFRules) {
		t.Fatalf("unexpected driver: %+v", run.Tool.Driver)
	}
	if len(run.Results) != 2 {
		t.Fatalf("expected 1 finding + 1 waiver result, got %d:\n%s", len(run.Results), buf.String())
	}

	finding, waived := run.Results[0], run.Results[1]
	loc := finding.Locations[0].PhysicalLocation
	if finding.RuleID != "skip-test" || finding.Level != "error" || len(finding.Suppressions) != 0 ||
		loc.ArtifactLocation.URI != "tests/a.spec.ts" || loc.ArtifactLocation.URIBaseID != "%SRCROOT%" || loc.Region.StartLine != 1 {
		t.Fatalf("unexpected finding result: %+v", finding)
	}
	if waived.Level != "note" || len(waived.Suppressions) != 1 || waived.Suppressions[0].Kind != "inSource" ||
		waived.Suppressions[0].Justification != `owner=@alice expires=2026-12-31 reason="upstream #12"` ||
		waived.Locations[0].PhysicalLocation.Region.StartLine != 3 {
		t.Fatalf("unexpected waiver result: %+v", waived)
	}
}

// A clean audit is a valid SARIF log with zero results (the "no findings" state).
func TestWriteSARIFCleanAudit(t *testing.T) {
	res, err := Run(Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "dev"); err != nil {
		t.Fatal(err)
	}
	var log struct {
		Runs []struct {
			Results []json.RawMessage `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil || len(log.Runs) != 1 || log.Runs[0].Results == nil || len(log.Runs[0].Results) != 0 {
		t.Fatalf("expected an empty results array, got %s (err %v)", buf.String(), err)
	}
}

func TestWriteSARIFOptIns(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "tests/live.test.ts", `const live = process.env.LIVE_URL ?? "";
// qakit-optin: env=LIVE_URL reason="runs against a configured server"
describe.skipIf(live === "")("live", () => {});
`)
	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil || !res.Passed || res.OptedIn != 1 {
		t.Fatalf("Run: err=%v passed=%v optedIn=%d findings=%+v", err, res.Passed, res.OptedIn, res.Findings)
	}
	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "1.2.3"); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	var log struct {
		Runs []struct {
			Results []struct {
				Level        string `json:"level"`
				Suppressions []struct {
					Kind          string `json:"kind"`
					Justification string `json:"justification"`
				} `json:"suppressions"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
		t.Fatalf("SARIF is not valid JSON: %v", err)
	}
	results := log.Runs[0].Results
	if len(results) != 1 || results[0].Level != "note" || len(results[0].Suppressions) != 1 ||
		results[0].Suppressions[0].Justification != `opt-in env=LIVE_URL reason="runs against a configured server"` {
		t.Fatalf("unexpected opt-in SARIF result:\n%s", buf.String())
	}
}
