// Package pyenv detects how a Python project runs its tools: through uv,
// Poetry, a local virtual environment, or whatever is on PATH. verify and
// doctor share it so gates and requirements follow the same rules.
package pyenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Kind names the environment a Python project's tools run in.
type Kind string

const (
	KindUV     Kind = "uv"
	KindPoetry Kind = "poetry"
	KindVenv   Kind = "venv"
	KindSystem Kind = "system"
)

// venvDirs are the local virtual environments checked, in order.
var venvDirs = []string{".venv", "venv"}

// Runner runs Python tools in the detected environment.
type Runner struct {
	Kind Kind
	// Prefix is prepended to a tool command ("ruff check ."): empty for the
	// system environment.
	Prefix []string
}

// Wrap returns cmd prefixed for this runner. A venv runs the tool as a module
// of its interpreter ("<venv>/bin/python -m ruff check ."), which works for
// ruff, mypy, and pytest alike.
func (r Runner) Wrap(cmd []string) []string {
	out := make([]string, 0, len(r.Prefix)+len(cmd))
	out = append(out, r.Prefix...)
	return append(out, cmd...)
}

// LockfileManager returns the manager whose lockfile dir contains (uv.lock
// wins over poetry.lock), or "" when there is none. It does not look at PATH:
// doctor uses it to require the manager the project is locked with.
func LockfileManager(dir string) Kind {
	switch {
	case isFile(filepath.Join(dir, "uv.lock")):
		return KindUV
	case isFile(filepath.Join(dir, "poetry.lock")):
		return KindPoetry
	}
	return ""
}

// Detect picks the runner for dir: the lockfile's manager when it is on PATH,
// otherwise a local .venv/venv interpreter, otherwise the system PATH.
// lookPath defaults to exec.LookPath. `uv run --frozen` never rewrites uv.lock
// during a verify run, and --all-extras installs dev tools declared as an
// optional extra ([project.optional-dependencies] dev, as the qakit template
// does) as well as in the default [dependency-groups].
func Detect(dir string, lookPath func(string) (string, error)) Runner {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	switch LockfileManager(dir) {
	case KindUV:
		if _, err := lookPath("uv"); err == nil {
			return Runner{Kind: KindUV, Prefix: []string{"uv", "run", "--frozen", "--all-extras"}}
		}
	case KindPoetry:
		if _, err := lookPath("poetry"); err == nil {
			return Runner{Kind: KindPoetry, Prefix: []string{"poetry", "run"}}
		}
	}
	for _, venv := range venvDirs {
		if py := venvPython(dir, venv); isFile(py) {
			return Runner{Kind: KindVenv, Prefix: []string{py, "-m"}}
		}
	}
	return Runner{Kind: KindSystem}
}

// venvPython returns the absolute interpreter path of venv inside dir, so the
// command works whatever the gate's working directory is.
func venvPython(dir, venv string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, venv, "Scripts", "python.exe")
	}
	py := filepath.Join(dir, venv, "bin", "python")
	if isFile(py) {
		return py
	}
	if py3 := filepath.Join(dir, venv, "bin", "python3"); isFile(py3) {
		return py3
	}
	return py
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
