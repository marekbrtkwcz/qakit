package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// runCLIWithStdin runs a command with an explicit stdin, so the quarantine
// confirmation guard (no terminal, no --yes) is deterministic under `go test`.
func runCLIWithStdin(stdin io.Reader, args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetIn(stdin)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

// quarantineCLIRepo creates a repository whose preset configures gateNames.
func quarantineCLIRepo(t *testing.T, gateNames ...string) string {
	t.Helper()
	dir := t.TempDir()
	gates := make([]manifest.VerifyGate, 0, len(gateNames))
	for _, name := range gateNames {
		gates = append(gates, manifest.VerifyGate{Name: name, Command: []string{"go", "version"}})
	}
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"claude"},
		Verify:        &manifest.VerifyConfig{Gates: gates},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	return dir
}

// quarantineExpiry keeps the tests independent of the wall clock.
func quarantineExpiry(days int) string {
	return time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02")
}

func TestQuarantineMutationsRefuseNonTTYWithoutYes(t *testing.T) {
	t.Parallel()
	dir := quarantineCLIRepo(t, "tests")
	file := filepath.Join(dir, verify.QuarantineFileName)

	mutations := map[string][]string{
		"add":    {"quarantine", "add", "--dir", dir, "--gate", "tests", "--owner", "@a", "--expires", quarantineExpiry(7), "--reason", "x"},
		"remove": {"quarantine", "remove", "--dir", dir, "--gate", "tests"},
		"prune":  {"quarantine", "prune", "--dir", dir},
	}
	for name, args := range mutations {
		t.Run(name, func(t *testing.T) {
			_, _, err := runCLIWithStdin(&bytes.Buffer{}, args...)
			if code := cli.ExitCodeOf(err); code != 1 {
				t.Fatalf("exit code = %d, want 1 (err: %v)", code, err)
			}
			if err == nil || !strings.Contains(err.Error(), "--yes") || !strings.Contains(err.Error(), "terminal") {
				t.Fatalf("the guard must explain the terminal/--yes escape hatch, got %v", err)
			}
			if _, statErr := os.Stat(file); !os.IsNotExist(statErr) {
				t.Fatalf("a refused mutation must not touch %s (stat err: %v)", verify.QuarantineFileName, statErr)
			}
		})
	}
}

func TestQuarantineCLIAddListRemoveWithYes(t *testing.T) {
	t.Parallel()
	dir := quarantineCLIRepo(t, "tests")
	expires := quarantineExpiry(7)

	out, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "add",
		"--dir", dir, "--gate", "tests", "--owner", "@marek",
		"--expires", expires, "--reason", "known flaky", "--yes", "--json")
	if err != nil {
		t.Fatalf("add --yes --json: %v (err: %v)", out, err)
	}
	var added engine.QuarantineResult
	if jerr := json.Unmarshal([]byte(out), &added); jerr != nil {
		t.Fatalf("add --json must emit a QuarantineResult: %v\n%s", jerr, out)
	}
	if !added.Changed || added.Path != verify.QuarantineFileName || len(added.Entries) != 1 {
		t.Fatalf("unexpected add result: %+v", added)
	}
	if entry := added.Entries[0]; entry.Gate != "tests" || entry.DaysLeft != 7 || entry.Owner != "@marek" {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	plain, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "list", "--dir", dir, "--plain")
	if err != nil {
		t.Fatalf("list --plain: %v", err)
	}
	for _, want := range []string{"qakit quarantine", "GATE", "tests", "7 days left", "@marek", "known flaky"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain list output is missing %q:\n%s", want, plain)
		}
	}

	listJSON, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "list", "--dir", dir, "--json")
	if err != nil {
		t.Fatalf("list --json: %v", err)
	}
	var listed engine.QuarantineResult
	if jerr := json.Unmarshal([]byte(listJSON), &listed); jerr != nil {
		t.Fatalf("list --json must emit a QuarantineResult: %v\n%s", jerr, listJSON)
	}
	if listed.Changed || len(listed.Entries) != 1 {
		t.Fatalf("list must report the entry without claiming a change: %+v", listed)
	}

	removeOut, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "remove", "--dir", dir, "--gate", "tests", "--yes", "--json")
	if err != nil {
		t.Fatalf("remove --yes --json: %v (err: %v)", removeOut, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, verify.QuarantineFileName)); !os.IsNotExist(statErr) {
		t.Fatalf("releasing the last entry must delete the file, stat err: %v", statErr)
	}
}

func TestQuarantineCLIPruneAndValidation(t *testing.T) {
	t.Parallel()
	dir := quarantineCLIRepo(t, "tests", "vet")
	seeded := `{
  "schemaVersion": 1,
  "entries": [
    {"gate": "vet", "owner": "@a", "expires": "2020-01-01", "reason": "old"},
    {"gate": "tests", "owner": "@a", "expires": "` + quarantineExpiry(7) + `", "reason": "active"}
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, verify.QuarantineFileName), []byte(seeded), 0o644); err != nil {
		t.Fatalf("seed quarantine: %v", err)
	}

	out, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "prune", "--dir", dir, "--yes", "--json")
	if err != nil {
		t.Fatalf("prune --yes --json: %v (err: %v)", out, err)
	}
	var pruned engine.QuarantineResult
	if jerr := json.Unmarshal([]byte(out), &pruned); jerr != nil {
		t.Fatalf("prune --json must emit a QuarantineResult: %v\n%s", jerr, out)
	}
	if !pruned.Changed || len(pruned.Dropped) != 1 || pruned.Dropped[0] != "vet" || len(pruned.Entries) != 1 {
		t.Fatalf("expected only the expired entry to be dropped: %+v", pruned)
	}

	plain, _, err := runCLIWithStdin(&bytes.Buffer{}, "quarantine", "prune", "--dir", dir, "--yes", "--plain")
	if err != nil {
		t.Fatalf("second prune: %v", err)
	}
	if !strings.Contains(plain, "Nothing to prune") {
		t.Errorf("a second prune must report a no-op:\n%s", plain)
	}

	_, _, err = runCLIWithStdin(&bytes.Buffer{}, "quarantine", "add",
		"--dir", dir, "--gate", "lint", "--owner", "@a", "--expires", quarantineExpiry(40), "--reason", "x", "--yes")
	if err == nil || !strings.Contains(err.Error(), "30 days ahead") {
		t.Fatalf("a horizon beyond the cap must fail, got %v", err)
	}
}
