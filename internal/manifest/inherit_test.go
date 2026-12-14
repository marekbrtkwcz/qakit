package manifest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func saveMinimal(t *testing.T, dir string, mut func(m *manifest.Manifest)) {
	t.Helper()
	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}
	if mut != nil {
		mut(&m)
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest in %s: %v", dir, err)
	}
}

func TestResolveInheritanceWorkspaceInheritsRootGatesAndExcludes(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	saveMinimal(t, root, func(m *manifest.Manifest) {
		m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "lint", Command: []string{"npm", "run", "lint"}},
		}}
		m.Audit = &manifest.AuditConfig{Exclude: []string{"generated/", "node_modules"}}
	})
	saveMinimal(t, ws, func(m *manifest.Manifest) {
		m.Extends = ".."
		m.Audit = &manifest.AuditConfig{Exclude: []string{"generated/", "local-fixtures"}}
	})

	inh, err := manifest.ResolveInheritance(ws)
	if err != nil {
		t.Fatalf("ResolveInheritance: %v", err)
	}
	if inh.VerifyFrom != root || inh.Verify == nil || len(inh.Verify.Gates) != 1 || inh.Verify.Gates[0].Name != "lint" {
		t.Fatalf("the workspace without own gates must inherit the root's, got %+v", inh)
	}
	// Excludes union: root's node_modules + the workspace's local-fixtures;
	// generated/ appears on both and must exist once.
	joined := strings.Join(inh.AuditExclude, ",")
	if !strings.Contains(joined, "node_modules") || !strings.Contains(joined, "local-fixtures") {
		t.Fatalf("the exclude union must merge root and workspace entries, got %v", inh.AuditExclude)
	}
	if strings.Count(joined, "generated") != 1 {
		t.Fatalf("duplicate excludes must be deduplicated, got %v", inh.AuditExclude)
	}
	if len(inh.Chain) != 2 || inh.Chain[0] != ws || inh.Chain[1] != root {
		t.Fatalf("the chain must list workspace then root, got %v", inh.Chain)
	}
}

func TestResolveInheritanceWorkspaceOverrideWins(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "util")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	saveMinimal(t, root, func(m *manifest.Manifest) {
		m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "root-gate", Command: []string{"true"}},
		}}
	})
	saveMinimal(t, ws, func(m *manifest.Manifest) {
		m.Extends = ".."
		m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "own-gate", Command: []string{"true"}},
		}}
	})

	inh, err := manifest.ResolveInheritance(ws)
	if err != nil {
		t.Fatalf("ResolveInheritance: %v", err)
	}
	if inh.VerifyFrom != ws || inh.Verify.Gates[0].Name != "own-gate" {
		t.Fatalf("the workspace's own gates must win over the root's, got %+v", inh)
	}
}

func TestResolveInheritanceRejectsNonAncestorAndBrokenChains(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	outside := t.TempDir()
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	saveMinimal(t, root, nil)

	// A link that escapes the ancestor chain is rejected: it could point at
	// an unrelated repository and merge gates nobody reviewed.
	saveMinimal(t, ws, func(m *manifest.Manifest) {
		m.Extends = filepath.Join("..", "..", filepath.Base(outside))
	})
	if _, err := manifest.ResolveInheritance(ws); err == nil || !strings.Contains(err.Error(), "strict ancestor") {
		t.Fatalf("a non-ancestor extends must fail loudly, got %v", err)
	}

	// A link at a directory without .qakit.json is rejected, never skipped.
	saveMinimal(t, ws, func(m *manifest.Manifest) { m.Extends = ".." + string(filepath.Separator) + "nope" })
	if _, err := manifest.ResolveInheritance(ws); err == nil {
		t.Fatal("a missing parent manifest must fail loudly")
	}
}

func TestResolveInheritanceWithoutExtendsReportsOwnConfig(t *testing.T) {
	dir := t.TempDir()
	saveMinimal(t, dir, func(m *manifest.Manifest) {
		m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "own", Command: []string{"true"}},
		}}
	})
	inh, err := manifest.ResolveInheritance(dir)
	if err != nil {
		t.Fatalf("ResolveInheritance: %v", err)
	}
	if inh.Extends != "" || inh.VerifyFrom != dir || inh.Verify.Gates[0].Name != "own" {
		t.Fatalf("a plain repository is its own source, got %+v", inh)
	}
}

// "extends" on a schemaVersion 1 manifest must be refused: an old binary
// would silently ignore the field and run zero gates.
func TestExtendsRequiresSchemaVersion2(t *testing.T) {
	dir := t.TempDir()
	m := manifest.Manifest{
		SchemaVersion: 1,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Extends:       "..",
		Files:         map[string]manifest.FileEntry{},
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := manifest.Load(dir); err == nil || !strings.Contains(err.Error(), "schemaVersion 2") {
		t.Fatalf("extends on schemaVersion 1 must be refused loudly, got %v", err)
	}
}

// TestResolveInheritanceRebasesAncestorExcludes pins where an ancestor's
// audit.exclude entries apply: relative to the directory whose manifest
// declares them. A root entry "docs/legacy" means <root>/docs/legacy, so it
// must not silently exclude <root>/api/docs/legacy in the workspace.
func TestResolveInheritanceRebasesAncestorExcludes(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	saveMinimal(t, root, func(m *manifest.Manifest) {
		m.Audit = &manifest.AuditConfig{Exclude: []string{"docs/legacy", "api/gen/", "node_modules"}}
	})
	saveMinimal(t, ws, func(m *manifest.Manifest) {
		m.Extends = ".."
		m.Audit = &manifest.AuditConfig{Exclude: []string{"fixtures"}}
	})

	inh, err := manifest.ResolveInheritance(ws)
	if err != nil {
		t.Fatalf("ResolveInheritance: %v", err)
	}
	got := strings.Join(inh.AuditExclude, ",")
	if got != "fixtures,gen,node_modules" {
		t.Fatalf("ancestor excludes must be rebased onto the workspace, got %v", inh.AuditExclude)
	}
	if len(inh.AuditFrom) != 3 || inh.AuditFrom[0] != ws || inh.AuditFrom[1] != root {
		t.Fatalf("provenance must follow the rebased entries, got %v", inh.AuditFrom)
	}
}

// TestResolveInheritanceRejectsChainsDeeperThanTheCap pins that a chain past
// maxExtendsDepth fails loudly: truncating it would silently drop the gates
// and excludes of the farthest ancestors.
func TestResolveInheritanceRejectsChainsDeeperThanTheCap(t *testing.T) {
	dir := t.TempDir()
	saveMinimal(t, dir, func(m *manifest.Manifest) {
		m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
			{Name: "far", Command: []string{"true"}},
		}}
	})
	for i := 0; i < 20; i++ {
		dir = filepath.Join(dir, "d")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		saveMinimal(t, dir, func(m *manifest.Manifest) { m.Extends = ".." })
	}

	_, err := manifest.ResolveInheritance(dir)
	if err == nil || !strings.Contains(err.Error(), "too deep") {
		t.Fatalf("a chain past the depth cap must be refused, got %v", err)
	}
}
