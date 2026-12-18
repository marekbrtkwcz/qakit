package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
)

func TestRuntimeErrorsSilenceUsage(t *testing.T) {
	t.Parallel()
	emptyDir := t.TempDir()

	cases := []struct {
		name string
		args []string
	}{
		{
			name: "init unknown preset",
			args: []string{"init", "--preset", "does-not-exist", "--dir", emptyDir, "--plain"},
		},
		{
			name: "sync missing manifest",
			args: []string{"sync", "--dir", emptyDir, "--plain"},
		},
		{
			name: "status missing manifest",
			args: []string{"status", "--dir", emptyDir, "--plain"},
		},
		{
			name: "doctor unknown tool",
			args: []string{"doctor", "--check", "definitely-not-a-tool", "--plain"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			cmd := cli.NewRootCmd()
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs(tc.args)

			if err := cmd.Execute(); err == nil {
				t.Fatalf("expected error for %v, got nil", tc.args)
			}

			combined := stdout.String() + stderr.String()
			if strings.Contains(combined, "Usage:") {
				t.Fatalf("expected runtime error to silence usage, got:\n%s", combined)
			}
		})
	}
}

func TestUnknownFlagPrintsUsage(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"sync", "--unknown-flag"})

	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected error for unknown flag, got nil")
	}

	combined := stdout.String() + stderr.String()
	if !strings.Contains(combined, "Usage:") {
		t.Fatalf("expected unknown flag error to print usage, got:\n%s", combined)
	}
}
