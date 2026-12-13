package pyenv

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func touch(t *testing.T, dir, rel string) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func lookPath(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(found, name) {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func wantVenvPython(dir, venv string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, venv, "Scripts", "python.exe")
	}
	return filepath.Join(dir, venv, "bin", "python")
}

func venvRel(venv string) string {
	if runtime.GOOS == "windows" {
		return venv + "/Scripts/python.exe"
	}
	return venv + "/bin/python"
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name     string
		files    []string
		onPath   []string
		wantKind Kind
		wantCmd  func(dir string) []string
	}{
		{"uv lockfile with uv", []string{"uv.lock"}, []string{"uv"}, KindUV,
			func(string) []string { return []string{"uv", "run", "--frozen", "--all-extras", "ruff", "check", "."} }},
		{"poetry lockfile with poetry", []string{"poetry.lock"}, []string{"poetry"}, KindPoetry,
			func(string) []string { return []string{"poetry", "run", "ruff", "check", "."} }},
		{"uv wins over poetry", []string{"uv.lock", "poetry.lock"}, []string{"uv", "poetry"}, KindUV,
			func(string) []string { return []string{"uv", "run", "--frozen", "--all-extras", "ruff", "check", "."} }},
		{"uv lockfile without uv falls back to .venv", []string{"uv.lock", venvRel(".venv")}, nil, KindVenv,
			func(dir string) []string { return []string{wantVenvPython(dir, ".venv"), "-m", "ruff", "check", "."} }},
		{"plain venv dir", []string{venvRel("venv")}, nil, KindVenv,
			func(dir string) []string { return []string{wantVenvPython(dir, "venv"), "-m", "ruff", "check", "."} }},
		{"nothing detected", nil, []string{"uv"}, KindSystem,
			func(string) []string { return []string{"ruff", "check", "."} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range tc.files {
				touch(t, dir, f)
			}
			r := Detect(dir, lookPath(tc.onPath...))
			if r.Kind != tc.wantKind {
				t.Fatalf("Kind = %q, want %q", r.Kind, tc.wantKind)
			}
			got := r.Wrap([]string{"ruff", "check", "."})
			if want := tc.wantCmd(dir); !slices.Equal(got, want) {
				t.Fatalf("Wrap = %q, want %q", got, want)
			}
		})
	}
}

func TestLockfileManager(t *testing.T) {
	dir := t.TempDir()
	if got := LockfileManager(dir); got != "" {
		t.Fatalf("empty dir: %q", got)
	}
	touch(t, dir, "poetry.lock")
	if got := LockfileManager(dir); got != KindPoetry {
		t.Fatalf("poetry.lock: %q", got)
	}
	touch(t, dir, "uv.lock")
	if got := LockfileManager(dir); got != KindUV {
		t.Fatalf("uv.lock + poetry.lock: %q", got)
	}
}

func TestWrapDoesNotAliasInput(t *testing.T) {
	r := Runner{Kind: KindUV, Prefix: make([]string, 4, 10)}
	copy(r.Prefix, []string{"uv", "run", "--frozen", "--all-extras"})
	a := r.Wrap([]string{"ruff"})
	b := r.Wrap([]string{"mypy"})
	if a[4] != "ruff" || b[4] != "mypy" {
		t.Fatalf("Wrap results alias each other: %q %q", a, b)
	}
}

func TestVenvPython3FallbackOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	touch(t, dir, filepath.Join(".venv", "bin", "python3"))
	r := Detect(dir, lookPath())
	if r.Kind != KindVenv || len(r.Prefix) < 1 || !strings.HasSuffix(r.Prefix[0], filepath.Join(".venv", "bin", "python3")) {
		t.Fatalf("expected .venv/bin/python3 fallback, got %+v", r)
	}
}
