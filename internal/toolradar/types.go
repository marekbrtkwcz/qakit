// Package toolradar inspects QA tools and dependencies pinned across qakit
// presets and runtimes, queries upstream registries (npm, PyPI, GitHub
// Releases), and reports available upgrades with release links and notes.
//
// It is a maintainer/developer utility (invoked via `go run ./cmd/toolradar`)
// and is intentionally not linked into the offline-first `qakit` binary.
package toolradar

import "time"

// Source identifies the upstream registry queried for a tool's latest version.
type Source string

const (
	SourceNPM    Source = "npm"
	SourcePyPI   Source = "pypi"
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

// Result holds the outcome of checking a single Target against upstream.
type Result struct {
	Target       Target   `json:"target"`
	Latest       string   `json:"latest,omitempty"`
	Severity     Severity `json:"severity"`
	ReleaseURL   string   `json:"releaseUrl,omitempty"`
	PublishedAt  string   `json:"publishedAt,omitempty"`
	ReleaseNotes string   `json:"releaseNotes,omitempty"`
	Error        string   `json:"error,omitempty"`
}

// Summary aggregates counts by severity for quick inspection.
type Summary struct {
	Total    int `json:"total"`
	Major    int `json:"major"`
	Minor    int `json:"minor"`
	Patch    int `json:"patch"`
	UpToDate int `json:"upToDate"`
	Unpinned int `json:"unpinned"`
	Errors   int `json:"errors"`
}

// Report is the top-level output of a toolradar run.
type Report struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Results     []Result  `json:"results"`
	Summary     Summary   `json:"summary"`
}
