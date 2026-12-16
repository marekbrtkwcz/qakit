package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStackFile creates rel inside dir with content, creating parents.
func writeStackFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// TestDetectStack covers the preset proposal `qakit init` makes from the files
// a repository already contains.
func TestDetectStack(t *testing.T) {
	tests := []struct {
		name       string
		files      map[string]string
		wantPreset string
		wantSignal string
		wantNote   string
	}{
		{
			name:       "go module",
			files:      map[string]string{"go.mod": "module example.com/acme\n\ngo 1.24\n"},
			wantPreset: "go-api",
			wantSignal: "go.mod",
		},
		{
			name:       "python pyproject.toml",
			files:      map[string]string{"pyproject.toml": "[project]\nname = \"acme\"\n"},
			wantPreset: "python-pytest",
			wantSignal: "pyproject.toml",
		},
		{
			name:       "python pytest.ini",
			files:      map[string]string{"pytest.ini": "[pytest]\n"},
			wantPreset: "python-pytest",
			wantSignal: "pytest.ini",
		},
		{
			name:       "playwright config file",
			files:      map[string]string{"playwright.config.ts": "export default {};\n"},
			wantPreset: "web-e2e",
			wantSignal: "playwright.config.ts",
		},
		{
			name:       "playwright dev dependency only",
			files:      map[string]string{"package.json": `{"devDependencies":{"@playwright/test":"^1.45.0"}}`},
			wantPreset: "web-e2e",
			wantSignal: "@playwright/test",
		},
		{
			name:       "vitest",
			files:      map[string]string{"package.json": `{"devDependencies":{"vitest":"^3.1.0"}}`},
			wantPreset: "vitest",
			wantSignal: "vitest",
		},
		{
			// Pact is a vitest project underneath: the contract suite must win.
			name:       "pact over vitest",
			files:      map[string]string{"package.json": `{"devDependencies":{"vitest":"^3.1.0","@pact-foundation/pact":"^13.2.0"}}`},
			wantPreset: "pact",
			wantSignal: "@pact-foundation/pact",
		},
		{
			name:       "pact consumer tests without package.json",
			files:      map[string]string{"tests/consumer/health.pact.test.ts": "export {};\n"},
			wantPreset: "pact",
			wantSignal: "tests/consumer",
		},
		{
			name:       "appium/webdriverio dependency",
			files:      map[string]string{"package.json": `{"devDependencies":{"webdriverio":"^9.0.0","appium":"^3.0.0"}}`},
			wantPreset: "mobile-e2e",
			wantSignal: "webdriverio/appium",
		},
		{
			name:       "maestro flows",
			files:      map[string]string{"flows/smoke.yaml": "appId: com.example.app\n---\n- launchApp\n"},
			wantPreset: "mobile-e2e",
			wantSignal: "Maestro",
		},
		{
			name:       "k6 types dependency",
			files:      map[string]string{"package.json": `{"devDependencies":{"@types/k6":"^1.0.0"}}`},
			wantPreset: "perf-k6",
			wantSignal: "k6",
		},
		{
			name:       "k6 scenarios directory",
			files:      map[string]string{"k6/scenarios/checkout.ts": "export default function () {}\n"},
			wantPreset: "perf-k6",
			wantSignal: "k6/ scenarios",
		},
		{
			name:       "eval dataset",
			files:      map[string]string{"datasets/smoke.jsonl": "{\"id\":\"x\"}\n"},
			wantPreset: "llm-evals",
			wantSignal: "datasets/*.jsonl",
		},
		{
			name:       "typescript cli entry point",
			files:      map[string]string{"src/bin.ts": "#!/usr/bin/env node\n"},
			wantPreset: "qa-tooling",
			wantSignal: "bin",
		},
		{
			name:       "node test runner script",
			files:      map[string]string{"package.json": `{"scripts":{"test":"node --test \"tests/**/*.test.ts\""}}`},
			wantPreset: "api-only",
			wantSignal: "node --test",
		},
		{
			// Documented precedence: an explicit e2e config outranks go.mod.
			name: "playwright config outranks go.mod",
			files: map[string]string{
				"go.mod":               "module example.com/acme\n",
				"playwright.config.ts": "export default {};\n",
			},
			wantPreset: "web-e2e",
			wantSignal: "playwright.config.ts",
		},
		{
			name:       "python uv.lock",
			files:      map[string]string{"uv.lock": "version = 1\n"},
			wantPreset: "python-pytest",
			wantSignal: "uv.lock",
			wantNote:   "uv run --frozen",
		},
		{
			name:       "python poetry.lock",
			files:      map[string]string{"poetry.lock": "# poetry\n"},
			wantPreset: "python-pytest",
			wantSignal: "poetry.lock",
			wantNote:   "poetry run",
		},
		{
			name:       "python Pipfile",
			files:      map[string]string{"Pipfile": "[packages]\n"},
			wantPreset: "python-pytest",
			wantSignal: "Pipfile",
		},
		{
			name:       "python setup.py",
			files:      map[string]string{"setup.py": "from setuptools import setup\nsetup()\n"},
			wantPreset: "python-pytest",
			wantSignal: "setup.py",
		},
		{
			name:       "python setup.cfg",
			files:      map[string]string{"setup.cfg": "[metadata]\nname = acme\n"},
			wantPreset: "python-pytest",
			wantSignal: "setup.cfg",
		},
		{
			name:       "python tox.ini",
			files:      map[string]string{"tox.ini": "[tox]\n"},
			wantPreset: "python-pytest",
			wantSignal: "tox.ini",
		},
		{
			name:       "python requirements.txt alone",
			files:      map[string]string{"requirements.txt": "httpx\n"},
			wantPreset: "python-pytest",
			wantSignal: "requirements.txt",
		},
		{
			name:       "python requirements-dev.txt alone",
			files:      map[string]string{"requirements-dev.txt": "pytest\n"},
			wantPreset: "python-pytest",
			wantSignal: "requirements-dev.txt",
		},
		{
			name: "requirements.txt does not override Node test tooling",
			files: map[string]string{
				"requirements.txt": "mkdocs\n",
				"package.json":     `{"devDependencies":{"vitest":"^3.0.0"}}`,
			},
			wantPreset: "vitest",
			wantSignal: "package.json: vitest",
		},
		{
			name: "pyproject.toml signals are all cited",
			files: map[string]string{
				"pyproject.toml": "[project]\nname = \"acme\"\n",
				"uv.lock":        "version = 1\n",
			},
			wantPreset: "python-pytest",
			wantSignal: "pyproject.toml | uv.lock",
		},
		{
			name:       "vitest.config.js reports actual filename",
			files:      map[string]string{"vitest.config.js": "export default {};\n"},
			wantPreset: "vitest",
			wantSignal: "vitest.config.js",
		},
		{
			name:       "vitest.config.mts is detected",
			files:      map[string]string{"vitest.config.mts": "export default {};\n"},
			wantPreset: "vitest",
			wantSignal: "vitest.config.mts",
		},
		{
			name: "polyglot repo notes additional stacks",
			files: map[string]string{
				"playwright.config.ts": "export default {};\n",
				"go.mod":               "module example.com/app\n",
			},
			wantPreset: "web-e2e",
			wantSignal: "playwright.config.ts",
			wantNote:   "go.mod (go-api)",
		},
		{
			name:     "empty repository keeps the default",
			files:    nil,
			wantNote: "no package.json, go.mod, Python project files",
		},
		{
			name:     "package.json without test tooling",
			files:    map[string]string{"package.json": `{"dependencies":{"left-pad":"^1.0.0"}}`},
			wantNote: "no QA test tooling",
		},
		{
			name:     "invalid package.json is reported, not fatal",
			files:    map[string]string{"package.json": `{not json`},
			wantNote: "not valid JSON",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, content := range tt.files {
				writeStackFile(t, dir, rel, content)
			}

			det := DetectStack(dir)
			if det.Preset != tt.wantPreset {
				t.Fatalf("preset = %q, want %q (signals %v, notes %v)", det.Preset, tt.wantPreset, det.Signals, det.Notes)
			}
			if tt.wantSignal != "" {
				joined := strings.Join(det.Signals, " | ")
				if !strings.Contains(joined, tt.wantSignal) {
					t.Fatalf("expected a signal mentioning %q, got %v", tt.wantSignal, det.Signals)
				}
			}
			if tt.wantNote != "" {
				joined := strings.Join(det.Notes, " | ")
				if !strings.Contains(joined, tt.wantNote) {
					t.Fatalf("expected a note mentioning %q, got %v", tt.wantNote, det.Notes)
				}
			}
			if tt.wantPreset != "" && len(det.Signals) == 0 {
				t.Fatalf("a proposed preset must cite evidence, got none")
			}
		})
	}
}

// Detection reads well-known paths only: a node_modules tree must never change
// the answer, and it must not be walked for k6 evidence either.
func TestDetectStackIgnoresNodeModules(t *testing.T) {
	dir := t.TempDir()
	writeStackFile(t, dir, "node_modules/vitest/package.json", `{"name":"vitest"}`)
	writeStackFile(t, dir, "node_modules/k6/foo.ts", "export {};\n")

	if det := DetectStack(dir); det.Preset != "" {
		t.Fatalf("node_modules must not drive detection, got %+v", det)
	}
}

func TestDetectStackJavaJUnitVsJavaPlaywright(t *testing.T) {
	junitDir := t.TempDir()
	writeStackFile(t, junitDir, "pom.xml", `<project><dependencies><dependency><artifactId>rest-assured</artifactId></dependency></dependencies></project>`)
	if det := DetectStack(junitDir); det.Preset != "java-junit" {
		t.Fatalf("plain pom.xml should detect java-junit, got %+v", det)
	}

	pwDir := t.TempDir()
	writeStackFile(t, pwDir, "pom.xml", `<project><dependencies><dependency><groupId>com.microsoft.playwright</groupId><artifactId>playwright</artifactId></dependency></dependencies></project>`)
	if det := DetectStack(pwDir); det.Preset != "java-playwright" {
		t.Fatalf("pom.xml with playwright should detect java-playwright, got %+v", det)
	}
}
