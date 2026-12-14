package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Sync must carry over hand-edited manifest policy: the workspaces globs
// (documented as "preserved by sync") and the monorepo "extends" link.
// reconcile used to rebuild the manifest field-by-field and silently drop
// both.
func TestSyncPreservesWorkspacesAndExtends(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)

	m, err := manifest.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	m.Extends = ".."
	if err := manifest.Save(ws, m); err != nil {
		t.Fatal(err)
	}
	rm, err := manifest.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	rm.Workspaces = []string{"api"}
	if err := manifest.Save(root, rm); err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Sync(engine.SyncOptions{Dir: ws}); err != nil {
		t.Fatalf("sync workspace: %v", err)
	}
	if _, err := engine.Sync(engine.SyncOptions{Dir: root}); err != nil {
		t.Fatalf("sync root: %v", err)
	}

	after, err := manifest.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	if after.Extends != ".." {
		t.Errorf("sync dropped extends: %q", after.Extends)
	}
	ra, err := manifest.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ra.Workspaces) != 1 || ra.Workspaces[0] != "api" {
		t.Errorf("sync dropped workspaces: %v", ra.Workspaces)
	}
}
