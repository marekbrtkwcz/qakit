package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// An older binary must refuse to sync a repository whose .qakit.json was
// written by a newer qakit, instead of reporting files as "outdated" and
// downgrading them. --force overrides; status only warns.
func TestSyncRefusesDowngrade(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Simulate a manifest written by a newer qakit.
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.QakitVersion = "99.0.0"
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	if _, err := engine.Sync(engine.SyncOptions{Dir: dir, QakitVersion: "0.4.3"}); err == nil {
		t.Fatal("expected sync to refuse downgrade, got nil error")
	} else if !strings.Contains(err.Error(), "refusing to downgrade") {
		t.Fatalf("expected downgrade error, got: %v", err)
	}

	// Status stays read-only and only warns.
	st, err := engine.Status(engine.StatusOptions{Dir: dir, QakitVersion: "0.4.3"})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	found := false
	for _, w := range st.Warnings {
		if strings.Contains(w, "newer than this binary") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected newer-manifest warning in status, got %+v", st.Warnings)
	}

	// --force overrides the guard.
	if _, err := engine.Sync(engine.SyncOptions{Dir: dir, QakitVersion: "0.4.3", Force: true}); err != nil {
		t.Fatalf("Sync --force should override downgrade guard: %v", err)
	}

	// Init gets the same guard.
	m.QakitVersion = "99.0.0"
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Adapters: nil, QakitVersion: "0.4.3"}); err == nil {
		t.Fatal("expected init to refuse downgrade, got nil error")
	}
}

// The downgrade guard lives in reconcile, so add and remove are covered too:
// an older binary must not lower the recorded qakitVersion via add/remove.
func TestAddAndRemoveRefuseDowngrade(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}, Modules: []string{"mcp-config"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.QakitVersion = "9.0.0"
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	if _, err := engine.Add(engine.AddOptions{Dir: dir, Modules: []string{"ci-pipeline"}, QakitVersion: "0.4.8"}); err == nil {
		t.Fatal("expected add to refuse downgrade, got nil error")
	} else if !strings.Contains(err.Error(), "refusing to downgrade") {
		t.Fatalf("expected downgrade error from add, got: %v", err)
	}
	if _, err := engine.Remove(engine.RemoveOptions{Dir: dir, Modules: []string{"mcp-config"}, QakitVersion: "0.4.8"}); err == nil {
		t.Fatal("expected remove to refuse downgrade, got nil error")
	} else if !strings.Contains(err.Error(), "refusing to downgrade") {
		t.Fatalf("expected downgrade error from remove, got: %v", err)
	}

	// The manifest must still record the newer version — nothing was downgraded.
	after, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest after refused ops: %v", err)
	}
	if after.QakitVersion != "9.0.0" {
		t.Fatalf("manifest qakitVersion was downgraded to %q", after.QakitVersion)
	}

	// --force overrides, matching init/sync.
	if _, err := engine.Add(engine.AddOptions{Dir: dir, Modules: []string{"ci-pipeline"}, QakitVersion: "0.4.8", Force: true}); err != nil {
		t.Fatalf("Add --force should override downgrade guard: %v", err)
	}
}

// A pre-existing starter file (e.g. package.json) must never be overwritten
// silently: init warns that dependencies/scripts must be merged manually.
func TestInitWarnsAboutExistingStarterFiles(t *testing.T) {
	dir := t.TempDir()
	existing := []byte("{\n  \"name\": \"my-existing-project\",\n  \"dependencies\": {}\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "package.json"), existing, 0o644); err != nil {
		t.Fatalf("seed package.json: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "api-only", Adapters: []string{"agy"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "package.json")); string(got) != string(existing) {
		t.Fatal("existing package.json must never be overwritten")
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "package.json") && strings.Contains(w, "left untouched") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected existing-starter warning mentioning package.json, got %+v", res.Warnings)
	}
}
