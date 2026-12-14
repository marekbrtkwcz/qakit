package cli_test

import (
	"os"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// `mutation run` gates on the score: below --threshold exits 5.
func TestCLIMutationRunThreshold(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "1.7.0",
		Preset:        "vitest",
		Adapters:      []string{"agy"},
		Modules:       []string{"mutation"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QAKIT_CLI_MUTATION_HELPER_RUN", "1")
	t.Setenv("QAKIT_CLI_MUTATION_HELPER_SCORE", "75.5")
	helper := os.Args[0] + " -test.run=TestCLIMutationHelperProcess"

	_, _, err := runCLI("mutation", "run", "--dir", dir, "--threshold", "80", "--command", helper, "--plain")
	if err == nil || cli.ExitCodeOf(err) != cli.ExitCodeMutationLow {
		t.Fatalf("75.5 < 80 must exit %d, got %v", cli.ExitCodeMutationLow, err)
	}

	out, _, err := runCLI("mutation", "run", "--dir", dir, "--threshold", "70", "--command", helper, "--plain")
	if err != nil {
		t.Fatalf("75.5 >= 70 must pass: %v", err)
	}
	if !strings.Contains(out, "score=75.5%") {
		t.Fatalf("plain output must show the score:\n%s", out)
	}
}

// TestCLIMutationHelperProcess is re-executed as the --command tool.
func TestCLIMutationHelperProcess(t *testing.T) {
	if os.Getenv("QAKIT_CLI_MUTATION_HELPER_RUN") != "1" {
		return
	}
	println("Mutation score: " + os.Getenv("QAKIT_CLI_MUTATION_HELPER_SCORE") + "%")
	os.Exit(0)
}
