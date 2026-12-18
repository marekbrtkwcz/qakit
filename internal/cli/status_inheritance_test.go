package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// An extending workspace whose chain defines no gates and no excludes must
// say so instead of printing an empty "verify gates from ," line.
func TestStatusInheritanceLineNamesMissingSources(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{root, ws} {
		if _, err := engine.Init(engine.InitOptions{Dir: d, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
			t.Fatalf("Init %s: %v", d, err)
		}
	}
	m, err := manifest.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	m.Extends = ".."
	if err := manifest.Save(ws, m); err != nil {
		t.Fatal(err)
	}

	out, stderr, err := runCLI("status", "--dir", ws, "--plain")
	if err != nil {
		t.Fatalf("status: %v\nstdout: %s\nstderr: %s", err, out, stderr)
	}
	want := "Inheritance: extends=.. verify gates from (none), audit excludes from (none)"
	if !strings.Contains(out, want) {
		t.Fatalf("expected %q in output:\n%s", want, out)
	}
}
