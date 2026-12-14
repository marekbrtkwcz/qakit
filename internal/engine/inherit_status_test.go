package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// A workspace that opts into "extends" must surface the provenance report in
// `qakit status --json`: which directory's verify block is effective and
// which directories contribute audit excludes.
func TestStatusReportsInheritanceProvenance(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)

	m, err := manifest.Load(ws)
	if err != nil {
		t.Fatalf("load workspace manifest: %v", err)
	}
	m.Extends = ".."
	if err := manifest.Save(ws, m); err != nil {
		t.Fatalf("save workspace manifest: %v", err)
	}

	res, err := engine.Status(engine.StatusOptions{Dir: ws})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if res.Inheritance == nil {
		t.Fatalf("an extending workspace must report its provenance, got %+v", res)
	}
	if res.Inheritance.Extends != ".." || res.Inheritance.VerifyFrom != "" || res.Inheritance.Verify != nil {
		t.Fatalf("ai-overlay ships no gates anywhere, so verifyFrom stays empty (nothing inherited), got %+v", res.Inheritance)
	}
	if len(res.Inheritance.Chain) != 2 || res.Inheritance.Chain[1] != root {
		t.Fatalf("the chain must reach the root, got %+v", res.Inheritance)
	}
}
