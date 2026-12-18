package toolradar

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// knownRepos maps npm, PyPI, Maven, and NuGet package names to their upstream
// GitHub owner/repo so the radar can link directly to release notes and
// optionally fetch them.
var knownRepos = map[string]string{
	"@axe-core/playwright":  "dequelabs/axe-core-npm",
	"@biomejs/biome":        "biomejs/biome",
	"@clack/prompts":        "bombshell-dev/clack",
	"@faker-js/faker":       "faker-js/faker",
	"@pact-foundation/pact": "pact-foundation/pact-js",
	"@playwright/test":      "microsoft/playwright",
	"@vitest/coverage-v8":   "vitest-dev/vitest",
	"@wdio/cli":             "webdriverio/webdriverio",
	"@wdio/local-runner":    "webdriverio/webdriverio",
	"@wdio/mocha-framework": "webdriverio/webdriverio",
	"@wdio/spec-reporter":   "webdriverio/webdriverio",
	"@wdio/appium-service":  "webdriverio/webdriverio",
	"appium":                "appium/appium",
	"cheerio":               "cheeriojs/cheerio",
	"com.fasterxml.jackson.core:jackson-databind": "FasterXML/jackson-databind",
	"com.microsoft.playwright:playwright":         "microsoft/playwright-java",
	"dotenv":                                      "motdotla/dotenv",
	"httpx":                                       "encode/httpx",
	"io.rest-assured:rest-assured":                "rest-assured/rest-assured",
	"Microsoft.NET.Test.Sdk":                      "microsoft/vstest",
	"Microsoft.Playwright":                        "microsoft/playwright-dotnet",
	"mypy":                                        "python/mypy",
	"openai":                                      "openai/openai-node",
	"org.apache.maven.plugins:maven-surefire-plugin": "apache/maven-surefire",
	"org.codehaus.mojo:exec-maven-plugin":            "mojohaus/exec-maven-plugin",
	"org.junit.jupiter:junit-jupiter":                "junit-team/junit5",
	"playwright":                                     "microsoft/playwright",
	"pytest":                                         "pytest-dev/pytest",
	"pytest-cov":                                     "pytest-dev/pytest-cov",
	"pytest-playwright":                              "microsoft/playwright-pytest",
	"ruff":                                           "astral-sh/ruff",
	"tsx":                                            "privatenumber/tsx",
	"typescript":                                     "microsoft/TypeScript",
	"vitest":                                         "vitest-dev/vitest",
	"webdriverio":                                    "webdriverio/webdriverio",
	"xunit":                                          "xunit/xunit",
	"xunit.runner.visualstudio":                      "xunit/xunit",
	"zod":                                            "colinhacks/zod",
}

// runtimeTools tracks key standalone CLI binaries referenced by qakit presets
// and internal/doctor/doctor.go. Current is populated when doctor.go pins a
// MinVersion or left empty ("unpinned") to still surface the latest release.
func runtimeTools() []Target {
	return []Target{
		{
			Name:      "k6",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"perf-k6"},
			Files:     []string{"internal/doctor/doctor.go", "assets/presets/perf-k6"},
			Repo:      "grafana/k6",
		},
		{
			Name:      "maestro",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"mobile-e2e"},
			Files:     []string{"internal/doctor/doctor.go", "assets/presets/mobile-e2e"},
			Repo:      "mobile-dev-inc/Maestro",
		},
		{
			Name:      "bun",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Current:   "1.2.0",
			Presets:   []string{"web-e2e", "vitest", "api-only"},
			Files:     []string{"internal/doctor/doctor.go"},
			Repo:      "oven-sh/bun",
			Notes:     "doctor MinVersion floor",
		},
		{
			Name:      "golangci-lint",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"go-api"},
			Files:     []string{"internal/doctor/doctor.go", ".golangci.yml"},
			Repo:      "golangci/golangci-lint",
		},
		{
			Name:      "uv",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"python-pytest"},
			Files:     []string{"internal/doctor/doctor.go"},
			Repo:      "astral-sh/uv",
		},
		{
			Name:      "allure",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"report"},
			Files:     []string{"internal/doctor/doctor.go"},
			Repo:      "allure-framework/allure2",
		},
		{
			Name:      "gremlins",
			Source:    SourceGitHub,
			Ecosystem: "runtime",
			Presets:   []string{"go-api", "mutation"},
			Files:     []string{"internal/doctor/doctor.go"},
			Repo:      "go-gremlins/gremlins",
		},
	}
}

type packageJSON struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

// DiscoverTargets scans the qakit repository at root and returns all tracked
// npm packages, Python dependencies, and standalone QA runtime binaries.
func DiscoverTargets(root string) ([]Target, error) {
	npmByName := make(map[string]*Target)
	npmVersions := make(map[string]map[string]struct{})

	presetsDir := filepath.Join(root, "assets", "presets")
	entries, err := os.ReadDir(presetsDir)
	if err != nil {
		return nil, fmt.Errorf("read presets dir %s: %w", presetsDir, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		preset := entry.Name()
		pkgPath := filepath.Join(presetsDir, preset, "files", "package.json")
		data, err := os.ReadFile(pkgPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", pkgPath, err)
		}
		var pkg packageJSON
		if err := json.Unmarshal(data, &pkg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", pkgPath, err)
		}
		relPath := filepath.ToSlash(filepath.Join("assets", "presets", preset, "files", "package.json"))
		collectDeps := func(deps map[string]string) {
			for name, rawVer := range deps {
				ver := normalizeVersion(rawVer)
				t, ok := npmByName[name]
				if !ok {
					t = &Target{
						Name:      name,
						Source:    SourceNPM,
						Ecosystem: "js/ts",
						Current:   ver,
						Repo:      knownRepos[name],
					}
					npmByName[name] = t
					npmVersions[name] = make(map[string]struct{})
				}
				t.Presets = appendUnique(t.Presets, preset)
				t.Files = appendUnique(t.Files, relPath)
				npmVersions[name][ver] = struct{}{}
				if compareSemver(ver, t.Current) < 0 {
					t.Current = ver
				}
			}
		}
		collectDeps(pkg.Dependencies)
		collectDeps(pkg.DevDependencies)
	}

	targets := make([]Target, 0, len(npmByName)+16)
	for name, t := range npmByName {
		sort.Strings(t.Presets)
		sort.Strings(t.Files)
		if len(npmVersions[name]) > 1 {
			vers := make([]string, 0, len(npmVersions[name]))
			for v := range npmVersions[name] {
				vers = append(vers, v)
			}
			sort.Strings(vers)
			t.Notes = fmt.Sprintf("version drift across presets: %s", strings.Join(vers, ", "))
		}
		targets = append(targets, *t)
	}

	pyTargets, err := discoverPythonTargets(root)
	if err != nil {
		return nil, err
	}
	targets = append(targets, pyTargets...)

	mavenTargets, err := discoverMavenTargets(root)
	if err != nil {
		return nil, err
	}
	targets = append(targets, mavenTargets...)

	nugetTargets, err := discoverNuGetTargets(root)
	if err != nil {
		return nil, err
	}
	targets = append(targets, nugetTargets...)

	targets = append(targets, runtimeTools()...)

	sortTargets(targets)
	return targets, nil
}

// HasPresetsDir reports whether dir contains qakit's embedded preset templates
// (assets/presets).
func HasPresetsDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "assets", "presets"))
	return err == nil && info.IsDir()
}

type projectManifest struct {
	Preset  string   `json:"preset"`
	Modules []string `json:"modules"`
}

// DiscoverProjectTargets scans a target project directory (package.json,
// pyproject.toml, and optional .qakit.json) and returns tracked dependencies
// and matching runtime binaries for that project.
func DiscoverProjectTargets(dir string) ([]Target, error) {
	var manifest projectManifest
	if data, err := os.ReadFile(filepath.Join(dir, ".qakit.json")); err == nil {
		_ = json.Unmarshal(data, &manifest)
	}
	presetLabel := manifest.Preset
	if presetLabel == "" {
		presetLabel = "project"
	}

	var targets []Target
	seen := make(map[string]bool)

	// 1. package.json
	pkgPath := filepath.Join(dir, "package.json")
	if data, err := os.ReadFile(pkgPath); err == nil {
		var pkg packageJSON
		if err := json.Unmarshal(data, &pkg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", pkgPath, err)
		}
		addNPM := func(deps map[string]string) {
			for name, rawVer := range deps {
				if seen["npm:"+name] {
					continue
				}
				seen["npm:"+name] = true
				targets = append(targets, Target{
					Name:      name,
					Source:    SourceNPM,
					Ecosystem: "js/ts",
					Current:   normalizeVersion(rawVer),
					Presets:   []string{presetLabel},
					Files:     []string{"package.json"},
					Repo:      knownRepos[name],
				})
			}
		}
		addNPM(pkg.Dependencies)
		addNPM(pkg.DevDependencies)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", pkgPath, err)
	}

	// 2. pyproject.toml
	pyPath := filepath.Join(dir, "pyproject.toml")
	if data, err := os.ReadFile(pyPath); err == nil {
		for _, t := range parsePythonDeps(string(data), "pyproject.toml", presetLabel) {
			if seen["pypi:"+t.Name] {
				continue
			}
			seen["pypi:"+t.Name] = true
			targets = append(targets, t)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", pyPath, err)
	}

	// 3. pom.xml (Maven)
	pomPath := filepath.Join(dir, "pom.xml")
	if data, err := os.ReadFile(pomPath); err == nil {
		parsed, err := parseMavenDeps(data, "pom.xml", presetLabel)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", pomPath, err)
		}
		for _, t := range parsed {
			if seen["maven:"+t.Name] {
				continue
			}
			seen["maven:"+t.Name] = true
			targets = append(targets, t)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", pomPath, err)
	}

	// 4. *.csproj (NuGet)
	csprojFiles, _ := filepath.Glob(filepath.Join(dir, "*.csproj"))
	sort.Strings(csprojFiles)
	for _, csprojPath := range csprojFiles {
		data, err := os.ReadFile(csprojPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", csprojPath, err)
		}
		rel := filepath.Base(csprojPath)
		parsed, err := parseNuGetDeps(data, rel, presetLabel)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", csprojPath, err)
		}
		for _, t := range parsed {
			if seen["nuget:"+t.Name] {
				continue
			}
			seen["nuget:"+t.Name] = true
			targets = append(targets, t)
		}
	}

	// 5. Matching runtime binaries from .qakit.json preset/modules (or go.mod).
	activeTags := make(map[string]bool)
	if manifest.Preset != "" {
		activeTags[manifest.Preset] = true
	}
	for _, m := range manifest.Modules {
		activeTags[m] = true
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		activeTags["go-api"] = true
	}
	for _, rt := range runtimeTools() {
		matched := false
		for _, p := range rt.Presets {
			if activeTags[p] {
				matched = true
				break
			}
		}
		if matched && !seen["runtime:"+rt.Name] {
			seen["runtime:"+rt.Name] = true
			targets = append(targets, rt)
		}
	}

	sortTargets(targets)
	return targets, nil
}

func sortTargets(targets []Target) {
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Ecosystem != targets[j].Ecosystem {
			return targets[i].Ecosystem < targets[j].Ecosystem
		}
		return targets[i].Name < targets[j].Name
	})
}

// pyDepPattern matches PEP 508 entries like `"pytest>=8.3.0"` in pyproject.toml.
var pyDepPattern = regexp.MustCompile(`"([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:>=|==|~=|<=)\s*([0-9]+(?:\.[0-9]+)*)"`)

var biomeSchemaRe = regexp.MustCompile(`biomejs\.dev/schemas/([0-9]+(?:\.[0-9]+)*)/schema\.json`)

// DetectBiomeSchemaDrifts compares biome.json "$schema" versions against the
// "@biomejs/biome" version pinned in the sibling package.json.
func DetectBiomeSchemaDrifts(dir string, presetsMode bool) []SchemaDrift {
	var pairs [][2]string
	if presetsMode {
		matches, _ := filepath.Glob(filepath.Join(dir, "assets", "presets", "*", "files", "biome.json"))
		sort.Strings(matches)
		for _, bj := range matches {
			pairs = append(pairs, [2]string{bj, filepath.Join(filepath.Dir(bj), "package.json")})
		}
	} else {
		bj := filepath.Join(dir, "biome.json")
		pj := filepath.Join(dir, "package.json")
		if _, err := os.Stat(bj); err == nil {
			pairs = append(pairs, [2]string{bj, pj})
		}
	}

	var drifts []SchemaDrift
	for _, p := range pairs {
		bData, err := os.ReadFile(p[0])
		if err != nil {
			continue
		}
		m := biomeSchemaRe.FindSubmatch(bData)
		if m == nil {
			continue
		}
		schemaVer := string(m[1])

		pData, err := os.ReadFile(p[1])
		if err != nil {
			continue
		}
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(pData, &pkg) != nil {
			continue
		}
		rawBiome := pkg.DevDependencies["@biomejs/biome"]
		if rawBiome == "" {
			rawBiome = pkg.Dependencies["@biomejs/biome"]
		}
		pkgVer := normalizeVersion(rawBiome)
		if pkgVer == "" || pkgVer == schemaVer {
			continue
		}
		rel, rerr := filepath.Rel(dir, p[0])
		if rerr != nil {
			rel = p[0]
		}
		drifts = append(drifts, SchemaDrift{
			File:           filepath.ToSlash(rel),
			Tool:           "@biomejs/biome",
			SchemaVersion:  schemaVer,
			PackageVersion: pkgVer,
		})
	}
	return drifts
}

var requiresPythonRe = regexp.MustCompile(`(?m)^\s*requires-python\s*=\s*"([^"]+)"`)

// DetectRuntimeMinVersionDrifts compares declared runtime floors (engines.node
// in package.json and requires-python in pyproject.toml) against doctorMins
// (typically doctor.MinVersions()).
func DetectRuntimeMinVersionDrifts(dir string, presetsMode bool, doctorMins map[string]string) []RuntimeDrift {
	if len(doctorMins) == 0 {
		return nil
	}
	var pkgFiles, pyFiles []string
	if presetsMode {
		pkgFiles, _ = filepath.Glob(filepath.Join(dir, "assets", "presets", "*", "files", "package.json"))
		pyFiles, _ = filepath.Glob(filepath.Join(dir, "assets", "presets", "*", "files", "pyproject.toml.tmpl"))
		sort.Strings(pkgFiles)
		sort.Strings(pyFiles)
	} else {
		if p := filepath.Join(dir, "package.json"); fileExists(p) {
			pkgFiles = append(pkgFiles, p)
		}
		if p := filepath.Join(dir, "pyproject.toml"); fileExists(p) {
			pyFiles = append(pyFiles, p)
		}
	}

	var drifts []RuntimeDrift
	if docNode := normalizeVersion(doctorMins["node"]); docNode != "" {
		for _, pf := range pkgFiles {
			data, err := os.ReadFile(pf)
			if err != nil {
				continue
			}
			var pkg struct {
				Engines map[string]string `json:"engines"`
			}
			if json.Unmarshal(data, &pkg) != nil {
				continue
			}
			decl := normalizeVersion(pkg.Engines["node"])
			if decl == "" || decl == docNode {
				continue
			}
			rel, rerr := filepath.Rel(dir, pf)
			if rerr != nil {
				rel = pf
			}
			drifts = append(drifts, RuntimeDrift{
				File:      filepath.ToSlash(rel),
				Runtime:   "node",
				Declared:  decl,
				DoctorMin: docNode,
			})
		}
	}
	if docPy := normalizeVersion(doctorMins["python"]); docPy != "" {
		for _, pyf := range pyFiles {
			data, err := os.ReadFile(pyf)
			if err != nil {
				continue
			}
			m := requiresPythonRe.FindSubmatch(data)
			if m == nil {
				continue
			}
			decl := normalizeVersion(string(m[1]))
			if decl == "" || decl == docPy {
				continue
			}
			rel, rerr := filepath.Rel(dir, pyf)
			if rerr != nil {
				rel = pyf
			}
			drifts = append(drifts, RuntimeDrift{
				File:      filepath.ToSlash(rel),
				Runtime:   "python",
				Declared:  decl,
				DoctorMin: docPy,
			})
		}
	}
	return drifts
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func discoverPythonTargets(root string) ([]Target, error) {
	matches, _ := filepath.Glob(filepath.Join(root, "assets", "presets", "*", "files", "pyproject.toml.tmpl"))
	sort.Strings(matches)

	byName := make(map[string]*Target)
	versions := make(map[string]map[string]struct{})
	for _, fullPath := range matches {
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", fullPath, err)
		}
		preset := filepath.Base(filepath.Dir(filepath.Dir(fullPath)))
		relPath, rerr := filepath.Rel(root, fullPath)
		if rerr != nil {
			relPath = fullPath
		}
		relPath = filepath.ToSlash(relPath)
		for _, dep := range parsePythonDeps(string(data), relPath, preset) {
			mergeDiscoveredTarget(byName, versions, dep)
		}
	}
	return finalizeDiscoveredTargets(byName, versions), nil
}

func discoverMavenTargets(root string) ([]Target, error) {
	var matches []string
	for _, pat := range []string{"pom.xml.tmpl", "pom.xml"} {
		m, _ := filepath.Glob(filepath.Join(root, "assets", "presets", "*", "files", pat))
		matches = append(matches, m...)
	}
	sort.Strings(matches)

	byName := make(map[string]*Target)
	versions := make(map[string]map[string]struct{})
	for _, fullPath := range matches {
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", fullPath, err)
		}
		preset := filepath.Base(filepath.Dir(filepath.Dir(fullPath)))
		relPath, rerr := filepath.Rel(root, fullPath)
		if rerr != nil {
			relPath = fullPath
		}
		relPath = filepath.ToSlash(relPath)
		deps, err := parseMavenDeps(data, relPath, preset)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", fullPath, err)
		}
		for _, dep := range deps {
			mergeDiscoveredTarget(byName, versions, dep)
		}
	}
	return finalizeDiscoveredTargets(byName, versions), nil
}

func discoverNuGetTargets(root string) ([]Target, error) {
	var matches []string
	for _, pat := range []string{"*.csproj.tmpl", "*.csproj"} {
		m, _ := filepath.Glob(filepath.Join(root, "assets", "presets", "*", "files", pat))
		matches = append(matches, m...)
	}
	sort.Strings(matches)

	byName := make(map[string]*Target)
	versions := make(map[string]map[string]struct{})
	for _, fullPath := range matches {
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", fullPath, err)
		}
		preset := filepath.Base(filepath.Dir(filepath.Dir(fullPath)))
		relPath, rerr := filepath.Rel(root, fullPath)
		if rerr != nil {
			relPath = fullPath
		}
		relPath = filepath.ToSlash(relPath)
		deps, err := parseNuGetDeps(data, relPath, preset)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", fullPath, err)
		}
		for _, dep := range deps {
			mergeDiscoveredTarget(byName, versions, dep)
		}
	}
	return finalizeDiscoveredTargets(byName, versions), nil
}

func mergeDiscoveredTarget(byName map[string]*Target, versions map[string]map[string]struct{}, dep Target) {
	t, ok := byName[dep.Name]
	if !ok {
		cp := dep
		cp.Presets = append([]string(nil), dep.Presets...)
		cp.Files = append([]string(nil), dep.Files...)
		byName[dep.Name] = &cp
		versions[dep.Name] = map[string]struct{}{dep.Current: {}}
		return
	}
	for _, p := range dep.Presets {
		t.Presets = appendUnique(t.Presets, p)
	}
	for _, f := range dep.Files {
		t.Files = appendUnique(t.Files, f)
	}
	versions[dep.Name][dep.Current] = struct{}{}
	if compareSemver(dep.Current, t.Current) < 0 {
		t.Current = dep.Current
	}
}

func finalizeDiscoveredTargets(byName map[string]*Target, versions map[string]map[string]struct{}) []Target {
	out := make([]Target, 0, len(byName))
	for name, t := range byName {
		sort.Strings(t.Presets)
		sort.Strings(t.Files)
		if len(versions[name]) > 1 {
			vers := make([]string, 0, len(versions[name]))
			for v := range versions[name] {
				vers = append(vers, v)
			}
			sort.Strings(vers)
			t.Notes = fmt.Sprintf("version drift across presets: %s", strings.Join(vers, ", "))
		}
		out = append(out, *t)
	}
	return out
}

type mavenProperties map[string]string

func (p *mavenProperties) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	props := make(map[string]string)
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			var val string
			if err := d.DecodeElement(&val, &el); err != nil {
				return err
			}
			props[el.Name.Local] = strings.TrimSpace(val)
		case xml.EndElement:
			if el.Name == start.Name {
				*p = props
				return nil
			}
		}
	}
}

type mavenProject struct {
	Properties   mavenProperties `xml:"properties"`
	Dependencies []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	} `xml:"dependencies>dependency"`
	Plugins []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	} `xml:"build>plugins>plugin"`
}

func resolveMavenProperty(raw string, props mavenProperties) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}") {
		key := s[2 : len(s)-1]
		if v, ok := props[key]; ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	return s
}

func parseMavenDeps(data []byte, relPath, preset string) ([]Target, error) {
	var pom mavenProject
	if err := xml.Unmarshal(data, &pom); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var out []Target
	add := func(groupID, artifactID, rawVer string) {
		g := strings.TrimSpace(groupID)
		a := strings.TrimSpace(artifactID)
		if g == "" || a == "" || strings.Contains(g, "{{") || strings.Contains(a, "{{") {
			return
		}
		ver := resolveMavenProperty(rawVer, pom.Properties)
		if ver == "" {
			return
		}
		coord := g + ":" + a
		if seen[coord] {
			return
		}
		seen[coord] = true
		out = append(out, Target{
			Name:      coord,
			Source:    SourceMaven,
			Ecosystem: "java",
			Current:   normalizeVersion(ver),
			Presets:   []string{preset},
			Files:     []string{relPath},
			Repo:      knownRepos[coord],
		})
	}
	for _, d := range pom.Dependencies {
		add(d.GroupID, d.ArtifactID, d.Version)
	}
	for _, p := range pom.Plugins {
		add(p.GroupID, p.ArtifactID, p.Version)
	}
	return out, nil
}

type csprojProject struct {
	ItemGroups []struct {
		PackageReferences []struct {
			Include        string `xml:"Include,attr"`
			VersionAttr    string `xml:"Version,attr"`
			VersionElement string `xml:"Version"`
		} `xml:"PackageReference"`
	} `xml:"ItemGroup"`
}

func parseNuGetDeps(data []byte, relPath, preset string) ([]Target, error) {
	var proj csprojProject
	if err := xml.Unmarshal(data, &proj); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var out []Target
	for _, ig := range proj.ItemGroups {
		for _, pr := range ig.PackageReferences {
			name := strings.TrimSpace(pr.Include)
			rawVer := strings.TrimSpace(pr.VersionAttr)
			if rawVer == "" {
				rawVer = strings.TrimSpace(pr.VersionElement)
			}
			if name == "" || rawVer == "" || strings.Contains(rawVer, "$(") {
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, Target{
				Name:      name,
				Source:    SourceNuGet,
				Ecosystem: "dotnet",
				Current:   normalizeVersion(rawVer),
				Presets:   []string{preset},
				Files:     []string{relPath},
				Repo:      knownRepos[name],
			})
		}
	}
	return out, nil
}

func parsePythonDeps(content, relPath, preset string) []Target {
	seen := make(map[string]bool)
	var out []Target
	for _, m := range pyDepPattern.FindAllStringSubmatch(content, -1) {
		name, ver := m[1], m[2]
		if name == "setuptools" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Target{
			Name:      name,
			Source:    SourcePyPI,
			Ecosystem: "python",
			Current:   ver,
			Presets:   []string{preset},
			Files:     []string{relPath},
			Repo:      knownRepos[name],
		})
	}
	return out
}

// FilterTargets restricts targets to those whose name, preset, or ecosystem
// matches any of the comma-separated filters (case-insensitive).
func FilterTargets(targets []Target, filterCSV string) []Target {
	if strings.TrimSpace(filterCSV) == "" {
		return targets
	}
	var tokens []string
	for _, tok := range strings.Split(filterCSV, ",") {
		tok = strings.ToLower(strings.TrimSpace(tok))
		if tok != "" {
			tokens = append(tokens, tok)
		}
	}
	if len(tokens) == 0 {
		return targets
	}
	var filtered []Target
	for _, t := range targets {
		if matchesAny(t, tokens) {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

func matchesAny(t Target, tokens []string) bool {
	name := strings.ToLower(t.Name)
	eco := strings.ToLower(t.Ecosystem)
	for _, tok := range tokens {
		if strings.Contains(name, tok) || eco == tok {
			return true
		}
		for _, p := range t.Presets {
			if strings.ToLower(p) == tok {
				return true
			}
		}
	}
	return false
}

func appendUnique(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}
