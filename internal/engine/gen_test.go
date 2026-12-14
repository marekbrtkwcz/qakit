package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func genTestRepo(t *testing.T, preset string, modules []string) string {
	t.Helper()
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        preset,
		Adapters:      []string{"agy"},
		Modules:       modules,
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestGenTestPerPreset(t *testing.T) {
	cases := []struct {
		preset  string
		path    string
		wantSub []string
	}{
		{"web-e2e", "tests/api/login.spec.ts", []string{
			`from "../../src/fixtures/test.js"`, `test.describe("Login"`, `test("login"`, "test.setTimeout(30_000)",
		}},
		{"api-only", "tests/api/login.api.test.ts", []string{
			`from "../../config/env.ts"`, `describe("Login API"`, "apiBaseUrl",
		}},
		{"vitest", "tests/unit/login_flow.test.ts", []string{
			`from "vitest"`, `it("login flow"`,
		}},
		{"python-pytest", "tests/test_login_flow.py", []string{
			"from tests.http_mocks import route", "def test_login_flow(",
		}},
		{"go-api", "internal/auth/login_flow_test.go", []string{
			"package auth_test", "func TestLoginFlow(t *testing.T)",
		}},
	}
	for _, c := range cases {
		dir := genTestRepo(t, c.preset, nil)
		res, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: c.path})
		if err != nil {
			t.Fatalf("%s: %v", c.preset, err)
		}
		if res.Action != ActionCreate || res.Path != c.path {
			t.Fatalf("%s: unexpected result %+v", c.preset, res)
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c.path)))
		if err != nil {
			t.Fatalf("%s: read generated file: %v", c.preset, err)
		}
		for _, want := range c.wantSub {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: generated file is missing %q:\n%s", c.preset, want, data)
			}
		}
	}
}

func TestGenTestCorrelationHeadersWithCiDiagnostics(t *testing.T) {
	dir := genTestRepo(t, "web-e2e", []string{"ci-diagnostics"})
	// The helper file must exist on disk to be imported.
	if err := os.MkdirAll(filepath.Join(dir, "tests", "fixtures"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tests", "fixtures", "diagnostics.ts"), []byte("export {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/api/login.spec.ts"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "tests", "api", "login.spec.ts"))
	if !strings.Contains(string(data), "newCorrelationHeaders") || !strings.Contains(string(data), "../fixtures/diagnostics.js") {
		t.Fatalf("ci-diagnostics template must import and use the correlation helper:\n%s", data)
	}
	if res.TestName != "login" {
		t.Fatalf("test name must derive from the file name, got %q", res.TestName)
	}
}

func TestGenTestGuards(t *testing.T) {
	dir := genTestRepo(t, "web-e2e", nil)

	// Existing file is not overwritten without --force.
	if _, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/a.spec.ts"}); err != nil {
		t.Fatal(err)
	}
	res, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/a.spec.ts"})
	if err != nil || res.Action != ActionSkipExists {
		t.Fatalf("expected skip-exists without force, got %+v err=%v", res, err)
	}
	if _, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/a.spec.ts", Force: true}); err != nil {
		t.Fatalf("force must overwrite: %v", err)
	}

	// Dry-run writes nothing.
	res, err = Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/dry.spec.ts", DryRun: true})
	if err != nil || !res.DryRun || res.Action != ActionCreate {
		t.Fatalf("dry-run result: %+v err=%v", res, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "tests", "dry.spec.ts")); !os.IsNotExist(statErr) {
		t.Fatal("dry-run must not write the file")
	}

	// Path must stay inside the repository.
	for _, p := range []string{"../evil.spec.ts", "/abs/evil.spec.ts", ""} {
		if _, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: p}); err == nil {
			t.Errorf("path %q must be rejected", p)
		}
	}
	// Wrong suffix for the preset.
	if _, err := Gen(GenOptions{Dir: dir, Kind: "test", Path: "tests/readme.md"}); err == nil {
		t.Error("non-test suffix must be rejected")
	}
	// Unsupported kind and preset.
	if _, err := Gen(GenOptions{Dir: dir, Kind: "page", Path: "tests/a.spec.ts"}); err == nil {
		t.Error("kind=page must be rejected")
	}
	overlay := genTestRepo(t, "ai-overlay", nil)
	if _, err := Gen(GenOptions{Dir: overlay, Kind: "test", Path: "tests/a.spec.ts"}); err == nil {
		t.Error("ai-overlay preset has no test template and must be rejected")
	}
	// Missing manifest.
	if _, err := Gen(GenOptions{Dir: t.TempDir(), Kind: "test", Path: "tests/a.spec.ts"}); err == nil {
		t.Error("missing .qakit.json must be an error")
	}
}
