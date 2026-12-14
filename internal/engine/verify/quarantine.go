package verify

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// QuarantineFileName is the optional flaky-gate quarantine manifest at the repo root.
const QuarantineFileName = ".qakit.quarantine.json"

// QuarantineSchemaVersion is the supported schema version for .qakit.quarantine.json.
const QuarantineSchemaVersion = 1

// MaxQuarantineDays is the furthest an entry's expires date may lie in the
// future. Quarantine is for stabilizing a known-flaky gate, not for muting it
// indefinitely: a longer horizon is rejected and fails `qakit verify`.
const MaxQuarantineDays = 30

// QuarantineEntry temporarily quarantines one known-flaky verify gate until Expires.
// Quarantined gates still execute on every `qakit verify`, but failures do not
// block the build until Expires passes (at which point the expired entry fails
// the run until removed or stabilized).
type QuarantineEntry struct {
	Gate    string `json:"gate"`
	Owner   string `json:"owner"`
	Expires string `json:"expires"` // YYYY-MM-DD (UTC)
	Reason  string `json:"reason"`
}

// QuarantineFile is the on-disk .qakit.quarantine.json document.
type QuarantineFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Entries       []QuarantineEntry `json:"entries"`
}

// LoadQuarantine reads and validates .qakit.quarantine.json from dir.
// A missing file returns an empty QuarantineFile and nil error.
func LoadQuarantine(dir string) (QuarantineFile, error) {
	path := filepath.Join(dir, QuarantineFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return QuarantineFile{}, nil
		}
		return QuarantineFile{}, fmt.Errorf("read %s: %w", QuarantineFileName, err)
	}
	var qf QuarantineFile
	if err := json.Unmarshal(raw, &qf); err != nil {
		return QuarantineFile{}, fmt.Errorf("parse %s: %w", QuarantineFileName, err)
	}
	return ValidateQuarantine(qf)
}

// SaveQuarantine validates qf (entry structure plus the MaxQuarantineDays
// horizon) and writes .qakit.quarantine.json atomically. It is the single writer
// used by `qakit quarantine`: every entry it accepts is one `qakit verify`
// accepts.
func SaveQuarantine(dir string, qf QuarantineFile, now time.Time) error {
	if qf.SchemaVersion == 0 {
		qf.SchemaVersion = QuarantineSchemaVersion
	}
	if qf.Entries == nil {
		qf.Entries = []QuarantineEntry{}
	}
	if _, err := ValidateQuarantine(qf); err != nil {
		return err
	}
	if err := validateQuarantineHorizon(qf, now); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(qf, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", QuarantineFileName, err)
	}
	raw = append(raw, '\n')
	if werr := manifest.WriteFileAtomic(filepath.Join(dir, QuarantineFileName), raw, 0o644); werr != nil {
		return fmt.Errorf("write %s: %w", QuarantineFileName, werr)
	}
	return nil
}

// DeleteQuarantine removes .qakit.quarantine.json. A missing file is not an error.
func DeleteQuarantine(dir string) error {
	if err := os.Remove(filepath.Join(dir, QuarantineFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", QuarantineFileName, err)
	}
	return nil
}

// ConfiguredGateNames lists the gates `qakit verify` would run in dir without
// executing them, including repo-conditional gates such as golangci-lint. It
// lets `qakit quarantine add` warn about a gate name that matches nothing.
func ConfiguredGateNames(dir string) ([]string, error) {
	prev, err := manifest.Load(dir)
	if err != nil {
		return nil, err
	}
	gates := resolveManifestGates(prev, dir, nil, nil)
	names := make([]string, 0, len(gates))
	for _, g := range gates {
		names = append(names, g.Name)
	}
	return names, nil
}

// ValidateQuarantine checks an in-memory document with the exact rules
// LoadQuarantine applies to the file on disk.
func ValidateQuarantine(qf QuarantineFile) (QuarantineFile, error) {
	if qf.SchemaVersion != QuarantineSchemaVersion {
		return QuarantineFile{}, fmt.Errorf("unsupported %s schemaVersion %d (supported: %d)", QuarantineFileName, qf.SchemaVersion, QuarantineSchemaVersion)
	}
	seen := map[string]bool{}
	for i, e := range qf.Entries {
		gate := strings.TrimSpace(e.Gate)
		if gate == "" {
			return QuarantineFile{}, fmt.Errorf("%s entry %d: gate must not be empty", QuarantineFileName, i)
		}
		if seen[gate] {
			return QuarantineFile{}, fmt.Errorf("%s entry %d: duplicate quarantine entry for gate %q", QuarantineFileName, i, gate)
		}
		seen[gate] = true
		if strings.TrimSpace(e.Owner) == "" {
			return QuarantineFile{}, fmt.Errorf("%s entry %q: owner is required", QuarantineFileName, gate)
		}
		if strings.TrimSpace(e.Reason) == "" {
			return QuarantineFile{}, fmt.Errorf("%s entry %q: reason is required", QuarantineFileName, gate)
		}
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(e.Expires)); err != nil {
			return QuarantineFile{}, fmt.Errorf("%s entry %q: expires %q must be YYYY-MM-DD", QuarantineFileName, gate, e.Expires)
		}
	}
	return qf, nil
}

// validateQuarantineHorizon rejects entries whose expires date lies more than
// MaxQuarantineDays after now (UTC date).
func validateQuarantineHorizon(qf QuarantineFile, now time.Time) error {
	today := utcDate(now)
	limit := today.AddDate(0, 0, MaxQuarantineDays)
	for _, e := range qf.Entries {
		exp, err := time.Parse("2006-01-02", strings.TrimSpace(e.Expires))
		if err != nil {
			continue // LoadQuarantine already rejected malformed dates
		}
		if exp.After(limit) {
			return fmt.Errorf("%s entry %q: expires %s is more than %d days ahead (latest allowed: %s); quarantine is time-bounded, stabilize the gate or renew the entry later", QuarantineFileName, strings.TrimSpace(e.Gate), strings.TrimSpace(e.Expires), MaxQuarantineDays, limit.Format("2006-01-02"))
		}
	}
	return nil
}

func utcDate(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// partitionQuarantine splits entries into active (today <= expires) and expired
// (today > expires) relative to now (UTC date).
func partitionQuarantine(qf QuarantineFile, now time.Time) (active map[string]QuarantineEntry, expired []string) {
	if len(qf.Entries) == 0 {
		return nil, nil
	}
	today := utcDate(now)
	active = map[string]QuarantineEntry{}
	for _, e := range qf.Entries {
		gate := strings.TrimSpace(e.Gate)
		exp, err := time.Parse("2006-01-02", strings.TrimSpace(e.Expires))
		if err != nil {
			continue
		}
		if today.After(exp) {
			expired = append(expired, gate)
		} else {
			active[gate] = e
		}
	}
	sort.Strings(expired)
	return active, expired
}
