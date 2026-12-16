package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// GenOptions configures the single-file generator (`qakit gen <kind> <target>`).
type GenOptions struct {
	Dir string
	// Kind is the artifact kind: test | page | fixture | data.
	Kind string
	// Path is the repository-relative target file for test/fixture/data
	// (e.g. tests/api/login.spec.ts). For kind=page the argument is the class
	// name and Path is derived as src/pages/<Name>.ts.
	Path string
	// Name optionally overrides the test title derived from the file name.
	Name string
	// Seed makes kind=data deterministic (default 1).
	Seed int64
	// Count is the number of records for kind=data (default 3).
	Count int
	// Force overwrites an existing target file.
	Force bool
	// DryRun renders the template without writing anything.
	DryRun bool
}

// GenResult summarizes a generated file.
type GenResult struct {
	Dir      string `json:"dir"`
	Preset   string `json:"preset"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Action   Action `json:"action"` // create | skip-exists
	TestName string `json:"testName"`
	Bytes    int    `json:"bytes,omitempty"`
	DryRun   bool   `json:"dryRun,omitempty"`
}

// genPresets lists the presets that ship a test template for `qakit gen test`.
var genPresets = map[string]bool{
	"web-e2e": true, "api-only": true, "vitest": true,
	"python-pytest": true, "go-api": true,
	"web-scraping": true, "mobile-e2e": true, "llm-evals": true, "pact": true,
	"java-junit": true, "java-playwright": true, "dotnet-playwright": true, "python-playwright": true,
}

// genKinds lists the supported artifact kinds.
var genKinds = map[string]bool{"test": true, "page": true, "fixture": true, "data": true, "screen": true}

// Gen renders one file following the active preset's conventions and writes it
// into the repository. The file is never tracked in .qakit.json — it is user
// code, not a managed qakit file.
func Gen(opts GenOptions) (GenResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if !genKinds[kind] {
		return GenResult{}, fmt.Errorf("gen: unsupported kind %q (supported: test, page, fixture, data, screen)", opts.Kind)
	}

	m, err := manifest.Load(dir)
	if err != nil {
		return GenResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	preset := strings.ToLower(strings.TrimSpace(m.Preset))

	rel, title, content, err := renderGenArtifact(kind, preset, opts, m.Modules, dir)
	if err != nil {
		return GenResult{}, err
	}

	res := GenResult{
		Dir:      dir,
		Preset:   m.Preset,
		Kind:     kind,
		Path:     rel,
		TestName: title,
		Bytes:    len(content),
		DryRun:   opts.DryRun,
	}

	target := filepath.Join(dir, filepath.FromSlash(rel))
	if _, statErr := os.Stat(target); statErr == nil && !opts.Force {
		res.Action = ActionSkipExists
		return res, nil
	}
	if opts.DryRun {
		res.Action = ActionCreate
		return res, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return GenResult{}, fmt.Errorf("create parent directory of %s: %w", rel, err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return GenResult{}, fmt.Errorf("write %s: %w", rel, err)
	}
	res.Action = ActionCreate
	return res, nil
}

// cleanGenPath validates that the target is a relative slash-separated path
// that stays inside the repository (no absolute paths, no "..").
func cleanGenPath(p string) (string, error) {
	s := filepath.ToSlash(strings.TrimSpace(p))
	if s == "" {
		return "", fmt.Errorf("gen: target path must not be empty")
	}
	if strings.HasPrefix(s, "/") || filepath.IsAbs(p) {
		return "", fmt.Errorf("gen: target path %q must be relative to the repository root", p)
	}
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("gen: target path %q must stay inside the repository", p)
	}
	return clean, nil
}

// validateGenSuffix requires the target file to carry the preset's test
// suffix, so a generated file is picked up by the runner and by audit.
func validateGenSuffix(preset, rel string) error {
	base := path.Base(rel)
	var ok bool
	switch preset {
	case "web-e2e":
		ok = strings.HasSuffix(base, ".spec.ts") || strings.HasSuffix(base, ".spec.js") ||
			strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js")
	case "api-only", "vitest":
		ok = strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js")
	case "python-pytest":
		ok = strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") ||
			strings.HasSuffix(base, "_test.py")
	case "go-api":
		ok = strings.HasSuffix(base, "_test.go")
	case "web-scraping":
		ok = strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js")
	case "mobile-e2e":
		ok = strings.HasSuffix(base, ".spec.ts") || strings.HasSuffix(base, ".spec.js") ||
			strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js")
	case "llm-evals", "pact":
		ok = strings.HasSuffix(base, ".test.ts") || strings.HasSuffix(base, ".test.js") ||
			strings.HasSuffix(base, ".spec.ts")
	case "java-junit", "java-playwright":
		ok = strings.HasSuffix(base, "Test.java")
	case "dotnet-playwright":
		ok = strings.HasSuffix(base, "Test.cs") || strings.HasSuffix(base, "Tests.cs")
	case "python-playwright":
		ok = strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") ||
			strings.HasSuffix(base, "_test.py")
	}
	if !ok {
		return fmt.Errorf("gen: %s test files must match the preset %q naming convention (got %q)", preset, preset, rel)
	}
	return nil
}

// titleFromFileName derives a human test title from the file base name:
// login.spec.ts -> "login", login_flow_test.go -> "login flow", test_login.py -> "login".
func titleFromFileName(rel string) string {
	base := path.Base(rel)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	for _, suf := range []string{".spec", ".test", ".api.test", "_test", ".api"} {
		base = strings.TrimSuffix(base, suf)
	}
	base = strings.TrimPrefix(base, "test_")
	base = strings.TrimSuffix(base, "_test")
	return strings.ReplaceAll(strings.ReplaceAll(base, "_", " "), "-", " ")
}

// suiteFromTitle capitalizes each word for a describe block / class name.
func suiteFromTitle(title string) string {
	words := strings.Fields(title)
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// relImport computes the ESM import specifier from the generated file to a
// repo-root-relative target, matching the preset's extension convention
// (web-e2e imports ".js", api-only imports ".ts").
func relImport(fromRel, toRel string, ext string) string {
	fromDir := path.Dir(fromRel)
	rel, err := filepath.Rel(filepath.FromSlash(fromDir), filepath.FromSlash(toRel))
	if err != nil {
		rel = toRel
	}
	spec := filepath.ToSlash(rel)
	if ext != "" {
		spec = strings.TrimSuffix(spec, filepath.Ext(spec)) + ext
	}
	if !strings.HasPrefix(spec, ".") {
		spec = "./" + spec
	}
	return spec
}

// renderTestTemplate builds the file content for one preset. hasModule
// reports whether a qakit module (e.g. ci-diagnostics) is attached, which
// adds the deterministic correlation-header helper to the template.
func renderTestTemplate(preset, rel, title, suite string, modules []string, dir string) (string, error) {
	hasModule := func(name string) bool {
		for _, m := range modules {
			if strings.EqualFold(strings.TrimSpace(m), name) {
				return true
			}
		}
		return false
	}
	fileExists := func(rootRel string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rootRel)))
		return err == nil
	}

	switch preset {
	case "web-e2e":
		fixture := relImport(rel, "src/fixtures/test.js", ".js")
		var b strings.Builder
		fmt.Fprintf(&b, "import { expect, test } from %q;\n", fixture)
		if hasModule("ci-diagnostics") && fileExists("tests/fixtures/diagnostics.ts") {
			diag := relImport(rel, "tests/fixtures/diagnostics.js", ".js")
			fmt.Fprintf(&b, "import { newCorrelationHeaders } from %q;\n", diag)
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "test.describe(%q, () => {\n", suite)
		fmt.Fprintf(&b, "\ttest(%q, async ({ page }, testInfo) => {\n", title)
		b.WriteString("\t\ttest.setTimeout(30_000);\n")
		if hasModule("ci-diagnostics") && fileExists("tests/fixtures/diagnostics.ts") {
			b.WriteString("\t\tconst headers = newCorrelationHeaders(testInfo.title, testInfo.retry + 1);\n")
			b.WriteString("\t\t// TODO: pass headers via extraHTTPHeaders / request context.\n")
		}
		fmt.Fprintf(&b, "\t\tawait page.goto(%q);\n", "/"+slug(title))
		fmt.Fprintf(&b, "\t\tawait expect(page).toHaveURL(/\\/%s/);\n", slug(title))
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "api-only":
		envImport := relImport(rel, "config/env.ts", ".ts")
		var b strings.Builder
		b.WriteString("import assert from \"node:assert/strict\";\n")
		b.WriteString("import { describe, it } from \"node:test\";\n")
		fmt.Fprintf(&b, "import { getConfig } from %q;\n", envImport)
		corr := hasModule("ci-diagnostics") && fileExists("tests/helpers/correlation.ts")
		if corr {
			fmt.Fprintf(&b, "import { newCorrelationHeaders } from %q;\n", relImport(rel, "tests/helpers/correlation.ts", ".ts"))
		}
		b.WriteString("\nconst { apiBaseUrl: baseUrl } = getConfig();\n\n")
		fmt.Fprintf(&b, "describe(%q, () => {\n", suite+" API")
		fmt.Fprintf(&b, "\tit(%q, async () => {\n", title)
		fmt.Fprintf(&b, "\t\tconst headers: Record<string, string> = { \"content-type\": \"application/json\" };\n")
		if corr {
			fmt.Fprintf(&b, "\t\tObject.assign(headers, newCorrelationHeaders(%q));\n", title)
		}
		fmt.Fprintf(&b, "\t\tconst res = await fetch(`${baseUrl}/%s`, { headers });\n", slug(title))
		b.WriteString("\t\tassert.equal(res.status, 200);\n")
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "vitest":
		var b strings.Builder
		b.WriteString("import { describe, expect, it } from \"vitest\";\n\n")
		fmt.Fprintf(&b, "describe(%q, () => {\n", suite)
		fmt.Fprintf(&b, "\tit(%q, () => {\n", title)
		b.WriteString("\t\tconst sum = (a: number, b: number) => a + b; // TODO: import the real unit under test\n")
		b.WriteString("\t\texpect(sum(1, 2)).toBe(3);\n")
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "python-pytest":
		funcName := "test_" + slugSnake(title)
		var b strings.Builder
		fmt.Fprintf(&b, "\"\"\"Tests for %s.\"\"\"\n\n", title)
		b.WriteString("from __future__ import annotations\n\n")
		corr := hasModule("ci-diagnostics") && fileExists("tests/diagnostics.py")
		b.WriteString("from tests.http_mocks import route\n")
		if corr {
			b.WriteString("from tests.diagnostics import make_correlation_headers\n")
		}
		b.WriteString("\n\n")
		fmt.Fprintf(&b, "def %s(make_client) -> None:\n", funcName)
		if corr {
			fmt.Fprintf(&b, "\theaders = make_correlation_headers(%q)\n", funcName)
			fmt.Fprintf(&b, "\tclient = make_client(route(\"/%s\", 200, {\"ok\": True}))\n", slug(title))
			fmt.Fprintf(&b, "\tresponse = client.get(\"/%s\", headers=headers)\n", slug(title))
		} else {
			fmt.Fprintf(&b, "\tclient = make_client(route(\"/%s\", 200, {\"ok\": True}))\n", slug(title))
			fmt.Fprintf(&b, "\tresponse = client.get(\"/%s\")\n", slug(title))
		}
		b.WriteString("\tassert response.status_code == 200\n")
		b.WriteString("\tassert response.json() == {\"ok\": True}\n")
		return b.String(), nil

	case "web-scraping":
		extractor := relImport(rel, "src/extractor.ts", ".ts")
		var b strings.Builder
		b.WriteString("import assert from \"node:assert/strict\";\n")
		b.WriteString("import test from \"node:test\";\n")
		fmt.Fprintf(&b, "import { extractPage } from %q;\n", extractor)
		b.WriteString("\n")
		fmt.Fprintf(&b, "test(%q, () => {\n", title)
		b.WriteString("\t// TODO: load a real fixture (see tests/fixtures/sample.html) instead of inline HTML.\n")
		b.WriteString("\tconst html = `<html><head><title>Example</title></head><body><main></main></body></html>`;\n")
		fmt.Fprintf(&b, "\tconst res = extractPage(html, \"https://example.com/%s\");\n", slug(title))
		b.WriteString("\tassert.equal(res.pageTitle, \"Example\");\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "mobile-e2e":
		home := relImport(rel, "src/screens/HomeScreen.ts", ".js")
		var b strings.Builder
		b.WriteString("import { expect } from \"@wdio/globals\";\n")
		fmt.Fprintf(&b, "import { homeScreen } from %q;\n", home)
		b.WriteString("\n")
		fmt.Fprintf(&b, "describe(%q, () => {\n", suite)
		fmt.Fprintf(&b, "\tit(%q, async () => {\n", title)
		b.WriteString("\t\tawait homeScreen.waitForDisplayed();\n")
		b.WriteString("\t\tawait expect(homeScreen.title).toBeDisplayed();\n")
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "llm-evals":
		graders := relImport(rel, "src/graders/deterministic.ts", ".js")
		var b strings.Builder
		b.WriteString("import { describe, expect, test } from \"vitest\";\n")
		fmt.Fprintf(&b, "import { gradeDeterministic, type EvalCase, type EvalOutput } from %q;\n", graders)
		b.WriteString("\n")
		fmt.Fprintf(&b, "describe(%q, () => {\n", suite+" eval")
		fmt.Fprintf(&b, "\ttest(%q, () => {\n", title)
		b.WriteString("\t\tconst evalCase: EvalCase = {\n")
		fmt.Fprintf(&b, "\t\t\tid: %q,\n", slugSnake(title))
		fmt.Fprintf(&b, "\t\t\tinput: %q,\n", title)
		b.WriteString("\t\t\trequiredTerms: [],\n")
		b.WriteString("\t\t\tforbiddenTerms: [],\n")
		b.WriteString("\t\t};\n")
		b.WriteString("\t\t// TODO: replace with the real target call (see src/graders/live.ts).\n")
		b.WriteString("\t\tconst output: EvalOutput = { text: \"\", latencyMs: 0 };\n")
		b.WriteString("\t\tconst result = gradeDeterministic(evalCase, output);\n")
		b.WriteString("\t\texpect(result.passed).toBe(true);\n")
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "pact":
		client := relImport(rel, "src/client.ts", ".js")
		var b strings.Builder
		b.WriteString("import path from \"node:path\";\n")
		b.WriteString("import { MatchersV3, PactV3 } from \"@pact-foundation/pact\";\n")
		b.WriteString("import { describe, expect, test } from \"vitest\";\n")
		fmt.Fprintf(&b, "import { fetchHealth } from %q;\n", client)
		b.WriteString("\n")
		b.WriteString("const provider = new PactV3({\n")
		b.WriteString("  consumer: \"qa-consumer\",\n")
		b.WriteString("  provider: \"qa-provider\",\n")
		b.WriteString("  dir: path.resolve(\"pacts\"),\n")
		b.WriteString("});\n\n")
		fmt.Fprintf(&b, "describe(%q, () => {\n", suite+" consumer contract")
		fmt.Fprintf(&b, "\ttest(%q, async () => {\n", title)
		b.WriteString("\t\tprovider\n")
		b.WriteString("\t\t\t.given(\"the resource exists\")\n")
		b.WriteString("\t\t\t.uponReceiving(\"a request\")\n")
		b.WriteString("\t\t\t.withRequest({\n")
		b.WriteString("\t\t\t\tmethod: \"GET\",\n")
		fmt.Fprintf(&b, "\t\t\t\tpath: \"/%s\",\n", slug(title))
		b.WriteString("\t\t\t\theaders: { Accept: \"application/json\" },\n")
		b.WriteString("\t\t\t})\n")
		b.WriteString("\t\t\t.willRespondWith({\n")
		b.WriteString("\t\t\t\tstatus: 200,\n")
		b.WriteString("\t\t\t\theaders: { \"Content-Type\": \"application/json\" },\n")
		b.WriteString("\t\t\t\tbody: { status: MatchersV3.like(\"ok\") },\n")
		b.WriteString("\t\t\t});\n\n")
		b.WriteString("\t\tawait provider.executeTest(async (mockServer) => {\n")
		b.WriteString("\t\t\t// TODO: call the real client function against mockServer.url.\n")
		b.WriteString("\t\t\tconst health = await fetchHealth(mockServer.url);\n")
		b.WriteString("\t\t\texpect(health.status).toBe(\"ok\");\n")
		b.WriteString("\t\t});\n")
		b.WriteString("\t});\n")
		b.WriteString("});\n")
		return b.String(), nil

	case "java-junit":
		pascal := suiteFromTitle(title)
		camel := strings.ToLower(pascal[:1]) + pascal[1:]
		var b strings.Builder
		b.WriteString("package com.example.qa;\n\n")
		b.WriteString("import org.junit.jupiter.api.Test;\n\n")
		b.WriteString("import static org.junit.jupiter.api.Assertions.assertEquals;\n\n")
		fmt.Fprintf(&b, "class %sTest {\n", pascal)
		fmt.Fprintf(&b, "\t@Test\n\tvoid %s() {\n", camel)
		b.WriteString("\t\t// TODO: exercise the unit under test and assert on the real result.\n")
		b.WriteString("\t\tassertEquals(4, 2 + 2, \"placeholder check - replace with a real assertion\");\n")
		b.WriteString("\t}\n}\n")
		return b.String(), nil

	case "java-playwright":
		pascal := suiteFromTitle(title)
		camel := strings.ToLower(pascal[:1]) + pascal[1:]
		var b strings.Builder
		b.WriteString("package com.example.qa;\n\n")
		b.WriteString("import com.microsoft.playwright.Browser;\n")
		b.WriteString("import com.microsoft.playwright.Page;\n")
		b.WriteString("import com.microsoft.playwright.Playwright;\n")
		b.WriteString("import org.junit.jupiter.api.Test;\n\n")
		b.WriteString("import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;\n\n")
		fmt.Fprintf(&b, "class %sTest {\n", pascal)
		fmt.Fprintf(&b, "\t@Test\n\tvoid %sLoads() {\n", camel)
		// data: URL keeps the generated test deterministic — no server needed.
		fmt.Fprintf(&b, "\t\ttry (Playwright playwright = Playwright.create()) {\n")
		b.WriteString("\t\t\tBrowser browser = playwright.chromium().launch();\n")
		b.WriteString("\t\t\tPage page = browser.newPage();\n")
		fmt.Fprintf(&b, "\t\t\tpage.navigate(\"data:text/html,<h1>%s</h1>\");\n", title)
		fmt.Fprintf(&b, "\t\t\tassertThat(page.locator(\"h1\")).hasText(\"%s\");\n", title)
		b.WriteString("\t\t\tbrowser.close();\n")
		b.WriteString("\t\t}\n")
		b.WriteString("\t}\n}\n")
		return b.String(), nil

	case "dotnet-playwright":
		pascal := suiteFromTitle(title)
		var b strings.Builder
		b.WriteString("using Microsoft.Playwright;\nusing Xunit;\n\n")
		b.WriteString("namespace QaPlaywrightTests.Tests;\n\n")
		fmt.Fprintf(&b, "public class %sTests\n{\n", pascal)
		b.WriteString("\t[Fact]\n")
		fmt.Fprintf(&b, "\tpublic async Task %s_Loads()\n\t{\n", pascal)
		// data: URL keeps the generated test deterministic — no server needed.
		b.WriteString("\t\tusing var playwright = await Playwright.CreateAsync();\n")
		b.WriteString("\t\tawait using var browser = await playwright.Chromium.LaunchAsync(new() { Headless = true });\n")
		b.WriteString("\t\tvar page = await browser.NewPageAsync();\n")
		fmt.Fprintf(&b, "\t\tawait page.GotoAsync(\"data:text/html,<h1>%s</h1>\");\n", title)
		fmt.Fprintf(&b, "\t\tawait Assertions.Expect(page.Locator(\"h1\")).ToHaveTextAsync(\"%s\");\n", title)
		b.WriteString("\t}\n}\n")
		return b.String(), nil

	case "python-playwright":
		funcName := "test_" + slugSnake(title)
		var b strings.Builder
		fmt.Fprintf(&b, "\"\"\"Playwright E2E for %s (deterministic stub page from conftest).\"\"\"\n\n", title)
		b.WriteString("from playwright.sync_api import Page, expect\n\n\n")
		fmt.Fprintf(&b, "def %s(page: Page, stub_server: str) -> None:\n", funcName)
		b.WriteString("    page.goto(stub_server)\n")
		fmt.Fprintf(&b, "    expect(page.get_by_role(\"heading\", name=%q)).to_be_visible()\n", title)
		return b.String(), nil

	case "go-api":
		pkg := goPackageName(path.Dir(rel))
		testFn := "Test" + goPascal(title)
		var b strings.Builder
		fmt.Fprintf(&b, "package %s_test\n\n", pkg)
		b.WriteString("import \"testing\"\n\n")
		fmt.Fprintf(&b, "func %s(t *testing.T) {\n", testFn)
		b.WriteString("\tt.Parallel()\n")
		b.WriteString("\t// TODO: exercise the unit under test and assert on the result.\n")
		b.WriteString("\tif 1+1 != 2 {\n")
		b.WriteString("\t\tt.Fatal(\"placeholder check - replace with a real assertion\")\n")
		b.WriteString("\t}\n")
		b.WriteString("}\n")
		return b.String(), nil
	}
	return "", fmt.Errorf("gen: no template for preset %q", preset)
}

// slug makes a lowercase URL/identifier-safe token from a title.
func slug(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, s)
	s = strings.Trim(s, "-")
	if s == "" {
		return "endpoint"
	}
	return s
}

// slugSnake is slug with underscores for Python identifiers.
func slugSnake(title string) string {
	return strings.ReplaceAll(slug(title), "-", "_")
}

// goPackageName turns a directory path into a valid Go package identifier.
func goPackageName(dir string) string {
	base := path.Base(dir)
	if base == "." || base == "/" {
		base = "app"
	}
	var b strings.Builder
	for _, r := range base {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	s := b.String()
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		s = "app_" + s
	}
	return s
}

// goPascal converts a title to PascalCase for a Go test function name.
func goPascal(title string) string {
	words := strings.FieldsFunc(title, func(r rune) bool { return r == ' ' || r == '-' || r == '_' })
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, "")
}

// renderGenArtifact dispatches per kind and returns (relPath, title, content).
func renderGenArtifact(kind, preset string, opts GenOptions, modules []string, dir string) (string, string, string, error) {
	switch kind {
	case "test":
		if !genPresets[preset] {
			return "", "", "", fmt.Errorf("gen: preset %q has no test template (supported: api-only, dotnet-playwright, go-api, java-junit, java-playwright, llm-evals, mobile-e2e, pact, python-playwright, python-pytest, vitest, web-e2e, web-scraping)", preset)
		}
		rel, err := cleanGenPath(opts.Path)
		if err != nil {
			return "", "", "", err
		}
		if err := validateGenSuffix(preset, rel); err != nil {
			return "", "", "", err
		}
		title := strings.TrimSpace(opts.Name)
		if title == "" {
			title = titleFromFileName(rel)
		}
		content, err := renderTestTemplate(preset, rel, title, suiteFromTitle(title), modules, dir)
		if err != nil {
			return "", "", "", err
		}
		return rel, title, content, nil

	case "page":
		if preset != "web-e2e" {
			return "", "", "", fmt.Errorf("gen page: only the web-e2e preset has page objects (current preset: %q)", preset)
		}
		name := strings.TrimSpace(opts.Path) // for page the target argument is the class name
		if !isPascalName(name) {
			return "", "", "", fmt.Errorf("gen page: %q must be a PascalCase class name (e.g. LoginPage)", name)
		}
		rel := "src/pages/" + name + ".ts"
		return rel, name, renderPageTemplate(name), nil

	case "fixture":
		if preset != "web-e2e" {
			return "", "", "", fmt.Errorf("gen fixture: only the web-e2e preset has Playwright fixtures (current preset: %q)", preset)
		}
		rel, err := cleanGenPath(opts.Path)
		if err != nil {
			return "", "", "", err
		}
		if !strings.HasSuffix(rel, ".ts") {
			return "", "", "", fmt.Errorf("gen fixture: target %q must be a .ts file (e.g. tests/fixtures/api.ts)", rel)
		}
		name := titleFromFileName(rel)
		return rel, name, renderFixtureTemplate(name), nil

	case "screen":
		if preset != "mobile-e2e" {
			return "", "", "", fmt.Errorf("gen screen: only the mobile-e2e preset has screen objects (current preset: %q)", preset)
		}
		name := strings.TrimSpace(opts.Path) // for screen the target argument is the class name
		if !isPascalName(name) {
			return "", "", "", fmt.Errorf("gen screen: %q must be a PascalCase class name (e.g. LoginScreen)", name)
		}
		rel := "src/screens/" + name + ".ts"
		return rel, name, renderScreenTemplate(name), nil

	case "data":
		rel, err := cleanGenPath(opts.Path)
		if err != nil {
			return "", "", "", err
		}
		if !strings.HasSuffix(rel, ".json") {
			return "", "", "", fmt.Errorf("gen data: target %q must be a .json file (e.g. tests/data/users.json)", rel)
		}
		seed := opts.Seed
		if seed == 0 {
			seed = 1
		}
		count := opts.Count
		if count <= 0 {
			count = 3
		}
		name := titleFromFileName(rel)
		content, err := renderDataTemplate(seed, count)
		if err != nil {
			return "", "", "", err
		}
		return rel, name, content, nil
	}
	return "", "", "", fmt.Errorf("gen: unsupported kind %q", kind)
}

// isPascalName requires an UpperCamelCase identifier.
func isPascalName(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// renderPageTemplate follows the preset's HomePage page-object convention.
func renderPageTemplate(name string) string {
	base := strings.TrimSuffix(name, "Page")
	if base == name {
		base = name + "Page" // ensure a *Page member name even for e.g. "Home"
	}
	camel := strings.ToLower(base[:1]) + base[1:]
	route := "/" + slug(strings.TrimSuffix(name, "Page"))
	var b strings.Builder
	b.WriteString("import type { Locator, Page } from \"@playwright/test\";\n\n")
	fmt.Fprintf(&b, "export class %s {\n", name)
	fmt.Fprintf(&b, "  readonly %sHeading: Locator;\n\n", camel)
	b.WriteString("  constructor(private readonly page: Page) {\n")
	fmt.Fprintf(&b, "    this.%sHeading = page.getByRole(\"heading\").first();\n", camel)
	b.WriteString("  }\n\n")
	b.WriteString("  async goto(): Promise<void> {\n")
	fmt.Fprintf(&b, "    await this.page.goto(%q);\n", route)
	b.WriteString("  }\n")
	b.WriteString("}\n")
	return b.String()
}

// renderScreenTemplate follows the preset's HomeScreen screen-object
// convention: accessibility-id locators, never XPath or index selectors.
func renderScreenTemplate(name string) string {
	base := strings.TrimSuffix(name, "Screen")
	if base == name {
		base = name + "Screen"
	}
	camel := strings.ToLower(base[:1]) + base[1:]
	id := "~" + slug(strings.TrimSuffix(name, "Screen")) + "-title"
	var b strings.Builder
	b.WriteString("/**\n")
	fmt.Fprintf(&b, " * Screen object for the %s screen. Locators use accessibility ids / test\n", strings.TrimSuffix(name, "Screen"))
	b.WriteString(" * tags — never brittle XPath or index-based selectors.\n")
	b.WriteString(" */\n")
	fmt.Fprintf(&b, "export class %s {\n", name)
	fmt.Fprintf(&b, "  get title() {\n    return $(\"%s\");\n  }\n\n", id)
	b.WriteString("  async waitForDisplayed(): Promise<void> {\n")
	b.WriteString("    await this.title.waitForDisplayed({ timeout: 30_000 });\n")
	b.WriteString("  }\n")
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "export const %s = new %s();\n", camel, name)
	return b.String()
}

// renderFixtureTemplate follows the preset's test.extend fixture convention.
func renderFixtureTemplate(name string) string {
	var b strings.Builder
	b.WriteString("import { test as base } from \"@playwright/test\";\n\n")
	fmt.Fprintf(&b, "// Custom fixture for %q — extend and use it in specs via the local test import.\n", name)
	b.WriteString("export const test = base.extend({\n")
	fmt.Fprintf(&b, "  // %s: async ({}, use) => { await use(value); },\n", slugSnake(name))
	b.WriteString("});\n\n")
	b.WriteString("export { expect } from \"@playwright/test\";\n")
	return b.String()
}

// tiny deterministic PRNG (xorshift64*) — no dependency, stable across runs.
type genRNG struct{ state uint64 }

func (r *genRNG) next() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x * 2685821657736338717
}

func (r *genRNG) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() % uint64(n))
}

var (
	genFirstNames = []string{"Ada", "Grace", "Linus", "Edsger", "Margaret", "Alan", "Barbara", "Donald"}
	genLastNames  = []string{"Lovelace", "Hopper", "Torvalds", "Dijkstra", "Hamilton", "Turing", "Liskov", "Knuth"}
	genDomains    = []string{"example.test", "mail.example.test", "qa.example.test"}
)

// renderDataTemplate emits a deterministic JSON array of fake records.
// Same seed + count => byte-identical file.
func renderDataTemplate(seed int64, count int) (string, error) {
	r := &genRNG{state: uint64(seed) | 1}
	type record struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	roles := []string{"admin", "editor", "viewer"}
	records := make([]record, 0, count)
	for i := 0; i < count; i++ {
		first := genFirstNames[r.intn(len(genFirstNames))]
		last := genLastNames[r.intn(len(genLastNames))]
		domain := genDomains[r.intn(len(genDomains))]
		records = append(records, record{
			ID:    i + 1,
			Name:  first + " " + last,
			Email: strings.ToLower(first + "." + last + "@" + domain),
			Role:  roles[r.intn(len(roles))],
		})
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}
