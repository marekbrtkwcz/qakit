package verify

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWriteSARIFIncludesLocations(t *testing.T) {
	res := Result{
		Preset:          "ai-overlay",
		Rounds:          1,
		Passed:          false,
		Failed:          1,
		ConfiguredGates: []string{"tests"},
		Gates: []GateRun{{
			Gate:     "tests",
			Command:  []string{"go", "test", "./..."},
			Round:    1,
			ExitCode: 1,
			Output:   "FAIL",
		}},
	}
	var buf bytes.Buffer
	if err := WriteSARIF(&buf, res, "1.2.0"); err != nil {
		t.Fatalf("WriteSARIF: %v", err)
	}
	var parsed struct {
		Runs []struct {
			Results []struct {
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal SARIF: %v", err)
	}
	if len(parsed.Runs) != 1 || len(parsed.Runs[0].Results) != 1 {
		t.Fatalf("unexpected SARIF runs/results: %+v", parsed)
	}
	locs := parsed.Runs[0].Results[0].Locations
	if len(locs) == 0 || locs[0].PhysicalLocation.ArtifactLocation.URI == "" {
		t.Fatalf("expected non-empty SARIF location URI for GitHub Code Scanning, got %+v", locs)
	}
}

func TestCancelledResultReportsZeroRoundsBeforeFirstGate(t *testing.T) {
	got := cancelledResult(Result{Passed: true}, 1)
	if got.Rounds != 0 || got.Passed || !got.Cancelled {
		t.Fatalf("unexpected cancelledResult before any gate: %+v", got)
	}
}

func TestStripANSIStripsOSCAndCSI(t *testing.T) {
	got := stripANSI("\x1b]8;;https://example.com\x07click\x1b]8;;\x07 \x1b[31mred\x1b[0m")
	if got != "click red" {
		t.Fatalf("stripANSI = %q, want %q", got, "click red")
	}
}
