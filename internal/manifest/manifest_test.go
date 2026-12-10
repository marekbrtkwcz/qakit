package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSHA256Hex(t *testing.T) {
	// Known SHA-256 of empty input.
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := SHA256Hex(nil); got != emptyHash {
		t.Fatalf("SHA256Hex(nil) = %q, want %q", got, emptyHash)
	}
	if got := SHA256Hex([]byte("qakit")); len(got) != 64 {
		t.Fatalf("expected 64-char hex digest, got %q", got)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()

	in := Manifest{
		QakitVersion: "0.3.0",
		Preset:       "web-e2e",
		Modules:      []string{"ci-pipeline", "ux-wcag"},
		Adapters:     []string{"agy", "claude"},
		Files: map[string]FileEntry{
			"AGENTS.md": {SHA256: SHA256Hex([]byte("# Overlay\n")), Managed: false},
			"CLAUDE.md": {SHA256: SHA256Hex([]byte("@AGENTS.md\n")), Managed: true},
		},
	}

	if err := Save(dir, in); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatalf("read saved manifest: %v", err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Errorf("expected saved manifest to end with trailing newline")
	}

	out, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if out.SchemaVersion != SchemaVersion {
		t.Errorf("expected default SchemaVersion=%d, got %d", SchemaVersion, out.SchemaVersion)
	}
	if out.Preset != in.Preset || out.QakitVersion != in.QakitVersion {
		t.Errorf("round-trip mismatch: got %+v, want %+v", out, in)
	}
	if len(out.Files) != 2 || out.Files["AGENTS.md"].Managed || !out.Files["CLAUDE.md"].Managed {
		t.Errorf("unexpected loaded files: %+v", out.Files)
	}
}

func TestLoadErrorsAndNilFilesDefault(t *testing.T) {
	dir := t.TempDir()

	if _, err := Load(dir); err == nil {
		t.Fatalf("expected error loading missing manifest")
	}

	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{not-json"), 0o644); err != nil {
		t.Fatalf("seed corrupt manifest: %v", err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "parse .qakit.json") {
		t.Fatalf("expected parse error for corrupt manifest, got %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"schemaVersion":1,"preset":"ai-overlay"}`), 0o644); err != nil {
		t.Fatalf("seed minimal manifest: %v", err)
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatalf("Load minimal manifest: %v", err)
	}
	if m.Files == nil {
		t.Fatalf("expected non-nil Files map when omitted from JSON")
	}

	for _, badVer := range []string{`{"schemaVersion":99,"preset":"ai-overlay"}`, `{"schemaVersion":0,"preset":"ai-overlay"}`} {
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(badVer), 0o644); err != nil {
			t.Fatalf("seed bad schemaVersion manifest: %v", err)
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "unsupported .qakit.json schemaVersion") {
			t.Fatalf("expected unsupported schemaVersion error for %s, got %v", badVer, err)
		}
	}
}

func TestWriteFileAtomicCreatesOverwritesAndCleansTempFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sample.txt")

	if err := WriteFileAtomic(target, []byte("first\n"), 0o644); err != nil {
		t.Fatalf("first WriteFileAtomic: %v", err)
	}
	if err := WriteFileAtomic(target, []byte("second\n"), 0o644); err != nil {
		t.Fatalf("second WriteFileAtomic: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != "second\n" {
		t.Fatalf("expected overwritten content, got %q", string(got))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".qakit-tmp-") {
			t.Errorf("leftover temp file found: %s", e.Name())
		}
	}
}
