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
		{"web-scraping", "tests/extractor_extra.test.ts", []string{
			`from "node:test"`, `from "../src/extractor.ts"`, `test("extractor extra"`,
		}},
		{"mobile-e2e", "tests/mobile/login.spec.ts", []string{
			`from "@wdio/globals"`, `from "../../src/screens/HomeScreen.js"`, `describe("Login"`,
		}},
		{"llm-evals", "tests/login.eval.test.ts", []string{
			`from "vitest"`, `from "../src/graders/deterministic.js"`, "gradeDeterministic",
		}},
		{"pact", "tests/consumer/login.pact.test.ts", []string{
			"PactV3", `from "vitest"`, `from "../../src/client.js"`, `path: "/login-pact"`,
		}},
		{"java-junit", "src/test/java/com/example/qa/LoginTest.java", []string{
			"class LoginTest", "void loginTest()", "assertEquals",
		}},
		{"java-playwright", "src/test/java/com/example/qa/LoginTest.java", []string{
			"Playwright.create()", "hasText(\"LoginTest\")",
		}},
		{"dotnet-playwright", "Tests/LoginTests.cs", []string{
			"public class LoginTests", "ToHaveTextAsync(\"LoginTests\")",
		}},
		{"python-playwright", "tests/test_login.py", []string{
			"from playwright.sync_api import Page, expect", "def test_login(", "expect(page.get_by_role",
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

func TestGenPageFixtureData(t *testing.T) {
	dir := genTestRepo(t, "web-e2e", nil)

	// page: derived path src/pages/LoginPage.ts, PascalCase enforced.
	res, err := Gen(GenOptions{Dir: dir, Kind: "page", Path: "LoginPage"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "src/pages/LoginPage.ts" || res.Kind != "page" {
		t.Fatalf("unexpected page result: %+v", res)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "src", "pages", "LoginPage.ts"))
	if !strings.Contains(string(data), "export class LoginPage") || !strings.Contains(string(data), `page.goto("/login")`) || !strings.Contains(string(data), "loginHeading") {
		t.Fatalf("page template wrong:\n%s", data)
	}
	if _, err := Gen(GenOptions{Dir: dir, Kind: "page", Path: "login-page"}); err == nil {
		t.Fatal("non-PascalCase page name must be rejected")
	}

	// fixture: explicit .ts path.
	res, err = Gen(GenOptions{Dir: dir, Kind: "fixture", Path: "tests/fixtures/api.ts"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "tests", "fixtures", "api.ts"))
	if !strings.Contains(string(data), "base.extend") || !strings.Contains(string(data), `export { expect }`) {
		t.Fatalf("fixture template wrong:\n%s", data)
	}

	// data: deterministic JSON, same seed => identical bytes.
	res, err = Gen(GenOptions{Dir: dir, Kind: "data", Path: "tests/data/users.json", Seed: 42, Count: 5})
	if err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "tests", "data", "users.json"))
	if !strings.Contains(string(first), `"email"`) || !strings.HasPrefix(string(first), "[") {
		t.Fatalf("data template must be a JSON array:\n%s", first)
	}
	if err := os.Remove(filepath.Join(dir, "tests", "data", "users.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Gen(GenOptions{Dir: dir, Kind: "data", Path: "tests/data/users.json", Seed: 42, Count: 5}); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(dir, "tests", "data", "users.json"))
	if string(first) != string(second) {
		t.Fatal("same seed must produce byte-identical data")
	}
	if _, err := Gen(GenOptions{Dir: dir, Kind: "data", Path: "tests/data/users.txt", Seed: 1}); err == nil {
		t.Fatal("data target must be .json")
	}

	// page/fixture are web-e2e only.
	other := genTestRepo(t, "vitest", nil)
	if _, err := Gen(GenOptions{Dir: other, Kind: "page", Path: "LoginPage"}); err == nil {
		t.Fatal("gen page on vitest must be rejected")
	}
}

func TestGenScreenMobileE2E(t *testing.T) {
	dir := genTestRepo(t, "mobile-e2e", nil)
	res, err := Gen(GenOptions{Dir: dir, Kind: "screen", Path: "LoginScreen"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "src/screens/LoginScreen.ts" || res.Kind != "screen" {
		t.Fatalf("unexpected screen result: %+v", res)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "src", "screens", "LoginScreen.ts"))
	for _, want := range []string{"export class LoginScreen", `$("~login-title")`, "waitForDisplayed", "export const login = new LoginScreen();"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("screen template is missing %q:\n%s", want, data)
		}
	}
	if _, err := Gen(GenOptions{Dir: dir, Kind: "screen", Path: "login-screen"}); err == nil {
		t.Fatal("non-PascalCase screen name must be rejected")
	}
	// screen is mobile-e2e only.
	web := genTestRepo(t, "web-e2e", nil)
	if _, err := Gen(GenOptions{Dir: web, Kind: "screen", Path: "LoginScreen"}); err == nil {
		t.Fatal("gen screen on web-e2e must be rejected")
	}
}
