package engine_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func runGitEngine(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
		"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func commitAllEngine(t *testing.T, dir string, msg string) {
	t.Helper()
	runGitEngine(t, dir, "add", ".")
	runGitEngine(t, dir, "commit", "-q", "-m", msg)
}

func extendRepo(t *testing.T, dir, target string) {
	t.Helper()
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest in %s: %v", dir, err)
	}
	m.Extends = target
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest in %s: %v", dir, err)
	}
}

// `verify --recursive --changed` selects whole workspaces by change
// ownership: a workspace runs when it owns a changed file or when a
// manifest on its extends chain does (root changes reach root-inheriting
// workspaces), and every other workspace is reported as skipped instead of
// silently vanishing.
func TestVerifyRecursiveChangedSelectsWorkspaces(t *testing.T) {
	root := mustAbs(t, t.TempDir()) // canonical: the engine reports EvalSymlinks paths (Windows 8.3, macOS /private/var)
	runGitEngine(t, root, "init", "-q", "-b", "main")
	initRepo(t, root)

	api := filepath.Join(root, "api")   // extends the root
	util := filepath.Join(root, "util") // standalone
	for _, d := range []string{api, util} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		initRepo(t, d)
		setVerifyGate(t, d)
	}
	setVerifyGate(t, root)
	setWorkspaces(t, root, []string{"api", "util"})
	extendRepo(t, api, "..")
	// The files every scenario modifies must be tracked: `git diff` does not
	// see untracked files, and --changed deliberately does not either.
	if err := os.MkdirAll(filepath.Join(api, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(api, "src", "app.ts"): "app\n",
		filepath.Join(root, "shared.md"):    "shared\n",
		filepath.Join(util, "lib.ts"):       "lib\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commitAllEngine(t, root, "initial")

	entry := func(t *testing.T, res engine.RecursiveVerifyResult, dir string) engine.WorkspaceVerify {
		t.Helper()
		for _, w := range res.Workspaces {
			if w.Dir == dir {
				return w
			}
		}
		t.Fatalf("no entry for %s in %+v", dir, res)
		return engine.WorkspaceVerify{}
	}

	// A change inside api runs api only; util and the untouched root are
	// skipped, and the run still passes.
	if err := os.WriteFile(filepath.Join(api, "src", "app.ts"), []byte("change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := engine.VerifyRecursive(engine.VerifyOptions{Dir: root, ChangedBase: "HEAD", Rounds: 1})
	if err != nil {
		t.Fatalf("VerifyRecursive --changed: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("a selected-workspace run must pass, got %+v", res)
	}
	if e := entry(t, res, api); e.Err != "" || e.Verify.Skipped || len(e.Verify.Gates) == 0 {
		t.Fatalf("api owns the change and must run its gates, got %+v", e)
	}
	for _, dir := range []string{root, util} {
		if e := entry(t, res, dir); !e.Verify.Skipped || e.Verify.Note == "" {
			t.Fatalf("%s must be reported as skipped with a note, got %+v", dir, e)
		}
	}

	// A change in the root reaches the root and every workspace extending
	// it, but not a standalone workspace.
	commitAllEngine(t, root, "api change")
	if err := os.WriteFile(filepath.Join(root, "shared.md"), []byte("root change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = engine.VerifyRecursive(engine.VerifyOptions{Dir: root, ChangedBase: "HEAD", Rounds: 1})
	if err != nil {
		t.Fatalf("VerifyRecursive --changed after a root change: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("a root-change run must pass, got %+v", res)
	}
	for _, dir := range []string{root, api} {
		if e := entry(t, res, dir); e.Err != "" || e.Verify.Skipped || len(e.Verify.Gates) == 0 {
			t.Fatalf("%s must run after a root change, got %+v", dir, e)
		}
	}
	if e := entry(t, res, util); !e.Verify.Skipped {
		t.Fatalf("a standalone workspace without changes must stay skipped, got %+v", e)
	}

	// A change inside util does not wake api through the root: ownership
	// keeps every changed file in exactly one workspace.
	commitAllEngine(t, root, "root change")
	if err := os.WriteFile(filepath.Join(util, "lib.ts"), []byte("util change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = engine.VerifyRecursive(engine.VerifyOptions{Dir: root, ChangedBase: "HEAD", Rounds: 1})
	if err != nil {
		t.Fatalf("VerifyRecursive --changed after a util change: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("a util-change run must pass, got %+v", res)
	}
	if e := entry(t, res, util); e.Verify.Skipped || len(e.Verify.Gates) == 0 {
		t.Fatalf("util owns the change and must run, got %+v", e)
	}
	for _, dir := range []string{root, api} {
		if e := entry(t, res, dir); !e.Verify.Skipped {
			t.Fatalf("a util change must not wake %s, got %+v", dir, e)
		}
	}

	// Nothing changed relative to HEAD: every workspace is skipped and the
	// run still exits clean (nothing failed — nothing ran).
	commitAllEngine(t, root, "util change")
	res, err = engine.VerifyRecursive(engine.VerifyOptions{Dir: root, ChangedBase: "HEAD", Rounds: 1})
	if err != nil {
		t.Fatalf("VerifyRecursive --changed with a clean tree: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("a clean tree must pass, got %+v", res)
	}
	for _, w := range res.Workspaces {
		if !w.Verify.Skipped {
			t.Fatalf("with no changes every workspace must be skipped, got %+v", w)
		}
	}
}
