package verify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestSaveQuarantineRoundTripsAndValidates(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, QuarantineFileName)

	if err := SaveQuarantine(dir, QuarantineFile{Entries: []QuarantineEntry{
		{Gate: "tests", Owner: "@marek", Expires: "2026-12-20", Reason: "known timeout"},
	}}, now); err != nil {
		t.Fatalf("SaveQuarantine: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if !strings.HasSuffix(string(raw), "}\n") {
		t.Errorf("the written file must end with a newline:\n%s", raw)
	}
	if !strings.Contains(string(raw), `"schemaVersion": 1`) {
		t.Errorf("SaveQuarantine must fill the schema version:\n%s", raw)
	}

	loaded, err := LoadQuarantine(dir)
	if err != nil {
		t.Fatalf("LoadQuarantine after save: %v", err)
	}
	if len(loaded.Entries) != 1 || loaded.Entries[0].Gate != "tests" {
		t.Fatalf("round trip lost the entry: %+v", loaded)
	}

	// Structural validation: an owner-less entry is rejected and nothing is written.
	badPath := filepath.Join(t.TempDir(), QuarantineFileName)
	if err := SaveQuarantine(filepath.Dir(badPath), QuarantineFile{Entries: []QuarantineEntry{
		{Gate: "tests", Expires: "2026-12-20", Reason: "x"},
	}}, now); err == nil || !strings.Contains(err.Error(), "owner is required") {
		t.Fatalf("expected an owner-required error, got %v", err)
	}
	if _, statErr := os.Stat(badPath); !os.IsNotExist(statErr) {
		t.Fatalf("a rejected entry must not create a file, stat err: %v", statErr)
	}

	// Horizon validation: more than MaxQuarantineDays ahead is refused on write.
	if err := SaveQuarantine(dir, QuarantineFile{Entries: []QuarantineEntry{
		{Gate: "tests", Owner: "@a", Expires: "2027-06-01", Reason: "x"},
	}}, now); err == nil || !strings.Contains(err.Error(), "more than 30 days ahead") {
		t.Fatalf("expected a horizon error, got %v", err)
	}
}

func TestValidateQuarantineRejectsBadDocuments(t *testing.T) {
	cases := []struct {
		name    string
		file    QuarantineFile
		wantErr string
	}{
		{"unsupported schema", QuarantineFile{SchemaVersion: 99}, "unsupported"},
		{"empty gate", QuarantineFile{SchemaVersion: 1, Entries: []QuarantineEntry{{Gate: " ", Owner: "@a", Expires: "2026-12-20", Reason: "x"}}}, "gate must not be empty"},
		{"duplicate gate", QuarantineFile{SchemaVersion: 1, Entries: []QuarantineEntry{
			{Gate: "tests", Owner: "@a", Expires: "2026-12-20", Reason: "x"},
			{Gate: "tests", Owner: "@b", Expires: "2026-12-21", Reason: "y"},
		}}, "duplicate"},
		{"empty reason", QuarantineFile{SchemaVersion: 1, Entries: []QuarantineEntry{{Gate: "tests", Owner: "@a", Expires: "2026-12-20", Reason: "  "}}}, "reason is required"},
		{"bad date", QuarantineFile{SchemaVersion: 1, Entries: []QuarantineEntry{{Gate: "tests", Owner: "@a", Expires: "2026-13-40", Reason: "x"}}}, "must be YYYY-MM-DD"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := ValidateQuarantine(c.file); err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("expected an error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}

func TestDeleteQuarantineIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := DeleteQuarantine(dir); err != nil {
		t.Fatalf("deleting a missing file must not fail: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, QuarantineFileName), []byte(`{"schemaVersion":1,"entries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := DeleteQuarantine(dir); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, QuarantineFileName)); !os.IsNotExist(err) {
		t.Fatalf("file must be gone after delete, stat err: %v", err)
	}
}

func TestConfiguredGateNamesListsResolvedGates(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.5.0",
		Preset:        "ai-overlay",
		Verify: &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "vet", Command: []string{"go", "vet", "./..."}},
			{Name: "tests", Command: []string{"go", "test", "./..."}},
		}},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	names, err := ConfiguredGateNames(dir)
	if err != nil {
		t.Fatalf("ConfiguredGateNames: %v", err)
	}
	if strings.Join(names, ",") != "vet,tests" {
		t.Fatalf("ConfiguredGateNames = %v, want [vet tests]", names)
	}

	if _, err := ConfiguredGateNames(t.TempDir()); err == nil {
		t.Fatal("a directory without a manifest must fail")
	}
}
