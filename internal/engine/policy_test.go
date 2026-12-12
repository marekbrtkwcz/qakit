package engine_test

import (
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// overlayRequireSigned is hand-edited repository policy: sync must carry it
// over instead of dropping it when it rewrites .qakit.json.
func TestSyncPreservesOverlayRequireSigned(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}, QakitVersion: "test"}); err != nil {
		t.Fatalf("init: %v", err)
	}
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.OverlayRequireSigned = true
	if err := manifest.Save(dir, m); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Sync(engine.SyncOptions{Dir: dir, QakitVersion: "test"}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	m, err = manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !m.OverlayRequireSigned {
		t.Fatalf("sync dropped overlayRequireSigned from %s", manifest.FileName)
	}
}
