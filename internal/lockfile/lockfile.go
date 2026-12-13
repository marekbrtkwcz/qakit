// Package lockfile stores the pinned commit of an external team overlay.
//
// .qakit.overlay.lock is committed next to .qakit.json and is the source of
// truth for the overlay pin: qakit refuses to silently float to a newer
// upstream commit, reuses the cached clone offline, and only moves the pin on
// an explicit `qakit overlay update`.
package lockfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// FileName is the lockfile name written at the repository root.
const FileName = ".qakit.overlay.lock"

// SchemaVersion is the supported lockfile schema version.
const SchemaVersion = 1

// gitCommitRe matches a git object name: 40 hex chars (SHA-1) or 64 (SHA-256).
var gitCommitRe = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)

// Overlay pins one external overlay source to an exact commit.
type Overlay struct {
	Source string `json:"source"`
	Commit string `json:"commit"`
	// ResolvedAt is when the pin was last moved (RFC 3339, UTC).
	ResolvedAt string `json:"resolvedAt,omitempty"`
}

// File is the on-disk lockfile document.
type File struct {
	SchemaVersion int      `json:"schemaVersion"`
	Overlay       *Overlay `json:"overlay,omitempty"`
}

// Path returns the lockfile path inside dir.
func Path(dir string) string {
	return filepath.Join(dir, FileName)
}

// ValidCommit reports whether commit looks like a git object name.
func ValidCommit(commit string) bool {
	return gitCommitRe.MatchString(commit)
}

// Load reads the lockfile from dir. A missing lockfile yields the zero File and
// no error: repositories without an overlay (or initialized before the
// lockfile existed) stay valid.
func Load(dir string) (File, error) {
	raw, err := os.ReadFile(Path(dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return File{}, nil
		}
		return File{}, fmt.Errorf("read %s: %w", FileName, err)
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return File{}, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if err := f.Validate(); err != nil {
		return File{}, err
	}
	if f.Overlay != nil {
		ov := *f.Overlay
		ov.Source = strings.TrimSpace(ov.Source)
		ov.Commit = strings.TrimSpace(ov.Commit)
		f.Overlay = &ov
	}
	return f, nil
}

// Validate checks schema version and overlay fields.
func (f File) Validate() error {
	if f.SchemaVersion != 0 && f.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported %s schemaVersion %d (supported: %d); upgrade qakit to read it", FileName, f.SchemaVersion, SchemaVersion)
	}
	if f.Overlay == nil {
		return nil
	}
	if strings.TrimSpace(f.Overlay.Source) == "" {
		return fmt.Errorf("%s: overlay source must not be empty", FileName)
	}
	if !ValidCommit(strings.TrimSpace(f.Overlay.Commit)) {
		return fmt.Errorf("%s: overlay commit %q is not a git object name", FileName, f.Overlay.Commit)
	}
	return nil
}

// Commit returns the pinned overlay commit, or "" when nothing is pinned.
func (f File) Commit() string {
	if f.Overlay == nil {
		return ""
	}
	return strings.TrimSpace(f.Overlay.Commit)
}

// Save writes the lockfile atomically with LF-normalized JSON.
func Save(dir string, f File) error {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = SchemaVersion
	}
	if f.Overlay != nil {
		ov := *f.Overlay
		ov.Source = strings.TrimSpace(ov.Source)
		ov.Commit = strings.TrimSpace(ov.Commit)
		f.Overlay = &ov
	}
	if err := f.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", FileName, err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	return manifest.WriteFileAtomic(Path(dir), data, 0o644)
}
