package manifest

import (
	"os"
	"path/filepath"
	"runtime"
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

func assertNoTempLeftovers(t *testing.T, dir string) {
	t.Helper()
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

// Error paths of WriteFileAtomic (which writes .qakit.json): a missing target
// directory, a rename onto an existing directory, and Save into a missing
// directory — each must fail and leave no temp files behind.
func TestWriteFileAtomicErrorPaths(t *testing.T) {
	// 1. Target directory does not exist: CreateTemp fails.
	missingDir := filepath.Join(t.TempDir(), "no-such-dir")
	if err := WriteFileAtomic(filepath.Join(missingDir, "f.txt"), []byte("x"), 0o644); err == nil {
		t.Fatalf("expected error when target dir is missing")
	}

	// 2. Target path is an existing directory: the final rename fails and the
	//    temp file must be cleaned up.
	dir := t.TempDir()
	target := filepath.Join(dir, "occupied")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("mkdir occupied: %v", err)
	}
	if err := WriteFileAtomic(target, []byte("x"), 0o644); err == nil {
		t.Fatalf("expected rename onto a directory to fail")
	}
	assertNoTempLeftovers(t, dir)

	// 3. Save into a missing directory surfaces the same error.
	if err := Save(missingDir, Manifest{Preset: "ai-overlay", Adapters: []string{"agy"}}); err == nil {
		t.Fatalf("expected Save into missing dir to fail")
	}
}

func TestWriteFileAtomicAppliesPerm(t *testing.T) {
	if runtime.GOOS == "windows" {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="Unix permission bits do not exist on Windows"
		t.Skip("Unix permission bits are not meaningful on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "mode.txt")
	if err := WriteFileAtomic(target, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected mode 0600, got %o", perm)
	}
}

// TestLoadDoesNotValidateGates verifies that a manifest with a malformed
// verify gate still loads (validation happens in verify.Run, not Load, so
// status/sync/doctor keep working on a manifest with a bad gate).
func TestLoadDoesNotValidateGates(t *testing.T) {
	dir := t.TempDir()
	raw := `{
  "schemaVersion": 1,
  "qakitVersion": "dev",
  "preset": "ai-overlay",
  "adapters": ["vibe"],
  "verify": {"gates": [{"name": "", "command": []}]},
  "files": {}
}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatalf("Load should not reject a malformed gate: %v", err)
	}
	if m.Preset != "ai-overlay" {
		t.Fatalf("Preset = %q, want ai-overlay", m.Preset)
	}
}

func TestVerifyGateValidateRejectsEmptyExecutable(t *testing.T) {
	g := VerifyGate{Name: "lint", Command: []string{"  ", "arg"}}
	if err := g.Validate(); err == nil {
		t.Fatal("expected Validate to reject a gate whose command[0] is blank")
	}
}

func TestVerifyGateValidateTags(t *testing.T) {
	valid := VerifyGate{Name: "tests", Command: []string{"true"}, Tags: []string{"smoke", "regression"}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("single-word tags must validate, got %v", err)
	}
	// Tags are requested comma-separated on the CLI (--tags a,b), so a tag
	// containing a comma or whitespace could never be matched exactly.
	for name, tags := range map[string][]string{
		"empty entry":  {"smoke", ""},
		"blank entry":  {"   "},
		"with comma":   {"smoke,fast"},
		"with space":   {"slow api"},
		"with tab":     {"slow\tapi"},
	} {
		g := VerifyGate{Name: "tests", Command: []string{"true"}, Tags: tags}
		if err := g.Validate(); err == nil || !strings.Contains(err.Error(), "tags") {
			t.Errorf("%s: expected a tags validation error, got %v", name, err)
		}
	}
}

func TestPyramidConfigValidate(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	if err := (PyramidConfig{MinUnitPct: f(50), MaxE2ePct: f(10)}).Validate(); err != nil {
		t.Fatalf("valid thresholds must pass, got %v", err)
	}
	for name, c := range map[string]PyramidConfig{
		"negative minUnitPct": {MinUnitPct: f(-1)},
		"over 100 maxE2ePct":  {MaxE2ePct: f(100.5)},
		"over 100 minUnitPct": {MinUnitPct: f(150)},
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
	if err := (PyramidConfig{}).Validate(); err != nil {
		t.Fatalf("empty config must pass, got %v", err)
	}
}
