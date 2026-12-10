package lockfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := File{
		SchemaVersion: SchemaVersion,
		Overlay: &Overlay{
			Source:     "https://example.com/team/overlay.git#main",
			Commit:     strings.Repeat("ab", 20),
			ResolvedAt: "2026-01-02T03:04:05Z",
		},
	}
	if err := Save(dir, in); err != nil {
		t.Fatalf("Save: %v", err)
	}

	out, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out.Overlay == nil || out.Overlay.Source != in.Overlay.Source || out.Commit() != in.Overlay.Commit || out.Overlay.ResolvedAt != in.Overlay.ResolvedAt {
		t.Fatalf("round trip mismatch: %+v", out)
	}

	// The file is LF-only JSON with a trailing newline (portable in git).
	raw, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatalf("read lockfile: %v", err)
	}
	if strings.Contains(string(raw), "\r\n") || !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("lockfile must be LF-normalized with a trailing newline: %q", string(raw))
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("lockfile is not valid JSON: %v", err)
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	f, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("missing lockfile must not error: %v", err)
	}
	if f.Overlay != nil || f.Commit() != "" {
		t.Fatalf("expected empty lockfile, got %+v", f)
	}
}

func TestSaveRejectsInvalidCommit(t *testing.T) {
	dir := t.TempDir()
	cases := []string{"", "not-a-sha", "1234", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}
	for _, commit := range cases {
		err := Save(dir, File{Overlay: &Overlay{Source: "https://example.com/o.git", Commit: commit}})
		if err == nil {
			t.Fatalf("commit %q must be rejected", commit)
		}
	}
	if _, statErr := os.Stat(Path(dir)); !os.IsNotExist(statErr) {
		t.Fatalf("rejected lockfile must not be written to disk")
	}

	// 64-hex (SHA-256 git object names) is accepted.
	if err := Save(dir, File{Overlay: &Overlay{Source: "https://example.com/o.git", Commit: strings.Repeat("0", 64)}}); err != nil {
		t.Fatalf("64-hex commit must be accepted: %v", err)
	}
}

func TestSaveRejectsEmptySourceAndBadSchema(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, File{Overlay: &Overlay{Source: " ", Commit: strings.Repeat("a", 40)}}); err == nil {
		t.Fatal("empty overlay source must be rejected")
	}
	if err := Save(dir, File{SchemaVersion: 99}); err == nil {
		t.Fatal("unsupported schema version must be rejected")
	}

	// A hand-edited lockfile with a bad commit fails loudly instead of pinning garbage.
	raw := []byte(`{"schemaVersion":1,"overlay":{"source":"https://x.git","commit":"../../etc/passwd"}}`)
	if err := os.WriteFile(Path(dir), raw, 0o644); err != nil {
		t.Fatalf("write tampered lockfile: %v", err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "not a git object name") {
		t.Fatalf("expected commit validation error, got %v", err)
	}
}

func TestPathIsNextToManifest(t *testing.T) {
	dir := filepath.Join("some", "repo")
	if got := Path(dir); got != filepath.Join(dir, ".qakit.overlay.lock") {
		t.Fatalf("unexpected lockfile path: %q", got)
	}
}
