package verify

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func gitInDir(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=qakit-test@example.com",
		"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=qakit-test@example.com",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func saveGates(t *testing.T, dir string, gates ...manifest.VerifyGate) {
	t.Helper()
	m := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}
	if len(gates) > 0 {
		m.Verify = &manifest.VerifyConfig{Gates: gates}
	}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
}

// noopGate runs the test binary with a pattern matching nothing: exit 0, fast.
func noopGate(name string) manifest.VerifyGate {
	return manifest.VerifyGate{Name: name, Command: []string{os.Args[0], "-test.run=^$"}}
}

func TestRequireCommittedGates(t *testing.T) {
	t.Run("committed custom gates run", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir, noopGate("reviewed"))
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "gates")

		res, err := Run(Options{Dir: dir, RequireCommittedGates: true})
		if err != nil || !res.Passed {
			t.Fatalf("committed gates should run: res=%+v err=%v", res, err)
		}
	})

	t.Run("manifest in a repository subdirectory", func(t *testing.T) {
		root := t.TempDir()
		sub := filepath.Join(root, "svc")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		gitInDir(t, root, "init", "-q", "-b", "main")
		saveGates(t, sub, noopGate("reviewed"))
		gitInDir(t, root, "add", "-A")
		gitInDir(t, root, "commit", "-qm", "gates")

		if _, err := Run(Options{Dir: sub, RequireCommittedGates: true}); err != nil {
			t.Fatalf("committed gates in a subdirectory should run: %v", err)
		}
	})

	t.Run("edited gates are refused, unless the check is off", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir, noopGate("reviewed"))
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "gates")
		saveGates(t, dir, noopGate("injected"))

		if _, err := Run(Options{Dir: dir, RequireCommittedGates: true}); !errors.Is(err, ErrUncommittedGates) {
			t.Fatalf("expected ErrUncommittedGates, got %v", err)
		}
		if res, err := Run(Options{Dir: dir}); err != nil || !res.Passed {
			t.Fatalf("CLI path (check off) should still run edited gates: res=%+v err=%v", res, err)
		}
	})

	t.Run("gates added in an uncommitted manifest are refused", func(t *testing.T) {
		dir := t.TempDir()
		gitInDir(t, dir, "init", "-q", "-b", "main")
		saveGates(t, dir)
		gitInDir(t, dir, "add", "-A")
		gitInDir(t, dir, "commit", "-qm", "no gates")
		saveGates(t, dir, noopGate("injected"))

		if _, err := Run(Options{Dir: dir, RequireCommittedGates: true}); !errors.Is(err, ErrUncommittedGates) {
			t.Fatalf("expected ErrUncommittedGates, got %v", err)
		}
	})

	t.Run("not a git repository", func(t *testing.T) {
		dir := t.TempDir()
		saveGates(t, dir, noopGate("injected"))
		if _, err := Run(Options{Dir: dir, RequireCommittedGates: true}); !errors.Is(err, ErrUncommittedGates) {
			t.Fatalf("expected ErrUncommittedGates outside git, got %v", err)
		}
	})

	t.Run("preset default gates need no commit", func(t *testing.T) {
		dir := t.TempDir() // not a git repository
		saveGates(t, dir)
		res, err := Run(Options{Dir: dir, RequireCommittedGates: true})
		if err != nil {
			t.Fatalf("preset gates must not require a commit: %v", err)
		}
		if res.Note == "" {
			t.Fatalf("expected the ai-overlay 'no gates' note, got %+v", res)
		}
	})
}

// Regression: over MCP (RequireCommittedGates) a workspace that inherits its
// gates via "extends" must run the committed root gates. The workspace's own
// HEAD manifest has no gates, so the inherited block must not be compared
// against it.
func TestRequireCommittedGatesWithInheritedGates(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "api")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	gitInDir(t, root, "init", "-q", "-b", "main")
	saveGates(t, root, noopGate("root-gate"))
	if err := manifest.Save(ws, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Extends:       "..",
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	gitInDir(t, root, "add", "-A")
	gitInDir(t, root, "commit", "-qm", "monorepo")

	res, err := Run(Options{Dir: ws, RequireCommittedGates: true})
	if err != nil {
		t.Fatalf("committed inherited gates should run over MCP: %v", err)
	}
	if !res.Passed || res.GatesFrom != root {
		t.Fatalf("unexpected result: %+v", res)
	}

	// Editing the root's gates without committing is still refused.
	saveGates(t, root, noopGate("root-gate"), noopGate("sneaky"))
	if _, err := Run(Options{Dir: ws, RequireCommittedGates: true}); !errors.Is(err, ErrUncommittedGates) {
		t.Fatalf("uncommitted root gates must be refused, got %v", err)
	}
}
