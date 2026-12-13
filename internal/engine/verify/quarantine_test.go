package verify

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestVerifyQuarantineActiveAllowsFailureAndExpiredBlocks(t *testing.T) {
	dir := t.TempDir()
	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Preset:        "ai-overlay",
		Verify: &manifest.VerifyConfig{
			Gates: []manifest.VerifyGate{
				{Name: "flaky-e2e", Command: []string{os.Args[0], "-test.run=TestVerifyHelperProcess"}, Env: []string{"QAKIT_VERIFY_HELPER_RUN=1", "QAKIT_VERIFY_HELPER=fail"}},
			},
		},
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("manifest.Save: %v", err)
	}

	q := `{"schemaVersion":1,"entries":[{"gate":"flaky-e2e","owner":"@alice","expires":"2026-06-30","reason":"investigating #99"}]}`
	if err := os.WriteFile(filepath.Join(dir, QuarantineFileName), []byte(q), 0o644); err != nil {
		t.Fatalf("write quarantine: %v", err)
	}

	// Active quarantine: gate still runs, failure is recorded as Quarantined, build stays green.
	res, err := Run(Options{Dir: dir, Rounds: 1, Now: time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run active quarantine: %v", err)
	}
	if !res.Passed || res.Failed != 0 || len(res.QuarantinedGates) != 1 || res.QuarantinedGates[0] != "flaky-e2e" {
		t.Fatalf("expected active quarantine to pass non-blocking, got %+v", res)
	}
	if len(res.Gates) != 1 || !res.Gates[0].Quarantined {
		t.Fatalf("expected gate run marked Quarantined=true, got %+v", res.Gates)
	}

	// Expired quarantine: build MUST fail with ExpiredQuarantine reported.
	expRes, err := Run(Options{Dir: dir, Rounds: 1, Now: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run expired quarantine: %v", err)
	}
	if expRes.Passed || len(expRes.ExpiredQuarantine) != 1 || expRes.ExpiredQuarantine[0] != "flaky-e2e" {
		t.Fatalf("expected expired quarantine to fail build, got %+v", expRes)
	}
}
