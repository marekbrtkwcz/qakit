package verify

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func writeQuarantine(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, QuarantineFileName), []byte(body), 0o644); err != nil {
		t.Fatalf("write quarantine: %v", err)
	}
}

func TestVerifyQuarantineRejectsHorizonBeyondMax(t *testing.T) {
	dir := t.TempDir()
	saveGates(t, dir, noopGate("unit"))
	writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[{"gate":"unit","owner":"@a","expires":"2099-12-31","reason":"mute"}]}`)

	_, err := Run(Options{Dir: dir, Rounds: 1, Now: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)})
	if err == nil || !strings.Contains(err.Error(), "more than 30 days ahead") {
		t.Fatalf("expected horizon error, got %v", err)
	}

	// Exactly MaxQuarantineDays ahead is still accepted.
	writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[{"gate":"unit","owner":"@a","expires":"2027-01-12","reason":"flaky #1"}]}`)
	if _, err := Run(Options{Dir: dir, Rounds: 1, Now: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatalf("expires at the horizon must be accepted: %v", err)
	}
}

func TestVerifyRequireCommittedQuarantine(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	entry := `{"gate":"unit","owner":"@a","expires":"2026-12-20","reason":"flaky #1"}`
	other := `{"gate":"lint","owner":"@a","expires":"2026-12-20","reason":"flaky #2"}`

	t.Run("uncommitted quarantine is refused over MCP but allowed in the CLI", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir, noopGate("unit"))
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "gates")
		writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[`+entry+`]}`)

		_, err := Run(Options{Dir: dir, Rounds: 1, Now: now, RequireCommittedGates: true})
		if !errors.Is(err, ErrUncommittedQuarantine) {
			t.Fatalf("expected ErrUncommittedQuarantine, got %v", err)
		}
		if _, err := Run(Options{Dir: dir, Rounds: 1, Now: now}); err != nil {
			t.Fatalf("CLI path must not require a committed quarantine: %v", err)
		}
	})

	t.Run("committed quarantine runs, and removing entries stays allowed", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir, noopGate("unit"))
		writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[`+entry+`,`+other+`]}`)
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "quarantine")

		if _, err := Run(Options{Dir: dir, Rounds: 1, Now: now, RequireCommittedGates: true}); err != nil {
			t.Fatalf("committed quarantine should run: %v", err)
		}
		writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[`+entry+`]}`)
		if _, err := Run(Options{Dir: dir, Rounds: 1, Now: now, RequireCommittedGates: true}); err != nil {
			t.Fatalf("a subset of committed entries should run: %v", err)
		}
	})

	t.Run("edited committed entry is refused", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir, noopGate("unit"))
		writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[`+entry+`]}`)
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "quarantine")
		writeQuarantine(t, dir, `{"schemaVersion":1,"entries":[{"gate":"unit","owner":"@a","expires":"2027-01-10","reason":"flaky #1"}]}`)

		_, err := Run(Options{Dir: dir, Rounds: 1, Now: now, RequireCommittedGates: true})
		if !errors.Is(err, ErrUncommittedQuarantine) {
			t.Fatalf("expected ErrUncommittedQuarantine for an extended expiry, got %v", err)
		}
	})
}
