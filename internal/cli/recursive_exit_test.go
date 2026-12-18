package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// newMonorepoRoot initializes root with the given workspaces globs. The root
// is returned in canonical form: the engine resolves workspace paths through
// filepath.EvalSymlinks, which expands Windows 8.3 short names (the CI
// runner's temp dir is C:\Users\RUNNER~1\...) and macOS's /var ->
// /private/var, so tests comparing reported paths must start from the same
// form.
func newMonorepoRoot(t *testing.T, patterns ...string) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	if _, err := engine.Init(engine.InitOptions{Dir: root, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("init root: %v", err)
	}
	m, err := manifest.Load(root)
	if err != nil {
		t.Fatalf("load root manifest: %v", err)
	}
	m.Workspaces = patterns
	if err := manifest.Save(root, m); err != nil {
		t.Fatalf("save root manifest: %v", err)
	}
	return root
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// Regression: init --recursive --json counted failures and conflicts only in
// the text branch, so JSON consumers always got exit code 0.
func TestInitRecursiveJSONExitCodes(t *testing.T) {
	t.Parallel()
	t.Run("failed workspace exits 1 in --json", func(t *testing.T) {
		root := newMonorepoRoot(t, "services/*")
		mkdir(t, filepath.Join(root, "services", "api"))

		out, _, err := runCLI("init", "--recursive", "--dir", root, "--preset", "no-such-preset", "--adapters", "claude", "--json")
		if code := cli.ExitCodeOf(err); code != 1 {
			t.Fatalf("exit code = %d, want 1 (err: %v)\n%s", code, err, out)
		}
		var res engine.RecursiveInitResult
		if jerr := json.Unmarshal([]byte(out), &res); jerr != nil {
			t.Fatalf("stdout must stay valid JSON: %v\n%s", jerr, out)
		}
		if res.Failed() != 1 {
			t.Fatalf("expected 1 failed workspace in JSON, got %+v", res)
		}
	})

	t.Run("conflicts exit 3 in --json", func(t *testing.T) {
		root := newMonorepoRoot(t, "services/*")
		ws := filepath.Join(root, "services", "api")
		// A pre-existing, different managed file makes init conflict-skip it.
		mkdir(t, filepath.Join(ws, ".claude", "agents"))
		if err := os.WriteFile(filepath.Join(ws, ".claude", "agents", "qa-planner.md"), []byte("local edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		out, _, err := runCLI("init", "--recursive", "--dir", root, "--preset", "ai-overlay", "--adapters", "claude", "--json")
		if code := cli.ExitCodeOf(err); code != cli.ExitCodeConflicts {
			t.Fatalf("exit code = %d, want %d (err: %v)\n%s", code, cli.ExitCodeConflicts, err, out)
		}
	})
}

// Regression: a workspace that failed to sync was counted as a conflict, so
// the user got exit 3 and the useless advice to re-run with --force.
func TestSyncRecursiveFailureIsNotAConflict(t *testing.T) {
	t.Parallel()
	root := newMonorepoRoot(t, "services/*")
	ws := filepath.Join(root, "services", "api")
	mkdir(t, ws)
	if err := os.WriteFile(filepath.Join(ws, manifest.FileName), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, jsonMode := range []bool{false, true} {
		args := []string{"sync", "--recursive", "--dir", root, "--plain"}
		if jsonMode {
			args = append(args, "--json")
		}
		out, _, err := runCLI(args...)
		if code := cli.ExitCodeOf(err); code != 1 {
			t.Fatalf("json=%v: exit code = %d, want 1 (err: %v)\n%s", jsonMode, code, err, out)
		}
		if strings.Contains(err.Error(), "--force") {
			t.Fatalf("json=%v: a failed workspace must not suggest --force: %v", jsonMode, err)
		}
	}
}
