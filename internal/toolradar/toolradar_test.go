package toolradar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClassifyBump(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		current string
		latest  string
		want    Severity
	}{
		{"major", "^1.66.0", "2.0.0", SeverityMajor},
		{"minor", "1.66.0", "1.67.2", SeverityMinor},
		{"patch", "1.66.0", "1.66.3", SeverityPatch},
		{"equal", "1.66.0", "1.66.0", SeverityUpToDate},
		{"ahead", "2.0.0", "1.9.9", SeverityUpToDate},
		{"unpinned", "", "1.0.0", SeverityUnpinned},
		{"github tag prefix", "1.2.0", "bun-v1.3.4", SeverityMinor},
		{"pypi floor", ">=8.3.0", "8.3.5", SeverityPatch},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ClassifyBump(tc.current, tc.latest); got != tc.want {
				t.Errorf("ClassifyBump(%q, %q) = %q, want %q", tc.current, tc.latest, got, tc.want)
			}
		})
	}
}

func TestDiscoverTargetsTempRepoAndDrift(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "assets", "presets", "web-e2e", "files", "package.json"), `{
		"devDependencies": {
			"@playwright/test": "^1.66.0",
			"tsx": "^4.23.16"
		}
	}`)
	writeFile(t, filepath.Join(root, "assets", "presets", "api-only", "files", "package.json"), `{
		"devDependencies": {
			"tsx": "^4.20.0"
		}
	}`)
	writeFile(t, filepath.Join(root, "assets", "presets", "python-pytest", "files", "pyproject.toml.tmpl"), `
[project]
dependencies = ["httpx>=0.28.0"]
[project.optional-dependencies]
dev = ["pytest>=8.3.0", "ruff>=0.9.0"]
`)

	targets, err := DiscoverTargets(root)
	if err != nil {
		t.Fatalf("DiscoverTargets failed: %v", err)
	}

	byName := make(map[string]Target, len(targets))
	for _, tgt := range targets {
		byName[tgt.Name] = tgt
	}

	tsx, ok := byName["tsx"]
	if !ok {
		t.Fatal("expected tsx target")
	}
	if tsx.Current != "4.20.0" {
		t.Errorf("tsx.Current = %q, want lowest pinned version 4.20.0", tsx.Current)
	}
	if !strings.Contains(tsx.Notes, "version drift") {
		t.Errorf("expected drift note on tsx, got %q", tsx.Notes)
	}
	if len(tsx.Presets) != 2 {
		t.Errorf("tsx.Presets = %v, want 2 presets", tsx.Presets)
	}

	pw, ok := byName["@playwright/test"]
	if !ok {
		t.Fatal("expected @playwright/test target")
	}
	if pw.Repo != "microsoft/playwright" {
		t.Errorf("@playwright/test.Repo = %q, want microsoft/playwright", pw.Repo)
	}

	pytest, ok := byName["pytest"]
	if !ok {
		t.Fatal("expected pytest target")
	}
	if pytest.Source != SourcePyPI || pytest.Current != "8.3.0" {
		t.Errorf("unexpected pytest target: %+v", pytest)
	}

	if _, ok := byName["k6"]; !ok {
		t.Error("expected runtime tool k6 in discovered targets")
	}
}

func TestFilterTargets(t *testing.T) {
	t.Parallel()

	targets := []Target{
		{Name: "@playwright/test", Ecosystem: "js/ts", Presets: []string{"web-e2e"}},
		{Name: "pytest", Ecosystem: "python", Presets: []string{"python-pytest"}},
		{Name: "k6", Ecosystem: "runtime", Presets: []string{"perf-k6"}},
	}

	got := FilterTargets(targets, "web-e2e, k6")
	if len(got) != 2 {
		t.Fatalf("FilterTargets returned %d items, want 2: %+v", len(got), got)
	}

	gotPy := FilterTargets(targets, "python")
	if len(gotPy) != 1 || gotPy[0].Name != "pytest" {
		t.Fatalf("FilterTargets(python) = %+v, want [pytest]", gotPy)
	}
}

func TestClientCheckAllAndRender(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.RawPath, "@playwright") || strings.Contains(r.URL.Path, "@playwright"):
			_, _ = w.Write([]byte(`{"version":"1.68.0"}`))
		case strings.HasSuffix(r.URL.Path, "/pytest/json"):
			_, _ = w.Write([]byte(`{"info":{"version":"9.0.1"}}`))
		case r.URL.Path == "/repos/grafana/k6/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.1.0","html_url":"https://github.com/grafana/k6/releases/tag/v1.1.0","published_at":"2026-12-01T10:00:00Z","body":"Added native TS support improvements."}`))
		case r.URL.Path == "/repos/microsoft/playwright/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.68.0","html_url":"https://github.com/microsoft/playwright/releases/tag/v1.68.0","published_at":"2026-12-10T10:00:00Z","body":"New locator diagnostics."}`))
		case r.URL.Path == "/repos/pytest-dev/pytest/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"9.0.1","html_url":"https://github.com/pytest-dev/pytest/releases/tag/9.0.1","published_at":"2026-11-20T10:00:00Z","body":"Breaking: dropped legacy hooks."}`))
		case strings.HasSuffix(r.URL.Path, "/broken-pkg/latest"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"Not found"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	client := &Client{
		HTTPClient:    srv.Client(),
		NPMBaseURL:    srv.URL,
		PyPIBaseURL:   srv.URL,
		GitHubBaseURL: srv.URL,
		Concurrency:   2,
		FetchNotes:    true,
	}

	targets := []Target{
		{Name: "@playwright/test", Source: SourceNPM, Ecosystem: "js/ts", Current: "1.66.0", Presets: []string{"web-e2e"}, Repo: "microsoft/playwright"},
		{Name: "pytest", Source: SourcePyPI, Ecosystem: "python", Current: "8.3.0", Presets: []string{"python-pytest"}, Repo: "pytest-dev/pytest"},
		{Name: "k6", Source: SourceGitHub, Ecosystem: "runtime", Presets: []string{"perf-k6"}, Repo: "grafana/k6"},
		{Name: "broken-pkg", Source: SourceNPM, Ecosystem: "js/ts", Current: "1.0.0", Presets: []string{"api-only"}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rep := client.CheckAll(ctx, targets)

	if rep.Summary.Total != 4 || rep.Summary.Major != 1 || rep.Summary.Minor != 1 || rep.Summary.Unpinned != 1 || rep.Summary.Errors != 1 {
		t.Fatalf("unexpected summary: %+v", rep.Summary)
	}
	if rep.Results[0].Target.Name != "pytest" {
		t.Errorf("expected major bump pytest sorted first, got %q", rep.Results[0].Target.Name)
	}

	md := FormatMarkdown(rep, true)
	for _, want := range []string{
		"# 📡 qakit Tool Radar",
		"🔴 major",
		"🟡 minor",
		"ℹ️ runtime",
		"⚠️ error",
		"New locator diagnostics.",
		"Added native TS support improvements.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestClientSecurityDeprecatedArchivedAndSchemaDrift(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/npm/old-pkg/latest":
			_, _ = w.Write([]byte(`{"version":"1.2.0","deprecated":"use new-pkg instead"}`))
		case r.URL.Path == "/gh/repos/acme/old-tool/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v2.0.0","html_url":"https://github.com/acme/old-tool/releases/v2.0.0"}`))
		case r.URL.Path == "/gh/repos/acme/old-tool":
			_, _ = w.Write([]byte(`{"archived":true}`))
		case r.URL.Path == "/osv/v1/querybatch" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"results":[{"vulns":[{"id":"GHSA-test-1234","summary":"Prototype pollution"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(5*time.Second, "", false)
	client.NPMBaseURL = srv.URL + "/npm"
	client.GitHubBaseURL = srv.URL + "/gh"
	client.OSVBaseURL = srv.URL + "/osv"
	client.CheckSecurity = true

	targets := []Target{
		{Name: "old-pkg", Source: SourceNPM, Ecosystem: "js/ts", Current: "^1.2.0"},
		{Name: "old-tool", Source: SourceGitHub, Ecosystem: "runtime", Repo: "acme/old-tool"},
	}
	rep := client.CheckAll(context.Background(), targets)

	if rep.Summary.Vulnerable != 1 || rep.Summary.Deprecated != 2 {
		t.Fatalf("unexpected health/security summary: %+v", rep.Summary)
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), `{"devDependencies":{"@biomejs/biome":"^2.6.11"}}`)
	writeFile(t, filepath.Join(dir, "biome.json"), `{"$schema":"https://biomejs.dev/schemas/2.6.10/schema.json"}`)
	drifts := DetectBiomeSchemaDrifts(dir, false)
	if len(drifts) != 1 || drifts[0].SchemaVersion != "2.6.10" || drifts[0].PackageVersion != "2.6.11" {
		t.Fatalf("unexpected biome schema drifts: %+v", drifts)
	}
	rep.SchemaDrifts = drifts
	rep.Summary.SchemaDrifts = len(drifts)

	writeFile(t, filepath.Join(dir, "package.json"), `{"engines":{"node":">=22.0.0"},"devDependencies":{"@biomejs/biome":"^2.6.11"}}`)
	writeFile(t, filepath.Join(dir, "pyproject.toml"), "[project]\nrequires-python = \">=3.12\"\n")
	rtDrifts := DetectRuntimeMinVersionDrifts(dir, false, map[string]string{"node": "20.19", "python": "3.11"})
	if len(rtDrifts) != 2 {
		t.Fatalf("expected 2 runtime min-version drifts, got %+v", rtDrifts)
	}
	rep.RuntimeDrifts = rtDrifts
	rep.Summary.RuntimeDrifts = len(rtDrifts)

	md := FormatMarkdown(rep, false)
	for _, want := range []string{"GHSA-test-1234", "DEPRECATED:", "ARCHIVED repo", "Config Schema Drifts", "2.6.10", "2.6.11", "Runtime Min-Version Drifts", "22.0.0", "3.12"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
