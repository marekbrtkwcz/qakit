package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// quarantineNow keeps day arithmetic deterministic: entries are compared against
// the UTC date, so a fixed instant pins every "days left" assertion.
var quarantineNow = time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)

// newQuarantineRepo creates a repository whose preset configures gateNames.
func newQuarantineRepo(t *testing.T, gateNames ...string) string {
	t.Helper()
	dir := t.TempDir()
	gates := make([]manifest.VerifyGate, 0, len(gateNames))
	for _, name := range gateNames {
		gates = append(gates, manifest.VerifyGate{Name: name, Command: []string{"go", "version"}})
	}
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"claude"},
		Verify:        &manifest.VerifyConfig{Gates: gates},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return dir
}

func quarantinePath(dir string) string {
	return filepath.Join(dir, verify.QuarantineFileName)
}

func TestQuarantineAddListRemoveRoundTrip(t *testing.T) {
	dir := newQuarantineRepo(t, "tests", "lint")

	listed, err := engine.QuarantineList(engine.QuarantineListOptions{Dir: dir, Now: quarantineNow})
	if err != nil {
		t.Fatalf("list on a repository without a file: %v", err)
	}
	if len(listed.Entries) != 0 || listed.Path != "" || listed.MaxDays != verify.MaxQuarantineDays {
		t.Fatalf("unexpected empty list result: %+v", listed)
	}

	added, err := engine.QuarantineAdd(engine.QuarantineAddOptions{
		Dir:     dir,
		Gate:    "tests",
		Owner:   "@marek",
		Expires: "2026-12-24",
		Reason:  "known timeout on CI",
		Now:     quarantineNow,
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if !added.Changed || added.Path != verify.QuarantineFileName || len(added.Entries) != 1 {
		t.Fatalf("unexpected add result: %+v", added)
	}
	entry := added.Entries[0]
	if entry.Gate != "tests" || entry.DaysLeft != 10 || entry.Expired || entry.Owner != "@marek" {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	if len(added.Warnings) != 0 {
		t.Fatalf("a configured gate must not warn: %v", added.Warnings)
	}
	if _, statErr := os.Stat(quarantinePath(dir)); statErr != nil {
		t.Fatalf("%s must exist after add: %v", verify.QuarantineFileName, statErr)
	}

	listed, err = engine.QuarantineList(engine.QuarantineListOptions{Dir: dir, Now: quarantineNow})
	if err != nil {
		t.Fatalf("list after add: %v", err)
	}
	if len(listed.Entries) != 1 || listed.Entries[0].Reason != "known timeout on CI" {
		t.Fatalf("list must report the stored entry: %+v", listed.Entries)
	}

	removed, err := engine.QuarantineRemove(engine.QuarantineRemoveOptions{Dir: dir, Gate: "tests", Now: quarantineNow})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if !removed.Changed || !removed.FileRemoved || removed.Path != "" || len(removed.Entries) != 0 {
		t.Fatalf("removing the last entry must delete the file: %+v", removed)
	}
	if _, statErr := os.Stat(quarantinePath(dir)); !os.IsNotExist(statErr) {
		t.Fatalf("%s must be gone after removing the last entry, stat err: %v", verify.QuarantineFileName, statErr)
	}
}

func TestQuarantineAddValidation(t *testing.T) {
	cases := []struct {
		name    string
		opts    engine.QuarantineAddOptions
		wantErr string
	}{
		{"missing gate", engine.QuarantineAddOptions{Owner: "@a", Expires: "2026-12-20", Reason: "x"}, "--gate is required"},
		{"missing owner", engine.QuarantineAddOptions{Gate: "tests", Expires: "2026-12-20", Reason: "x"}, "--owner is required"},
		{"missing reason", engine.QuarantineAddOptions{Gate: "tests", Owner: "@a", Expires: "2026-12-20"}, "--reason is required"},
		{"missing expires", engine.QuarantineAddOptions{Gate: "tests", Owner: "@a", Reason: "x"}, "--expires is required"},
		{"malformed expires", engine.QuarantineAddOptions{Gate: "tests", Owner: "@a", Expires: "24.12.2026", Reason: "x"}, "must be a YYYY-MM-DD"},
		{"past expires", engine.QuarantineAddOptions{Gate: "tests", Owner: "@a", Expires: "2026-12-01", Reason: "x"}, "already in the past"},
		{"beyond the horizon", engine.QuarantineAddOptions{Gate: "tests", Owner: "@a", Expires: "2027-03-01", Reason: "x"}, "more than 30 days ahead"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := newQuarantineRepo(t, "tests")
			opts := c.opts
			opts.Dir = dir
			opts.Now = quarantineNow
			_, err := engine.QuarantineAdd(opts)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("expected an error containing %q, got %v", c.wantErr, err)
			}
			if _, statErr := os.Stat(quarantinePath(dir)); !os.IsNotExist(statErr) {
				t.Fatalf("a rejected entry must not create %s", verify.QuarantineFileName)
			}
		})
	}
}

func TestQuarantineAddRejectsDuplicatesAndWarnsAboutUnknownGates(t *testing.T) {
	dir := newQuarantineRepo(t, "tests")

	first := engine.QuarantineAddOptions{Dir: dir, Gate: "tests", Owner: "@a", Expires: "2026-12-20", Reason: "x", Now: quarantineNow}
	if _, err := engine.QuarantineAdd(first); err != nil {
		t.Fatalf("first add: %v", err)
	}
	second := first
	second.Expires = "2026-12-22"
	if _, err := engine.QuarantineAdd(second); err == nil || !strings.Contains(err.Error(), "already quarantined") {
		t.Fatalf("expected a duplicate-entry error, got %v", err)
	}

	typo := engine.QuarantineAddOptions{Dir: dir, Gate: "tsets", Owner: "@a", Expires: "2026-12-20", Reason: "x", Now: quarantineNow}
	res, err := engine.QuarantineAdd(typo)
	if err != nil {
		t.Fatalf("unknown gate must warn, not fail: %v", err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "tsets") || !strings.Contains(res.Warnings[0], "tests") {
		t.Fatalf("expected a warning naming the typo and the configured gates, got %v", res.Warnings)
	}
}

func TestQuarantinePruneDropsOnlyExpiredEntries(t *testing.T) {
	dir := newQuarantineRepo(t, "tests", "vet")
	// Loaded files are not horizon-checked, so an already expired entry can be
	// seeded directly, the way an old quarantine drifts over time.
	seeded := `{
  "schemaVersion": 1,
  "entries": [
    {"gate": "vet", "owner": "@a", "expires": "2020-01-01", "reason": "old"},
    {"gate": "tests", "owner": "@a", "expires": "2026-12-20", "reason": "active"}
  ]
}
`
	if err := os.WriteFile(quarantinePath(dir), []byte(seeded), 0o644); err != nil {
		t.Fatalf("seed quarantine: %v", err)
	}

	res, err := engine.QuarantinePrune(engine.QuarantinePruneOptions{Dir: dir, Now: quarantineNow})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if !res.Changed || len(res.Dropped) != 1 || res.Dropped[0] != "vet" {
		t.Fatalf("expected only the expired entry to be dropped: %+v", res)
	}
	if len(res.Entries) != 1 || res.Entries[0].Gate != "tests" || res.Entries[0].Expired {
		t.Fatalf("the active entry must survive: %+v", res.Entries)
	}

	again, err := engine.QuarantinePrune(engine.QuarantinePruneOptions{Dir: dir, Now: quarantineNow})
	if err != nil {
		t.Fatalf("second prune: %v", err)
	}
	if again.Changed || len(again.Dropped) != 0 {
		t.Fatalf("a second prune must be a no-op: %+v", again)
	}
}

func TestQuarantinePruneDeletesTheFileWhenEverythingExpired(t *testing.T) {
	dir := newQuarantineRepo(t, "vet")
	seeded := `{"schemaVersion": 1, "entries": [{"gate": "vet", "owner": "@a", "expires": "2020-01-01", "reason": "old"}]}`
	if err := os.WriteFile(quarantinePath(dir), []byte(seeded), 0o644); err != nil {
		t.Fatalf("seed quarantine: %v", err)
	}

	res, err := engine.QuarantinePrune(engine.QuarantinePruneOptions{Dir: dir, Now: quarantineNow})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if !res.FileRemoved || len(res.Entries) != 0 {
		t.Fatalf("pruning every entry must delete the file: %+v", res)
	}
	if _, statErr := os.Stat(quarantinePath(dir)); !os.IsNotExist(statErr) {
		t.Fatalf("%s must be gone, stat err: %v", verify.QuarantineFileName, statErr)
	}
}

func TestQuarantineRemoveUnknownGateReportsCurrentEntries(t *testing.T) {
	dir := newQuarantineRepo(t, "tests")
	if _, err := engine.QuarantineAdd(engine.QuarantineAddOptions{Dir: dir, Gate: "tests", Owner: "@a", Expires: "2026-12-20", Reason: "x", Now: quarantineNow}); err != nil {
		t.Fatalf("add: %v", err)
	}

	_, err := engine.QuarantineRemove(engine.QuarantineRemoveOptions{Dir: dir, Gate: "lint", Now: quarantineNow})
	if err == nil || !strings.Contains(err.Error(), "tests") {
		t.Fatalf("expected an error listing the current entries, got %v", err)
	}

	empty := newQuarantineRepo(t, "tests")
	_, err = engine.QuarantineRemove(engine.QuarantineRemoveOptions{Dir: empty, Gate: "tests", Now: quarantineNow})
	if err == nil || !strings.Contains(err.Error(), verify.QuarantineFileName) {
		t.Fatalf("expected an error naming the missing file, got %v", err)
	}
}
