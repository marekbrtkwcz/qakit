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
)

// QuarantineFileName is the optional flaky-gate quarantine manifest at the repo root.
const QuarantineFileName = ".qakit.quarantine.json"

// QuarantineSchemaVersion is the supported schema version for .qakit.quarantine.json.
const QuarantineSchemaVersion = 1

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

// partitionQuarantine splits entries into active (today <= expires) and expired
// (today > expires) relative to now (UTC date).
func partitionQuarantine(qf QuarantineFile, now time.Time) (active map[string]QuarantineEntry, expired []string) {
	if len(qf.Entries) == 0 {
		return nil, nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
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
