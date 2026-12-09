package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	FileName      = ".qakit.json"
	SchemaVersion = 1
)

// FileEntry tracks a file generated or seeded by qakit.
type FileEntry struct {
	SHA256  string `json:"sha256"`
	Managed bool   `json:"managed"`
}

// Manifest is stored in .qakit.json at the target repository root.
type Manifest struct {
	SchemaVersion int                  `json:"schemaVersion"`
	QakitVersion  string               `json:"qakitVersion"`
	Preset        string               `json:"preset"`
	Modules       []string             `json:"modules,omitempty"`
	Adapters      []string             `json:"adapters"`
	Files         map[string]FileEntry `json:"files"`
}

// SHA256Hex returns the lowercase hex-encoded SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Load reads .qakit.json from dir.
func Load(dir string) (Manifest, error) {
	p := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if m.Files == nil {
		m.Files = map[string]FileEntry{}
	}
	return m, nil
}

// Save writes .qakit.json to dir with stable indentation.
func Save(dir string, m Manifest) error {
	if m.SchemaVersion == 0 {
		m.SchemaVersion = SchemaVersion
	}
	if m.Files == nil {
		m.Files = map[string]FileEntry{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", FileName, err)
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, FileName), data, 0o644)
}
