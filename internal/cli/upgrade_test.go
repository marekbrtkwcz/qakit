package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestUpgradeCheckOfflineStatuses(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.2.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("manifest.Save: %v", err)
	}

	prev := Version
	t.Cleanup(func() { Version = prev })

	// Newer binary -> sync-recommended + exit code 2 with --check.
	Version = "1.3.0"
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"upgrade", "--check", "--dir", dir, "--json"})
	err := cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != ExitCodeDrift {
		t.Fatalf("expected ExitCodeDrift (2), got %v", err)
	}
	var payload UpgradeCheckResult
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal upgrade json: %v", err)
	}
	if payload.Status != UpgradeStatusSyncRecommended || !payload.ActionNeeded {
		t.Fatalf("expected sync-recommended, got %+v", payload)
	}

	// Same version -> up-to-date + exit 0.
	Version = "1.2.0"
	cmd2 := NewRootCmd()
	out.Reset()
	cmd2.SetOut(&out)
	cmd2.SetErr(&bytes.Buffer{})
	cmd2.SetArgs([]string{"upgrade", "--check", "--dir", dir, "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("expected exit 0 for up-to-date, got %v", err)
	}

	// Doctor warning for newer binary vs manifest.
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("manifest.Load: %v", err)
	}
	warnings := doctor.RepoWarningsWithVersion(dir, &m, "1.3.0")
	foundSyncWarning := false
	for _, w := range warnings {
		if strings.Contains(w, "qakit sync") {
			foundSyncWarning = true
		}
	}
	if !foundSyncWarning {
		t.Fatalf("expected doctor sync warning, got %v", warnings)
	}
}
