package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestModules(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "openapi.yaml", "openapi: 3.1.0\n")
	writeFile(t, dir, ".github/workflows/ci.yml", "name: ci\n")
	writeFile(t, dir, "playwright.config.ts", "export default {};\n")
	writeFile(t, dir, "package.json", `{"devDependencies": {"@playwright/test": "^1.0.0", "stryker": "^8.0.0"}}`)

	got := SuggestModules(dir, "web-e2e")
	mods := map[string]string{}
	for _, s := range got {
		mods[s.Module] = s.Reason
	}
	for _, want := range []string{"contract-openapi", "ci-pipeline", "ux-wcag", "site-crawl", "mutation"} {
		if _, ok := mods[want]; !ok {
			t.Errorf("expected suggestion %q, got %v", want, got)
		}
	}

	// site-crawl is web-e2e-only: with ai-overlay it must not be suggested.
	got = SuggestModules(dir, "ai-overlay")
	for _, s := range got {
		if s.Module == "site-crawl" {
			t.Errorf("site-crawl must not be suggested for ai-overlay: %v", got)
		}
	}
}

func TestSuggestModulesEmptyRepo(t *testing.T) {
	if got := SuggestModules(t.TempDir(), "web-e2e"); len(got) != 0 {
		t.Errorf("expected no suggestions for an empty repo, got %v", got)
	}
}
