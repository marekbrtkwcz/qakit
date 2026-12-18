package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func genCLIRepo(t *testing.T, preset string) string {
	t.Helper()
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        preset,
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCLIGenTest(t *testing.T) {
	t.Parallel()
	dir := genCLIRepo(t, "web-e2e")

	out, _, err := runCLI("gen", "test", "tests/api/login.spec.ts", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("gen test: %v", err)
	}
	if !strings.Contains(out, "path=tests/api/login.spec.ts") || !strings.Contains(out, `test="login"`) {
		t.Fatalf("unexpected plain output:\n%s", out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "tests", "api", "login.spec.ts"))
	if err != nil || !strings.Contains(string(data), "src/fixtures/test.js") {
		t.Fatalf("generated file missing fixture import: %v\n%s", err, data)
	}

	// JSON mode carries the structured result.
	out, _, err = runCLI("gen", "test", "tests/logout.spec.ts", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("gen --json: %v", err)
	}
	var res engine.GenResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("stdout must be a GenResult: %v\n%s", err, out)
	}
	if res.Action != engine.ActionCreate || res.Preset != "web-e2e" || res.TestName != "logout" {
		t.Fatalf("unexpected GenResult: %+v", res)
	}

	// Existing file: exit code 3 (conflicts) with a hint about --force.
	_, _, err = runCLI("gen", "test", "tests/logout.spec.ts", "--dir", dir, "--plain")
	if err == nil || cli.ExitCodeOf(err) != cli.ExitCodeConflicts {
		t.Fatalf("expected exit code %d for an existing file, got %v", cli.ExitCodeConflicts, err)
	}

	// Dry-run writes nothing.
	if _, _, err := runCLI("gen", "test", "tests/dry.spec.ts", "--dir", dir, "--dry-run", "--plain"); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "tests", "dry.spec.ts")); !os.IsNotExist(statErr) {
		t.Fatal("dry-run must not write the file")
	}
}
