package engine

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/pyenv"
)

// StackDetection is the preset qakit proposes for a repository together with
// the evidence it used. An empty Preset means nothing recognizable was found
// and the caller should keep its default.
type StackDetection struct {
	Preset  string   `json:"preset"`
	Signals []string `json:"signals,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// playwrightConfigs lists the Playwright configuration filenames, in the order
// they are checked.
var playwrightConfigs = []string{
	"playwright.config.ts",
	"playwright.config.mts",
	"playwright.config.cts",
	"playwright.config.js",
	"playwright.config.mjs",
	"playwright.config.cjs",
}

// vitestConfigs lists the Vitest configuration filenames, in the order they are
// checked.
var vitestConfigs = []string{
	"vitest.config.ts",
	"vitest.config.mts",
	"vitest.config.cts",
	"vitest.config.js",
	"vitest.config.mjs",
	"vitest.config.cjs",
}

func firstExistingFile(dir string, names []string) string {
	for _, name := range names {
		if fileExists(filepath.Join(dir, name)) {
			return name
		}
	}
	return ""
}

// pythonStrongMarkers identify a Python project ahead of package.json, in the
// order they are cited; pythonWeakMarkers only count when package.json
// proposed nothing.
var (
	pythonStrongMarkers = []string{"pyproject.toml", "uv.lock", "poetry.lock", "Pipfile", "setup.py", "setup.cfg", "tox.ini", "pytest.ini"}
	pythonWeakMarkers   = []string{"requirements.txt", "requirements-dev.txt"}
)

// detectPython proposes python-pytest when dir contains any of markers,
// citing every marker found and noting how qakit verify will run the tools.
func detectPython(dir string, det *StackDetection, markers []string) bool {
	var found []string
	for _, name := range markers {
		if fileExists(filepath.Join(dir, name)) {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return false
	}
	det.Preset = "python-pytest"
	// A Python project that depends on Playwright is an E2E suite, not a plain
	// API/pytest one.
	if hasPythonPlaywrightMarker(dir) {
		det.Preset = "python-playwright"
	}
	det.Signals = append(det.Signals, found...)
	switch pyenv.LockfileManager(dir) {
	case pyenv.KindUV:
		det.Notes = append(det.Notes, "uv.lock found: qakit verify runs ruff, mypy, and pytest through `uv run --frozen --all-extras`")
	case pyenv.KindPoetry:
		det.Notes = append(det.Notes, "poetry.lock found: qakit verify runs ruff, mypy, and pytest through `poetry run`")
	}
	return true
}

// hasPythonPlaywrightMarker reports whether a Python dependency file names
// playwright, which turns the python-pytest suggestion into python-playwright.
func hasPythonPlaywrightMarker(dir string) bool {
	for _, name := range []string{"pyproject.toml", "requirements.txt", "requirements-dev.txt"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(string(raw)), "playwright") {
			return true
		}
	}
	return false
}

// packageJSON is the slice of package.json the detector reads.
type packageJSON struct {
	Dependencies     map[string]string `json:"dependencies"`
	DevDependencies  map[string]string `json:"devDependencies"`
	PeerDependencies map[string]string `json:"peerDependencies"`
	Scripts          map[string]string `json:"scripts"`
	Bin              json.RawMessage   `json:"bin"`
}

// has reports whether any dependency block lists dep.
func (p packageJSON) has(dep string) bool {
	for _, block := range []map[string]string{p.Dependencies, p.DevDependencies, p.PeerDependencies} {
		if _, ok := block[dep]; ok {
			return true
		}
	}
	return false
}

// runsScript reports whether any npm script command mentions needle.
func (p packageJSON) runsScript(needle string) bool {
	for _, command := range p.Scripts {
		if strings.Contains(command, needle) {
			return true
		}
	}
	return false
}

// hasTSBin reports whether the bin field points at a TypeScript entry point,
// which is what the qa-tooling preset scaffolds.
func (p packageJSON) hasTSBin() bool {
	if len(p.Bin) == 0 || string(p.Bin) == "null" {
		return false
	}
	var single string
	if err := json.Unmarshal(p.Bin, &single); err == nil {
		return strings.HasSuffix(single, ".ts")
	}
	var multi map[string]string
	if err := json.Unmarshal(p.Bin, &multi); err == nil {
		for _, target := range multi {
			if strings.HasSuffix(target, ".ts") {
				return true
			}
		}
	}
	return false
}

// DetectStack proposes a preset for dir from the files the repository already
// contains: Playwright configs, go.mod, and package.json dependencies/scripts.
// It never fails — unreadable input is reported in Notes — and it only reads a
// handful of well-known paths, so node_modules is never walked.
//
// Precedence: Playwright config, then go.mod, then JVM build files (pom.xml,
// build.gradle), then .NET project files (*.csproj/*.sln), then Python project
// files (pyproject.toml, uv.lock, poetry.lock, Pipfile, setup.py, setup.cfg,
// tox.ini, pytest.ini — with a playwright dependency suggesting python-playwright),
// then package.json tooling (pact > k6 > evals > playwright dep > qa-tooling bin
// > vitest > node --test), then requirements*.txt.
func DetectStack(dir string) StackDetection {
	det := StackDetection{}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	// An explicit e2e config is the strongest signal: the repository already
	// declares a Playwright suite.
	for _, name := range playwrightConfigs {
		if fileExists(filepath.Join(dir, name)) {
			det.Preset = "web-e2e"
			det.Signals = append(det.Signals, name)
			appendSecondaryStackNotes(dir, &det, "web-e2e")
			return det
		}
	}

	if fileExists(filepath.Join(dir, "go.mod")) {
		det.Preset = "go-api"
		det.Signals = append(det.Signals, "go.mod")
		appendSecondaryStackNotes(dir, &det, "go-api")
		return det
	}

	// JVM build files propose java-playwright when Playwright is declared,
	// otherwise java-junit (Maven or Gradle).
	if name := firstExistingFile(dir, []string{"pom.xml", "build.gradle.kts", "build.gradle"}); name != "" {
		det.Preset = "java-junit"
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err == nil &&
			strings.Contains(strings.ToLower(string(raw)), "playwright") {
			det.Preset = "java-playwright"
		}
		det.Signals = append(det.Signals, name)
		return det
	}

	// .NET project/solution files propose dotnet-playwright.
	if len(globMatches(dir, "*.csproj")) > 0 || len(globMatches(dir, "*.sln")) > 0 {
		det.Preset = "dotnet-playwright"
		det.Signals = append(det.Signals, "*.csproj / *.sln")
		return det
	}

	if detectPython(dir, &det, pythonStrongMarkers) {
		appendSecondaryStackNotes(dir, &det, "python-pytest")
		return det
	}

	pkg, ok := loadPackageJSONFile(dir, &det, "package.json")

	switch {
	case ok && pkg.has("@pact-foundation/pact"):
		det.Preset = "pact"
		det.Signals = append(det.Signals, "package.json: @pact-foundation/pact")
	case len(globMatches(dir, "tests/consumer/*.pact.test.ts")) > 0:
		det.Preset = "pact"
		det.Signals = append(det.Signals, "tests/consumer/*.pact.test.ts")
	case ok && (pkg.has("@types/k6") || pkg.has("k6")):
		det.Preset = "perf-k6"
		det.Signals = append(det.Signals, "package.json: k6 tooling")
	case ok && pkg.runsScript("k6 run"):
		det.Preset = "perf-k6"
		det.Signals = append(det.Signals, "package.json: k6 run script")
	case dirExists(filepath.Join(dir, "k6")) && containsTSFiles(filepath.Join(dir, "k6")):
		det.Preset = "perf-k6"
		det.Signals = append(det.Signals, "k6/ scenarios")
	case ok && (pkg.has("webdriverio") || pkg.has("appium")):
		det.Preset = "mobile-e2e"
		det.Signals = append(det.Signals, "package.json: webdriverio/appium")
	case len(globMatches(dir, "flows/*.yaml")) > 0 || dirExists(filepath.Join(dir, ".maestro")):
		det.Preset = "mobile-e2e"
		det.Signals = append(det.Signals, "Maestro flows/ or .maestro/")
	case len(globMatches(dir, "datasets/*.jsonl")) > 0:
		det.Preset = "llm-evals"
		det.Signals = append(det.Signals, "datasets/*.jsonl")
	case len(globMatches(dir, "tests/*.eval.test.ts"))+len(globMatches(dir, "tests/evals/*.ts")) > 0:
		det.Preset = "llm-evals"
		det.Signals = append(det.Signals, "eval test files")
	case ok && pkg.has("cheerio"):
		det.Preset = "web-scraping"
		det.Signals = append(det.Signals, "package.json: cheerio")
	case ok && pkg.has("@playwright/test"):
		det.Preset = "web-e2e"
		det.Signals = append(det.Signals, "package.json: @playwright/test")
	case fileExists(filepath.Join(dir, "src", "bin.ts")) || (ok && pkg.hasTSBin()):
		det.Preset = "qa-tooling"
		det.Signals = append(det.Signals, "TypeScript bin entry point")
	case ok && pkg.has("vitest"):
		det.Preset = "vitest"
		det.Signals = append(det.Signals, "package.json: vitest")
	case firstExistingFile(dir, vitestConfigs) != "":
		det.Preset = "vitest"
		det.Signals = append(det.Signals, firstExistingFile(dir, vitestConfigs))
	case ok && pkg.runsScript("node --test"):
		det.Preset = "api-only"
		det.Signals = append(det.Signals, `package.json: "node --test" script`)
	case ok && pkg.has("zod"):
		det.Preset = "api-only"
		det.Signals = append(det.Signals, "package.json: zod")
	}

	// requirements*.txt alone is weak evidence (Node repositories keep one for
	// docs tooling), so it only counts when package.json proposed nothing.
	if det.Preset == "" && detectPython(dir, &det, pythonWeakMarkers) {
		return det
	}

	if det.Preset == "" {
		if ok {
			det.Notes = append(det.Notes, "package.json declares no QA test tooling; keeping the default preset")
		} else {
			det.Notes = append(det.Notes, "no package.json, go.mod, Python project files (pyproject.toml, requirements.txt, ...), or Playwright config found; keeping the default preset")
		}
	}
	return det
}

// loadPackageJSONFile parses package.json. It returns false (with a note) when
// the file is missing, unreadable, or not valid JSON.
func loadPackageJSONFile(dir string, det *StackDetection, name string) (packageJSON, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		if !os.IsNotExist(err) {
			det.Notes = append(det.Notes, "cannot read "+name+"; keeping the default preset")
		}
		return packageJSON{}, false
	}
	var pkg packageJSON
	if err := json.Unmarshal(raw, &pkg); err != nil {
		det.Notes = append(det.Notes, name+" is not valid JSON (dependency detection skipped)")
		return packageJSON{}, false
	}
	return pkg, true
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// appendSecondaryStackNotes notes additional language/stack markers present at
// the repository root (e.g. a Go backend alongside a Playwright E2E suite) so
// polyglot repositories get a hint about --dir or explicit --preset choices
// without changing the primary preset precedence.
func appendSecondaryStackNotes(dir string, det *StackDetection, primary string) {
	var others []string
	if primary != "go-api" && fileExists(filepath.Join(dir, "go.mod")) {
		others = append(others, "go.mod (go-api)")
	}
	if primary != "python-pytest" {
		for _, m := range pythonStrongMarkers {
			if fileExists(filepath.Join(dir, m)) {
				others = append(others, m+" (python-pytest)")
				break
			}
		}
	}
	if primary != "web-e2e" && fileExists(filepath.Join(dir, "package.json")) {
		others = append(others, "package.json (Node/TS)")
	}
	if len(others) > 0 {
		det.Notes = append(det.Notes, "additional stack markers found at root: "+strings.Join(others, ", ")+" (use --preset to pick another or --dir for subdirectories)")
	}
}

// containsTSFiles reports whether dir holds at least one TypeScript file,
// stopping at the first hit so the walk stays cheap.
func containsTSFiles(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".ts") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// globMatches returns the paths matching pattern relative to dir. filepath.Glob
// does not support "**", so callers pass explicit depths.
func globMatches(dir, pattern string) []string {
	matches, err := fs.Glob(os.DirFS(dir), filepath.ToSlash(pattern))
	if err != nil {
		return nil
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = filepath.Join(dir, filepath.FromSlash(m))
	}
	return out
}
