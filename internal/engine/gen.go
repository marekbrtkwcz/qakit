package engine

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// GenOptions configures the single-file generator (`qakit gen test <path>`).
type GenOptions struct {
	Dir string
	// Kind is the artifact kind; only "test" is supported today.
	Kind string
	// Path is the repository-relative target file (e.g. tests/api/login.spec.ts).
	Path string
	// Name optionally overrides the test title derived from the file name.
	Name string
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
}

// Gen renders one test file following the active preset's conventions and
// writes it into the repository. The file is never tracked in .qakit.json —
// it is user code, not a managed qakit file.
func Gen(opts GenOptions) (GenResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	if strings.ToLower(strings.TrimSpace(opts.Kind)) != "test" {
		return GenResult{}, fmt.Errorf("gen: unsupported kind %q (supported: test)", opts.Kind)
	}

	m, err := manifest.Load(dir)
	if err != nil {
		return GenResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}
	preset := strings.ToLower(strings.TrimSpace(m.Preset))
	if !genPresets[preset] {
		return GenResult{}, fmt.Errorf("gen: preset %q has no test template (supported: api-only, go-api, python-pytest, vitest, web-e2e)", m.Preset)
	}

	rel, err := cleanGenPath(opts.Path)
	if err != nil {
		return GenResult{}, err
	}
	if err := validateGenSuffix(preset, rel); err != nil {
		return GenResult{}, err
	}

	title := strings.TrimSpace(opts.Name)
	if title == "" {
		title = titleFromFileName(rel)
	}
	suite := suiteFromTitle(title)
	content, err := renderTestTemplate(preset, rel, title, suite, m.Modules, dir)
	if err != nil {
		return GenResult{}, err
	}

	res := GenResult{
		Dir:      dir,
		Preset:   m.Preset,
		Kind:     "test",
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
