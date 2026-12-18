package toolradar

import (
	"context"
	"encoding/json"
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

func TestDiscoverMavenNuGetAndPythonPlaywrightTargets(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "assets", "presets", "java-junit", "files", "pom.xml.tmpl"), `<?xml version="1.0" encoding="UTF-8"?>
<project>
  <artifactId>{{projectName}}</artifactId>
  <properties>
    <junit.version>5.11.4</junit.version>
    <restassured.version>5.5.0</restassured.version>
  </properties>
  <dependencies>
    <dependency>
      <groupId>org.junit.jupiter</groupId>
      <artifactId>junit-jupiter</artifactId>
      <version>${junit.version}</version>
    </dependency>
    <dependency>
      <groupId>io.rest-assured</groupId>
      <artifactId>rest-assured</artifactId>
      <version>${restassured.version}</version>
    </dependency>
  </dependencies>
  <build>
    <plugins>
      <plugin>
        <groupId>org.apache.maven.plugins</groupId>
        <artifactId>maven-surefire-plugin</artifactId>
        <version>3.5.2</version>
      </plugin>
    </plugins>
  </build>
</project>`)
	writeFile(t, filepath.Join(root, "assets", "presets", "java-playwright", "files", "pom.xml.tmpl"), `<?xml version="1.0" encoding="UTF-8"?>
<project>
  <properties>
    <junit.version>5.10.0</junit.version>
    <playwright.version>1.66.0</playwright.version>
  </properties>
  <dependencies>
    <dependency>
      <groupId>org.junit.jupiter</groupId>
      <artifactId>junit-jupiter</artifactId>
      <version>${junit.version}</version>
    </dependency>
    <dependency>
      <groupId>com.microsoft.playwright</groupId>
      <artifactId>playwright</artifactId>
      <version>${playwright.version}</version>
    </dependency>
  </dependencies>
</project>`)
	writeFile(t, filepath.Join(root, "assets", "presets", "dotnet-playwright", "files", "Tests.csproj.tmpl"), `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Microsoft.Playwright" Version="1.66.0" />
    <PackageReference Include="xunit">
      <Version>2.9.3</Version>
    </PackageReference>
    <PackageReference Include="Dynamic.Pkg" Version="$(DynamicVer)" />
  </ItemGroup>
</Project>`)
	writeFile(t, filepath.Join(root, "assets", "presets", "python-playwright", "files", "pyproject.toml.tmpl"), `
[project]
dependencies = ["playwright>=1.66.0"]
[project.optional-dependencies]
dev = ["pytest-playwright>=0.10.0", "pytest>=9.2.0"]
`)

	targets, err := DiscoverTargets(root)
	if err != nil {
		t.Fatalf("DiscoverTargets failed: %v", err)
	}
	byName := make(map[string]Target, len(targets))
	for _, tgt := range targets {
		byName[tgt.Name] = tgt
	}

	junit, ok := byName["org.junit.jupiter:junit-jupiter"]
	if !ok {
		t.Fatal("expected org.junit.jupiter:junit-jupiter target")
	}
	if junit.Source != SourceMaven || junit.Ecosystem != "java" || junit.Current != "5.10.0" {
		t.Errorf("unexpected junit target: %+v", junit)
	}
	if !strings.Contains(junit.Notes, "version drift") {
		t.Errorf("expected drift note on junit, got %q", junit.Notes)
	}
	if len(junit.Presets) != 2 {
		t.Errorf("expected 2 presets on junit, got %v", junit.Presets)
	}

	surefire, ok := byName["org.apache.maven.plugins:maven-surefire-plugin"]
	if !ok || surefire.Current != "3.5.2" {
		t.Errorf("expected maven-surefire-plugin 3.5.2, got %+v", surefire)
	}

	pwDotnet, ok := byName["Microsoft.Playwright"]
	if !ok || pwDotnet.Source != SourceNuGet || pwDotnet.Ecosystem != "dotnet" || pwDotnet.Current != "1.66.0" {
		t.Errorf("unexpected Microsoft.Playwright target: %+v", pwDotnet)
	}
	if pwDotnet.Repo != "microsoft/playwright-dotnet" {
		t.Errorf("expected repo microsoft/playwright-dotnet, got %q", pwDotnet.Repo)
	}

	xunit, ok := byName["xunit"]
	if !ok || xunit.Current != "2.9.3" {
		t.Errorf("expected xunit 2.9.3 (child Version element), got %+v", xunit)
	}
	if _, exists := byName["Dynamic.Pkg"]; exists {
		t.Error("expected MSBuild $(DynamicVer) PackageReference to be skipped")
	}

	pyPw, ok := byName["pytest-playwright"]
	if !ok || pyPw.Source != SourcePyPI || pyPw.Current != "0.10.0" {
		t.Errorf("expected pytest-playwright from python-playwright preset, got %+v", pyPw)
	}
}

func TestDiscoverProjectTargetsMavenAndNuGet(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pom.xml"), `<project>
  <properties><junit.version>5.11.4</junit.version></properties>
  <dependencies>
    <dependency>
      <groupId>org.junit.jupiter</groupId>
      <artifactId>junit-jupiter</artifactId>
      <version>${junit.version}</version>
    </dependency>
  </dependencies>
</project>`)
	writeFile(t, filepath.Join(dir, "Suite.csproj"), `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Microsoft.Playwright" Version="1.66.0" />
  </ItemGroup>
</Project>`)

	targets, err := DiscoverProjectTargets(dir)
	if err != nil {
		t.Fatalf("DiscoverProjectTargets failed: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %+v", targets)
	}
	if targets[0].Source != SourceNuGet || targets[0].Name != "Microsoft.Playwright" {
		t.Errorf("unexpected first target: %+v", targets[0])
	}
	if targets[1].Source != SourceMaven || targets[1].Name != "org.junit.jupiter:junit-jupiter" {
		t.Errorf("unexpected second target: %+v", targets[1])
	}
}

func TestClientMavenNuGetAndOSV(t *testing.T) {
	t.Parallel()

	var osvEcosystems []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/maven/org/junit/jupiter/junit-jupiter/maven-metadata.xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<metadata>
  <versioning>
    <latest>6.0.0-M1</latest>
    <release>6.0.0-M1</release>
    <versions>
      <version>5.11.4</version>
      <version>5.12.1</version>
      <version>6.0.0-M1</version>
    </versions>
  </versioning>
</metadata>`))
		case r.URL.Path == "/maven/com/example/no-repo/maven-metadata.xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<metadata><versioning><release>2.0.0</release></versioning></metadata>`))
		case r.URL.Path == "/nuget/microsoft.playwright/index.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"versions":["1.65.0","1.66.0","1.67.0","1.68.0-beta-1"]}`))
		case r.URL.Path == "/nuget/empty.pkg/index.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"versions":[]}`))
		case r.URL.Path == "/osv/v1/querybatch" && r.Method == http.MethodPost:
			var req struct {
				Queries []struct {
					Package struct {
						Name      string `json:"name"`
						Ecosystem string `json:"ecosystem"`
					} `json:"package"`
					Version string `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			for _, q := range req.Queries {
				osvEcosystems = append(osvEcosystems, q.Package.Ecosystem+":"+q.Package.Name)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"vulns":[{"id":"GHSA-maven-1","summary":"Maven issue"}]},{"vulns":[]},{"vulns":[{"id":"GHSA-nuget-1","summary":"NuGet issue"}]},{"vulns":[]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := NewClient(5*time.Second, "", false)
	client.HTTPClient = srv.Client()
	client.MavenBaseURL = srv.URL + "/maven"
	client.NuGetBaseURL = srv.URL + "/nuget"
	client.OSVBaseURL = srv.URL + "/osv"
	client.CheckSecurity = true

	targets := []Target{
		{Name: "org.junit.jupiter:junit-jupiter", Source: SourceMaven, Ecosystem: "java", Current: "5.11.4", Repo: "junit-team/junit5"},
		{Name: "com.example:no-repo", Source: SourceMaven, Ecosystem: "java", Current: "1.0.0"},
		{Name: "Microsoft.Playwright", Source: SourceNuGet, Ecosystem: "dotnet", Current: "1.66.0"},
		{Name: "empty.pkg", Source: SourceNuGet, Ecosystem: "dotnet", Current: "1.0.0"},
		{Name: "bad-coord", Source: SourceMaven, Ecosystem: "java", Current: "1.0.0"},
	}

	rep := client.CheckAll(context.Background(), targets)
	if rep.Summary.Total != 5 || rep.Summary.Major != 1 || rep.Summary.Minor != 2 || rep.Summary.Errors != 2 || rep.Summary.Vulnerable != 2 {
		t.Fatalf("unexpected summary: %+v", rep.Summary)
	}

	byName := make(map[string]Result, len(rep.Results))
	for _, r := range rep.Results {
		byName[r.Target.Name] = r
	}
	if got := byName["org.junit.jupiter:junit-jupiter"]; got.Latest != "5.12.1" || got.Severity != SeverityMinor || len(got.Vulnerabilities) != 1 {
		t.Errorf("unexpected junit result (should skip 6.0.0-M1): %+v", got)
	}
	if got := byName["com.example:no-repo"]; got.Latest != "2.0.0" || got.ReleaseURL != "https://central.sonatype.com/artifact/com.example/no-repo" {
		t.Errorf("unexpected no-repo maven result: %+v", got)
	}
	if got := byName["Microsoft.Playwright"]; got.Latest != "1.67.0" || got.ReleaseURL != "https://www.nuget.org/packages/Microsoft.Playwright" || len(got.Vulnerabilities) != 1 {
		t.Errorf("unexpected nuget result (should skip 1.68.0-beta-1): %+v", got)
	}
	if len(osvEcosystems) == 0 || !strings.Contains(strings.Join(osvEcosystems, ","), "Maven:org.junit.jupiter:junit-jupiter") || !strings.Contains(strings.Join(osvEcosystems, ","), "NuGet:Microsoft.Playwright") {
		t.Errorf("expected OSV batch queries for Maven and NuGet, got %v", osvEcosystems)
	}
}

func TestDiscoverTargetsRealRepoIncludesJavaAndDotnet(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join("..", "..")
	if !HasPresetsDir(repoRoot) {
		t.Fatalf("real repo root not found at %s", repoRoot)
	}
	targets, err := DiscoverTargets(repoRoot)
	if err != nil {
		t.Fatalf("DiscoverTargets(repoRoot) failed: %v", err)
	}
	want := map[string]Source{
		"org.junit.jupiter:junit-jupiter":     SourceMaven,
		"com.microsoft.playwright:playwright": SourceMaven,
		"io.rest-assured:rest-assured":        SourceMaven,
		"Microsoft.Playwright":                SourceNuGet,
		"xunit":                               SourceNuGet,
		"pytest-playwright":                   SourcePyPI,
	}
	found := make(map[string]Source, len(targets))
	for _, tgt := range targets {
		found[tgt.Name] = tgt.Source
	}
	for name, src := range want {
		if got, ok := found[name]; !ok || got != src {
			t.Errorf("expected real repo target %q with source %q, got ok=%v source=%q", name, src, ok, got)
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
