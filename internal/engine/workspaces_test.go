package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// initRepo initializes a minimal qakit repository at dir.
func initRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init(%s) failed: %v", dir, err)
	}
}

// setWorkspaces rewrites the root manifest with the given workspaces globs.
func setWorkspaces(t *testing.T, root string, patterns []string) {
	t.Helper()
	m, err := manifest.Load(root)
	if err != nil {
		t.Fatalf("load root manifest: %v", err)
	}
	m.Workspaces = patterns
	if err := manifest.Save(root, m); err != nil {
		t.Fatalf("save root manifest: %v", err)
	}
}

func TestResolveWorkspacesGlobs(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	svc := filepath.Join(root, "services", "api")
	pkg := filepath.Join(root, "packages", "util")
	other := filepath.Join(root, "other")
	for _, d := range []string{svc, pkg, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	initRepo(t, svc)
	initRepo(t, pkg)
	// "other" has no .qakit.json and must be ignored.

	setWorkspaces(t, root, []string{"services/*", "packages/*"})

	dirs, err := engine.ResolveWorkspaces(root, []string{"services/*", "packages/*"})
	if err != nil {
		t.Fatalf("ResolveWorkspaces: %v", err)
	}
	if len(dirs) != 3 { // root + api + util
		t.Fatalf("expected 3 workspaces (root+2), got %d: %v", len(dirs), dirs)
	}
	if dirs[0] != mustAbs(t, root) {
		t.Fatalf("root must be first workspace, got %v", dirs)
	}
}

func TestResolveWorkspacesAutoDiscovery(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "packages", "core")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	// node_modules subtree must never be discovered.
	nm := filepath.Join(root, "node_modules", "evil")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, nm)

	dirs, err := engine.ResolveWorkspaces(root, nil)
	if err != nil {
		t.Fatalf("ResolveWorkspaces auto: %v", err)
	}
	if len(dirs) != 2 {
		t.Fatalf("expected root+core (node_modules skipped), got %v", dirs)
	}
}

func TestResolveWorkspacesRejectsEscape(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	if _, err := engine.ResolveWorkspaces(root, []string{"../outside"}); err == nil {
		t.Fatal("expected error for ../ pattern")
	}
	if _, err := engine.ResolveWorkspaces(root, []string{"/abs"}); err == nil {
		t.Fatal("expected error for absolute pattern")
	}
}

func TestResolveWorkspacesSkipsSymlink(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	outside := t.TempDir()
	initRepo(t, outside)
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skip("symlinks not supported")
	}
	setWorkspaces(t, root, []string{"*"})
	dirs, err := engine.ResolveWorkspaces(root, []string{"*"})
	if err != nil {
		t.Fatalf("ResolveWorkspaces: %v", err)
	}
	for _, d := range dirs {
		if d == filepath.Join(root, "linked") {
			t.Fatalf("symlinked workspace must not be resolved: %v", dirs)
		}
	}
}

func TestStatusRecursiveAggregatesWorkspaces(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"services/*"})

	// Introduce drift in the workspace only.
	refactorRel := ".claude/agents/qa-refactor.md"
	if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(refactorRel)), []byte("# local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := engine.StatusRecursive(engine.StatusOptions{Dir: root})
	if err != nil {
		t.Fatalf("StatusRecursive: %v", err)
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(res.Workspaces))
	}
	if !res.HasDrift() {
		t.Fatal("expected drift in workspace to be aggregated")
	}
	rootWS := res.Workspaces[0]
	if rootWS.Dir != mustAbs(t, root) || rootWS.Status.HasDrift() {
		t.Fatalf("root workspace should be clean, got drift=%v err=%s", rootWS.Status.HasDrift(), rootWS.Err)
	}
	wsRes := res.Workspaces[1]
	if wsRes.Err != "" || wsRes.Status.Modified != 1 {
		t.Fatalf("workspace should have 1 modified, got err=%s modified=%d", wsRes.Err, wsRes.Status.Modified)
	}
}

func TestAuditRecursiveAggregatesFindings(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "pkg")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"pkg"})

	// Silent skip in the workspace only.
	if err := os.WriteFile(filepath.Join(ws, "a_test.go"), []byte("func TestA(t *testing.T) { t.Skip(\"later\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := engine.AuditRecursive(engine.AuditOptions{Dir: root})
	if err != nil {
		t.Fatalf("AuditRecursive: %v", err)
	}
	if res.Passed() {
		t.Fatal("expected recursive audit to fail on workspace finding")
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(res.Workspaces))
	}
}

func TestVerifyRecursiveRunsGatesPerWorkspace(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "pkg")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"pkg"})

	// Custom gates via the manifest exercise the production gate-resolution path.
	setVerifyGate(t, root)
	setVerifyGate(t, ws)

	res, err := engine.VerifyRecursive(engine.VerifyOptions{
		Dir:    root,
		Rounds: 1,
	})
	if err != nil {
		t.Fatalf("VerifyRecursive: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("expected all workspaces to pass, got %+v", res)
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(res.Workspaces))
	}
	for _, w := range res.Workspaces {
		if w.Err != "" || len(w.Verify.Gates) == 0 {
			t.Fatalf("workspace %s missing gate runs: err=%s gates=%d", w.Dir, w.Err, len(w.Verify.Gates))
		}
	}
}

func TestRecursiveRootOnlyReturnsRoot(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root) // root only, no sub-repos, no globs: root itself is the only workspace
	res, err := engine.StatusRecursive(engine.StatusOptions{Dir: root})
	if err != nil {
		t.Fatalf("StatusRecursive: %v", err)
	}
	if len(res.Workspaces) != 1 || res.Workspaces[0].Dir != mustAbs(t, root) {
		t.Fatalf("expected exactly the root workspace, got %+v", res.Workspaces)
	}
	if res.HasDrift() {
		t.Fatal("freshly initialized root must have no drift")
	}
}

// setVerifyGate adds a trivially passing custom gate to the manifest at dir.
func setVerifyGate(t *testing.T, dir string) {
	t.Helper()
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{{Name: "true-gate", Command: []string{"true"}}}}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
}

func TestCheckRecursiveAggregatesStages(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "pkg")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"pkg"})
	setVerifyGate(t, root)
	setVerifyGate(t, ws)

	// Drift in the workspace must fail the recursive check via the status stage.
	refactorRel := ".claude/agents/qa-refactor.md"
	if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(refactorRel)), []byte("# local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := engine.CheckRecursive(engine.CheckOptions{
		Dir:        root,
		SkipDoctor: true,
		Rounds:     1,
	})
	if err != nil {
		t.Fatalf("CheckRecursive: %v", err)
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(res.Workspaces))
	}
	if res.Passed() {
		t.Fatal("expected recursive check to fail on workspace drift")
	}
	if res.ExitCode() != 2 {
		t.Fatalf("expected exit code 2 (drift), got %d", res.ExitCode())
	}
	rootWS := res.Workspaces[0]
	if !rootWS.Check.Passed {
		t.Fatalf("root should pass, got stages %+v err=%s", rootWS.Check.Stages, rootWS.Err)
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, rerr := filepath.EvalSymlinks(abs); rerr == nil {
		abs = resolved
	}
	return abs
}
