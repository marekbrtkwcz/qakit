package assets

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// hookScript returns the embedded content of a managed hook script from the
// bundle with the given modules attached, so the tests always exercise the
// shipped asset rather than a copy.
func hookScript(t *testing.T, modules []string, scriptPath string) string {
	t.Helper()
	bundle, err := LoadBundle("ai-overlay", modules...)
	if err != nil {
		t.Fatalf("LoadBundle: %v", err)
	}
	f, ok := fileByPath(&bundle, scriptPath)
	if !ok {
		t.Fatalf("bundle has no %s (modules %v)", scriptPath, modules)
	}
	return string(f.Content)
}

func bashPath(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		p, err := exec.LookPath("bash")
		if err != nil {
			// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (bash not on PATH); hook scripts tested on Linux/macOS/Git Bash CI"
			t.Skipf("bash not available on this machine: %v", err)
		}
		return p
	}
	// On Windows, exec.LookPath("bash") often resolves to WSL's stub
	// (System32\bash.exe or Microsoft\WindowsApps\bash.exe), which expects
	// /mnt/<drive>/... paths rather than Windows paths. Prefer Git Bash / MSYS2.
	if p, err := exec.LookPath("bash"); err == nil && !isWSLBash(p) {
		return p
	}
	var candidates []string
	if gitExe, err := exec.LookPath("git"); err == nil {
		gitRoot := filepath.Dir(filepath.Dir(gitExe))
		candidates = append(candidates,
			filepath.Join(gitRoot, "bin", "bash.exe"),
			filepath.Join(gitRoot, "usr", "bin", "bash.exe"),
		)
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if root == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(root, "Git", "bin", "bash.exe"),
			filepath.Join(root, "Git", "usr", "bin", "bash.exe"),
		)
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (non-WSL Git Bash not installed on Windows); hook scripts tested on Linux/macOS/Git Bash CI"
	t.Skip("Git Bash not available on Windows (only WSL bash stub found)")
	return ""
}

func isWSLBash(p string) bool {
	lower := strings.ToLower(filepath.Clean(p))
	return strings.Contains(lower, `\system32\bash.exe`) || strings.Contains(lower, `\windowsapps\bash.exe`)
}

// pathWithoutQakit strips every PATH entry that provides a qakit binary, so
// `command -v qakit` fails deterministically whatever the developer has
// installed.
func pathWithoutQakit(t *testing.T) string {
	t.Helper()
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		found := false
		for _, name := range []string{"qakit", "qakit.exe"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				found = true
				break
			}
		}
		if !found {
			kept = append(kept, dir)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// hookEnv builds the hook environment: the caller's PATH and QAKIT_* variables
// are dropped and replaced by the test ones.
func hookEnv(path string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(name, "PATH") || strings.HasPrefix(strings.ToUpper(name), "QAKIT_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+path)
	return append(env, extra...)
}

// fakeQakit writes a qakit stand-in that records its arguments and exits with
// code, so a test can prove the gate is actually invoked.
func fakeQakit(t *testing.T, code int) (dir, logPath string) {
	t.Helper()
	dir = t.TempDir()
	logPath = filepath.Join(dir, "calls.log")
	body := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"" + filepath.ToSlash(logPath) + "\"\nexit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "qakit"), []byte(body), 0o755); err != nil {
		t.Fatalf("write fake qakit: %v", err)
	}
	return dir, logPath
}

// runHook executes a hook script inside dir and returns its exit code and
// combined output. A hook that cannot start fails the test.
func runHook(t *testing.T, scriptPath, body, dir string, env []string, stdin string) (int, string) {
	t.Helper()
	bash := bashPath(t)
	p := filepath.Join(dir, filepath.FromSlash(scriptPath))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", scriptPath, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", scriptPath, err)
	}

	cmd := exec.Command(bash, filepath.ToSlash(p))
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run %s: %v\n%s", scriptPath, err, out)
		}
		code = exitErr.ExitCode()
	}
	return code, string(out)
}

const hookManifest = `{
  "schemaVersion": 1,
  "qakitVersion": "0.9.1",
  "preset": "ai-overlay",
  "adapters": ["agy"],
  "verify": { "gates": [ { "name": "unit", "command": ["true"] } ] },
  "files": {}
}
`

// A hook must never turn a missing qakit binary into a green result: that is
// the exact failure the gates exist to prevent, so it blocks with install
// instructions and keeps an explicit bypass for humans.
func TestGitHooksBlockWhenQakitIsMissing(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (git not on PATH)"
		t.Skipf("git not available: %v", err)
	}
	cases := []struct {
		script  string
		modules []string
		bypass  string
	}{
		{script: ".githooks/pre-commit", modules: []string{"git-hooks"}, bypass: "QAKIT_GIT_HOOKS=0"},
		{script: ".githooks/pre-push", modules: []string{"git-hooks"}, bypass: "QAKIT_GIT_HOOKS=0"},
		{script: ".claude/hooks/qa-gates.sh", modules: []string{"hooks"}, bypass: "QAKIT_HOOK_GATES=0"},
	}
	for _, tc := range cases {
		t.Run(tc.script, func(t *testing.T) {
			body := hookScript(t, tc.modules, tc.script)

			// 1. Binary missing -> blocked, message names PATH and the install hint.
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte(hookManifest), 0o644); err != nil {
				t.Fatalf("seed manifest: %v", err)
			}
			code, out := runHook(t, tc.script, body, dir, hookEnv(pathWithoutQakit(t)), "")
			if code == 0 {
				t.Fatalf("hook exited 0 without qakit on PATH (gates silently skipped):\n%s", out)
			}
			for _, want := range []string{"not on PATH", "go install github.com/marekbrtkwcz/qakit", tc.bypass} {
				if !strings.Contains(out, want) {
					t.Errorf("hook output is missing %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "skipping") {
				t.Errorf("hook still reports skipping:\n%s", out)
			}

			// 2. The documented human override still passes.
			code, out = runHook(t, tc.script, body, dir, hookEnv(pathWithoutQakit(t), tc.bypass), "")
			if code != 0 {
				t.Fatalf("expected exit 0 with %s, got %d:\n%s", tc.bypass, code, out)
			}

			// 3. Without a manifest there is nothing to enforce.
			empty := t.TempDir()
			code, out = runHook(t, tc.script, body, empty, hookEnv(pathWithoutQakit(t)), "")
			if code != 0 {
				t.Fatalf("expected exit 0 without .qakit.json, got %d:\n%s", code, out)
			}
		})
	}
}

// With the binary present the hooks must actually run the gates and honor
// their exit status, so the fail-closed check above cannot mask a hook that
// blocks unconditionally.
func TestGitHooksRunGatesWhenQakitIsPresent(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (git not on PATH)"
		t.Skipf("git not available: %v", err)
	}
	for _, tc := range []struct {
		name    string
		script  string
		modules []string
		code    int
		want    string
		env     []string
		call    string // qakit subcommand the hook must have invoked
	}{
		{name: "pre-push green", script: ".githooks/pre-push", modules: []string{"git-hooks"}, code: 0, want: "running quality gates"},
		// pre-push runs `qakit audit` before `qakit verify`: a failing audit
		// blocks the push on its own, and with QAKIT_AUDIT=0 a failing verify does.
		{name: "pre-push audit red", script: ".githooks/pre-push", modules: []string{"git-hooks"}, code: 1, call: "audit"},
		{name: "pre-push red", script: ".githooks/pre-push", modules: []string{"git-hooks"}, code: 1, env: []string{"QAKIT_AUDIT=0"}},
		{name: "stop hook green", script: ".claude/hooks/qa-gates.sh", modules: []string{"hooks"}, code: 0, want: "gates passed"},
		{name: "stop hook red", script: ".claude/hooks/qa-gates.sh", modules: []string{"hooks"}, code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := hookScript(t, tc.modules, tc.script)
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte(hookManifest), 0o644); err != nil {
				t.Fatalf("seed manifest: %v", err)
			}
			fakeDir, calls := fakeQakit(t, tc.code)
			path := fakeDir + string(os.PathListSeparator) + pathWithoutQakit(t)

			code, out := runHook(t, tc.script, body, dir, hookEnv(path, tc.env...), "")
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Fatalf("expected %q in hook output, got:\n%s", tc.want, out)
			}
			if tc.code == 0 && code != 0 {
				t.Fatalf("expected a green gate, got exit %d:\n%s", code, out)
			}
			if tc.code != 0 && code == 0 {
				t.Fatalf("expected a failing gate to fail the hook, got exit 0:\n%s", out)
			}
			raw, err := os.ReadFile(calls)
			if err != nil {
				t.Fatalf("hook never invoked qakit: %v\n%s", err, out)
			}
			want := tc.call
			if want == "" {
				want = "verify"
			}
			if !strings.Contains(string(raw), want) {
				t.Fatalf("expected the hook to run `qakit %s`, called: %s", want, raw)
			}
		})
	}
}
