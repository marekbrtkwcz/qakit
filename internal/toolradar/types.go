// Package toolradar inspects QA tools and dependencies pinned across qakit
// presets and runtimes, queries upstream registries (npm, PyPI, Maven Central,
// NuGet, GitHub Releases), and reports available upgrades with release links
// and notes.
//
// It is a maintainer/developer utility (invoked via `qakit radar` or
// `go run ./cmd/toolradar`).
package toolradar

import "time"

// Source identifies the upstream registry queried for a tool's latest version.
type Source string

const (
	SourceNPM    Source = "npm"
	SourcePyPI   Source = "pypi"
	SourceMaven  Source = "maven"
	SourceNuGet  Source = "nuget"
	SourceGitHub Source = "github"
)

// Severity classifies the difference between the pinned version and latest.
type Severity string

const (
	SeverityMajor    Severity = "major"
	SeverityMinor    Severity = "minor"
	SeverityPatch    Severity = "patch"
	SeverityUpToDate Severity = "up-to-date"
	SeverityUnpinned Severity = "unpinned"
	SeverityError    Severity = "error"
)

// Target represents a single tracked dependency or binary tool in qakit.
type Target struct {
	Name      string   `json:"name"`
	Source    Source   `json:"source"`
	Ecosystem string   `json:"ecosystem"` // e.g. "js/ts", "python", "runtime"
	Current   string   `json:"current,omitempty"`
	Presets   []string `json:"presets,omitempty"`
	Files     []string `json:"files,omitempty"`
	Repo      string   `json:"repo,omitempty"`  // GitHub "owner/repo" for release links/notes
	Notes     string   `json:"notes,omitempty"` // e.g. version drift across presets
}

// Vulnerability represents a known advisory returned by OSV.dev for a pinned package.
type Vulnerability struct {
	ID      string `json:"id"`
	Summary string `json:"summary,omitempty"`
	URL     string `json:"url,omitempty"`
}

// SchemaDrift records a mismatch between a config file's $schema version (e.g.
// biome.json) and the corresponding package version in package.json.
type SchemaDrift struct {
	File           string `json:"file"`
	Tool           string `json:"tool"`
	SchemaVersion  string `json:"schemaVersion"`
	PackageVersion string `json:"packageVersion"`
}

// RuntimeDrift records a mismatch between a manifest's declared runtime floor
// (engines.node in package.json or requires-python in pyproject.toml) and the
// default MinVersion enforced by `qakit doctor`.
type RuntimeDrift struct {
	File      string `json:"file"`
	Runtime   string `json:"runtime"`
	Declared  string `json:"declared"`
	DoctorMin string `json:"doctorMin"`
}

// Result holds the outcome of checking a single Target against upstream.
type Result struct {
	Target          Target          `json:"target"`
	Latest          string          `json:"latest,omitempty"`
	Severity        Severity        `json:"severity"`
	ReleaseURL      string          `json:"releaseUrl,omitempty"`
	PublishedAt     string          `json:"publishedAt,omitempty"`
	ReleaseNotes    string          `json:"releaseNotes,omitempty"`
	Deprecated      string          `json:"deprecated,omitempty"`
	Archived        bool            `json:"archived,omitempty"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities,omitempty"`
	Error           string          `json:"error,omitempty"`
}

// Summary aggregates counts by severity for quick inspection.
type Summary struct {
	Total         int `json:"total"`
	Major         int `json:"major"`
	Minor         int `json:"minor"`
	Patch         int `json:"patch"`
	UpToDate      int `json:"upToDate"`
	Unpinned      int `json:"unpinned"`
	Errors        int `json:"errors"`
	Vulnerable    int `json:"vulnerable,omitempty"`
	Deprecated    int `json:"deprecated,omitempty"`
	SchemaDrifts  int `json:"schemaDrifts,omitempty"`
	RuntimeDrifts int `json:"runtimeDrifts,omitempty"`
}

// Report is the top-level output of a toolradar run.
type Report struct {
	GeneratedAt   time.Time      `json:"generatedAt"`
	Results       []Result       `json:"results"`
	SchemaDrifts  []SchemaDrift  `json:"schemaDrifts,omitempty"`
	RuntimeDrifts []RuntimeDrift `json:"runtimeDrifts,omitempty"`
	Summary       Summary        `json:"summary"`
}
