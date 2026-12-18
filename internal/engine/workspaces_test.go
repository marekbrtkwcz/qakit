package engine_test

import (
	"os"
	"path/filepath"
	"runtime"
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
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (Windows without symlink privilege); behavior covered on Linux and macOS CI"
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
	cmd := []string{"true"}
	if runtime.GOOS == "windows" {
		cmd = []string{"cmd", "/c", "exit", "0"}
	}
	m.Verify = &manifest.VerifyConfig{Gates: []manifest.VerifyGate{{Name: "true-gate", Command: cmd}}}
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

func TestSyncRecursiveUpdatesWorkspaceWithOwnPreset(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"services/*"})

	// Outdated managed file in the workspace: manifest digest points at old content.
	writerRel := ".claude/agents/qa-writer.md"
	oldContent := []byte("# old writer\n")
	wsWriter := filepath.Join(ws, filepath.FromSlash(writerRel))
	if err := os.WriteFile(wsWriter, oldContent, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	m.Files[writerRel] = manifest.FileEntry{SHA256: manifest.SHA256Hex(oldContent), Managed: true}
	if err := manifest.Save(ws, m); err != nil {
		t.Fatal(err)
	}

	// Dry-run first: nothing written.
	if _, err := engine.SyncRecursive(engine.SyncOptions{Dir: root, DryRun: true}); err != nil {
		t.Fatalf("SyncRecursive dry-run: %v", err)
	}
	if got, _ := os.ReadFile(wsWriter); string(got) != string(oldContent) {
		t.Fatal("dry-run must not write files")
	}

	res, err := engine.SyncRecursive(engine.SyncOptions{Dir: root})
	if err != nil {
		t.Fatalf("SyncRecursive: %v", err)
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d", len(res.Workspaces))
	}
	if res.Conflicts() != 0 {
		t.Fatalf("expected no conflicts, got %d", res.Conflicts())
	}
	// The outdated file must be restored to the current asset content.
	st, err := engine.Status(engine.StatusOptions{Dir: ws})
	if err != nil {
		t.Fatal(err)
	}
	if st.HasDrift() {
		t.Fatalf("workspace still has drift after recursive sync: %+v", st.Files)
	}
}

func TestSyncRecursiveReportsConflicts(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	ws := filepath.Join(root, "pkg")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, ws)
	setWorkspaces(t, root, []string{"pkg"})

	// Locally modified managed file (digest in manifest matches the OLD content,
	// disk has new content) -> conflict-skip without --force.
	refactorRel := ".claude/agents/qa-refactor.md"
	if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(refactorRel)), []byte("# my local edits\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := engine.SyncRecursive(engine.SyncOptions{Dir: root})
	if err != nil {
		t.Fatalf("SyncRecursive: %v", err)
	}
	if res.Conflicts() == 0 {
		t.Fatal("expected conflicts to be aggregated across workspaces")
	}
	// And with Force the conflict is overwritten.
	resForce, err := engine.SyncRecursive(engine.SyncOptions{Dir: root, Force: true})
	if err != nil {
		t.Fatalf("SyncRecursive --force: %v", err)
	}
	if resForce.Conflicts() != 0 {
		t.Fatalf("expected 0 conflicts with --force, got %d", resForce.Conflicts())
	}
}

func TestInitRecursiveInitializesOnlyMissing(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	wsNew := filepath.Join(root, "services", "new-api")
	wsExisting := filepath.Join(root, "services", "api")
	for _, d := range []string{wsNew, wsExisting} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	initRepo(t, wsExisting) // already initialized -> must be skipped
	setWorkspaces(t, root, []string{"services/*"})

	res, err := engine.InitRecursive(engine.InitOptions{
		Dir:      root,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	})
	if err != nil {
		t.Fatalf("InitRecursive: %v", err)
	}
	if len(res.Workspaces) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(res.Workspaces))
	}
	byDir := map[string]engine.WorkspaceInit{}
	for _, w := range res.Workspaces {
		byDir[w.Dir] = w
	}
	newWS := byDir[mustAbs(t, wsNew)]
	if !newWS.Initialized || newWS.Err != "" {
		t.Fatalf("new workspace should be initialized, got %+v", newWS)
	}
	if !hasManifestFile(t, wsNew) {
		t.Fatal("new workspace must have .qakit.json after init")
	}
	exWS := byDir[mustAbs(t, wsExisting)]
	if exWS.Initialized || exWS.Skipped == "" {
		t.Fatalf("existing workspace must be skipped, got %+v", exWS)
	}
}

func TestInitRecursiveRequiresGlobs(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root) // no workspaces globs
	if _, err := engine.InitRecursive(engine.InitOptions{Dir: root, Preset: "ai-overlay"}); err == nil {
		t.Fatal("expected error when root manifest has no workspaces globs")
	}
}

func hasManifestFile(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, ".qakit.json"))
	return err == nil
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

// Regression: filepath.Glob follows a symlink on an intermediate directory, so
// "link/*" used to list the children of a directory outside the repository and
// sync/init --recursive would write there.
func TestResolveWorkspacesRejectsIntermediateSymlink(t *testing.T) {
	root := t.TempDir()
	initRepo(t, root)
	outside := t.TempDir()
	svc := filepath.Join(outside, "svc")
	if err := os.MkdirAll(svc, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, svc)
	if err := os.MkdirAll(filepath.Join(outside, "fresh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (Windows without symlink privilege); behavior covered on Linux and macOS CI"
		t.Skip("symlinks not supported")
	}
	setWorkspaces(t, root, []string{"link/*"})

	dirs, err := engine.ResolveWorkspaces(root, []string{"link/*"})
	if err != nil {
		t.Fatalf("ResolveWorkspaces: %v", err)
	}
	if len(dirs) != 1 || dirs[0] != mustAbs(t, root) {
		t.Fatalf("expected only the root (no workspace through the symlink), got %v", dirs)
	}

	cands, err := engine.ResolveWorkspaceCandidates(root, []string{"link/*"})
	if err != nil {
		t.Fatalf("ResolveWorkspaceCandidates: %v", err)
	}
	if len(cands) != 0 {
		t.Fatalf("expected no init candidates through the symlink, got %v", cands)
	}

	// init --recursive must not write into the symlink target.
	if _, err := engine.InitRecursive(engine.InitOptions{Dir: root, Preset: "ai-overlay", Adapters: []string{"claude"}}); err == nil {
		t.Fatal("expected init --recursive to find no candidates")
	}
	if _, err := os.Stat(filepath.Join(outside, "fresh", manifest.FileName)); !os.IsNotExist(err) {
		t.Fatalf("init --recursive wrote outside the repository: stat err=%v", err)
	}
}
