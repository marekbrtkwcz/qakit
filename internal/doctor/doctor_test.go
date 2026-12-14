package doctor_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestRunChecksRequestedToolsAndOSHints(t *testing.T) {
	lookup := func(bin string) (string, error) {
		if bin == "git" || bin == "claude" {
			return "/usr/local/bin/" + bin, nil
		}
		return "", errors.New("not found")
	}

	results, err := doctor.Run([]string{"git", "claude", "vibe"}, "windows", lookup)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if !results[0].Found || results[0].Tool.Name != "git" {
		t.Fatalf("expected git to be found, got %+v", results[0])
	}
	if !results[1].Found || results[1].Tool.Name != "claude" {
		t.Fatalf("expected claude to be found, got %+v", results[1])
	}
	if results[2].Found || results[2].InstallHint == "" {
		t.Fatalf("expected vibe to be missing with install hint, got %+v", results[2])
	}
}

func TestRunRejectsUnknownTool(t *testing.T) {
	_, err := doctor.Run([]string{"nonexistent-tool"}, "linux", nil)
	if err == nil {
		t.Fatal("expected error for unknown tool, got nil")
	}
}

func TestRunForDirPromotesPresetAndModuleRequiredTools(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.4.1",
		Preset:        "go-api",
		Modules:       []string{"mcp-config"},
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, m, err := doctor.RunForDir([]string{"git", "go", "golangci-lint", "node", "mcp"}, dir, "linux", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	if m == nil || m.Preset != "go-api" {
		t.Fatalf("expected loaded go-api manifest, got %+v", m)
	}

	byName := map[string]doctor.CheckResult{}
	for _, r := range results {
		byName[r.Tool.Name] = r
	}
	if byName["git"].Tool.Optional {
		t.Errorf("expected git to be required")
	}
	if byName["go"].Tool.Optional {
		t.Errorf("expected go to be required for go-api preset")
	}
	if byName["mcp"].Tool.Optional {
		t.Errorf("expected mcp to be required when mcp-config module is attached")
	}
	if !byName["node"].Tool.Optional {
		t.Errorf("expected node to remain optional for go-api preset")
	}
	if !byName["golangci-lint"].Tool.Optional {
		t.Errorf("expected golangci-lint to remain optional")
	}
}

// Regression: doctor without an explicit --check list must still promote the
// preset/module-required runtimes from optional to required.
func TestRunForDirPromotesRequiredToolsWithoutExplicitNames(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.4.1",
		Preset:        "perf-k6",
		Modules:       []string{"mcp-config"},
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, _, err := doctor.RunForDir(nil, dir, "linux", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}

	byName := map[string]doctor.CheckResult{}
	for _, r := range results {
		byName[r.Tool.Name] = r
	}
	if byName["node"].Tool.Optional {
		t.Errorf("expected node to be required for perf-k6 preset")
	}
	if byName["k6"].Tool.Optional {
		t.Errorf("expected k6 to be required for perf-k6 preset")
	}
	if byName["mcp"].Tool.Optional {
		t.Errorf("expected mcp to be required when mcp-config module is attached")
	}
	if !byName["golangci-lint"].Tool.Optional {
		t.Errorf("expected golangci-lint to remain optional")
	}
}

func TestRunForDirPromotesPythonForPythonPytestPreset(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.10.0",
		Preset:        "python-pytest",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	lookup := func(bin string) (string, error) {
		if bin == "python" {
			return `C:\Python312\python.exe`, nil
		}
		return "", errors.New("missing")
	}
	results, _, err := doctor.RunForDir([]string{"python"}, dir, "windows", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	if len(results) != 1 || results[0].Tool.Optional || !results[0].Found {
		t.Fatalf("expected python to be required and found via fallback lookup, got %+v", results)
	}
}

func TestRepoWarningsGitHooksPath(t *testing.T) {
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")

	m := &manifest.Manifest{
		Preset:  "ai-overlay",
		Modules: []string{"git-hooks"},
	}

	// Unconfigured core.hooksPath must produce a warning.
	warnings := doctor.RepoWarnings(dir, m)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "core.hooksPath") {
		t.Fatalf("expected core.hooksPath warning, got %v", warnings)
	}

	// Pointing core.hooksPath at a different directory still warns.
	runGit("config", "core.hooksPath", ".other-hooks")
	warnings = doctor.RepoWarnings(dir, m)
	if len(warnings) != 1 || !strings.Contains(warnings[0], ".other-hooks") {
		t.Fatalf("expected warning mentioning .other-hooks, got %v", warnings)
	}

	// Setting core.hooksPath to .githooks (or ./.githooks/) clears the warning.
	for _, val := range []string{".githooks", "./.githooks/"} {
		runGit("config", "core.hooksPath", val)
		if got := doctor.RepoWarnings(dir, m); len(got) != 0 {
			t.Fatalf("expected no warnings for core.hooksPath=%q, got %v", val, got)
		}
	}

	// Without git-hooks module attached, no warning is emitted even when unset.
	runGit("config", "--unset", "core.hooksPath")
	if got := doctor.RepoWarnings(dir, &manifest.Manifest{Preset: "ai-overlay"}); len(got) != 0 {
		t.Fatalf("expected no warnings without git-hooks module, got %v", got)
	}
}

func TestRunForDirRequiresPythonLockfileManager(t *testing.T) {
	for _, tc := range []struct{ lockfile, required, optional string }{
		{"uv.lock", "uv", "poetry"},
		{"poetry.lock", "poetry", "uv"},
	} {
		t.Run(tc.lockfile, func(t *testing.T) {
			dir := t.TempDir()
			if err := manifest.Save(dir, manifest.Manifest{
				SchemaVersion: manifest.SchemaVersion,
				QakitVersion:  "1.2.0",
				Preset:        "python-pytest",
				Adapters:      []string{"agy"},
				Files:         map[string]manifest.FileEntry{},
			}); err != nil {
				t.Fatalf("save manifest: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, tc.lockfile), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			missing := func(string) (string, error) { return "", errors.New("missing") }
			results, _, err := doctor.RunForDir([]string{"uv", "poetry"}, dir, "linux", missing)
			if err != nil {
				t.Fatalf("RunForDir: %v", err)
			}
			byName := map[string]doctor.CheckResult{}
			for _, r := range results {
				byName[r.Tool.Name] = r
			}
			if byName[tc.required].Tool.Optional {
				t.Errorf("%s must be required when %s exists", tc.required, tc.lockfile)
			}
			if !byName[tc.optional].Tool.Optional {
				t.Errorf("%s must stay optional", tc.optional)
			}
		})
	}
}

func TestRunForDirIgnoresPythonLockfileForOtherPresets(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.2.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "uv.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	results, _, err := doctor.RunForDir([]string{"uv"}, dir, "linux", func(string) (string, error) { return "", errors.New("missing") })
	if err != nil {
		t.Fatalf("RunForDir: %v", err)
	}
	if !results[0].Tool.Optional {
		t.Fatalf("uv must stay optional outside python-pytest")
	}
}

// Regression: the hooks (.githooks/pre-commit, .githooks/pre-push, and the
// Claude Stop hook) shell out to `qakit` and now block when it is missing, so a
// managed repository must report the binary as a required tool. Rendering it as
// [OPTIONAL] understated the failure: the gates looked installed but could
// never run.
func TestRunForDirRequiresQakitBinary(t *testing.T) {
	lookupMissing := func(string) (string, error) { return "", errors.New("not found") }

	managed := t.TempDir()
	if err := manifest.Save(managed, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.9.1",
		Preset:        "ai-overlay",
		Modules:       []string{"git-hooks", "hooks"},
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	results, m, err := doctor.RunForDir([]string{"qakit"}, managed, "linux", lookupMissing)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	if m == nil {
		t.Fatalf("expected the manifest to be loaded from %s", managed)
	}
	if len(results) != 1 {
		t.Fatalf("expected exactly one result, got %+v", results)
	}
	got := results[0]
	if got.Tool.Name != "qakit" || got.Tool.Binary != "qakit" {
		t.Fatalf("expected the qakit binary check, got %+v", got.Tool)
	}
	if got.Tool.Optional {
		t.Errorf("missing qakit must be required (not optional) inside a managed repository")
	}
	if got.Satisfied() {
		t.Errorf("missing qakit must not be Satisfied, got %+v", got)
	}
	if !strings.Contains(got.InstallHint, "qakit") {
		t.Errorf("expected an actionable install hint, got %q", got.InstallHint)
	}

	// Without git-hooks or hooks nothing calls qakit from PATH, so a managed
	// repository without them keeps the binary optional (CI and `./qakit check`
	// run a local build that is not on PATH).
	bare := t.TempDir()
	if err := manifest.Save(bare, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.9.1",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	bareResults, _, err := doctor.RunForDir(nil, bare, "linux", lookupMissing)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	found := false
	for _, r := range bareResults {
		if r.Tool.Name == "qakit" {
			found = true
			if !r.Tool.Optional {
				t.Errorf("expected qakit to stay optional without git-hooks or hooks attached")
			}
		}
	}
	if !found {
		t.Fatalf("expected a qakit check in the default catalog: %+v", bareResults)
	}

	// Each hook module on its own is enough to require the binary.
	for _, mod := range []string{"git-hooks", "hooks"} {
		one := t.TempDir()
		if err := manifest.Save(one, manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			Preset:        "ai-overlay",
			Modules:       []string{mod},
			Adapters:      []string{"agy"},
			Files:         map[string]manifest.FileEntry{},
		}); err != nil {
			t.Fatalf("save manifest: %v", err)
		}
		res, _, err := doctor.RunForDir([]string{"qakit"}, one, "linux", lookupMissing)
		if err != nil {
			t.Fatalf("RunForDir(%s) failed: %v", mod, err)
		}
		if res[0].Tool.Optional {
			t.Errorf("expected qakit to be required with module %s", mod)
		}
	}

	// Outside a managed repository nothing depends on the hooks, so the binary
	// stays optional instead of failing a bare `qakit doctor`.
	outside, _, err := doctor.RunForDir([]string{"qakit"}, t.TempDir(), "linux", lookupMissing)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	if !outside[0].Tool.Optional {
		t.Errorf("expected qakit to stay optional outside a managed repository")
	}
}

func TestRunChecksCursorAndOpenCodeWithOSHints(t *testing.T) {
	lookup := func(bin string) (string, error) {
		return "", errors.New("not found")
	}
	for _, goos := range []string{"windows", "darwin", "linux"} {
		results, err := doctor.Run([]string{"cursor", "opencode"}, goos, lookup)
		if err != nil {
			t.Fatalf("doctor.Run(%s) failed: %v", goos, err)
		}
		if len(results) != 2 {
			t.Fatalf("expected 2 results on %s, got %d", goos, len(results))
		}
		for _, r := range results {
			if r.Found || r.InstallHint == "" {
				t.Errorf("%s/%s: expected missing with non-empty InstallHint, got %+v", goos, r.Tool.Name, r)
			}
			if !r.Tool.Optional || r.Tool.Category != "ai-cli" {
				t.Errorf("%s/%s: expected optional ai-cli tool, got %+v", goos, r.Tool.Name, r.Tool)
			}
		}
	}
}
