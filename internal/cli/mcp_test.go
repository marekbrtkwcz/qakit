package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/cli"
	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

func TestMCPCommandOverStdio(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"prompts/list"}`,
	}, "\n") + "\n")

	var stdout, stderr bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetIn(in)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"mcp"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("qakit mcp failed: %v\nstderr: %s", err, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 JSON-RPC responses, got %d:\n%s", len(lines), stdout.String())
	}
	for i, line := range lines {
		var resp mcp.Response
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("response %d invalid JSON: %v", i+1, err)
		}
		if resp.Error != nil {
			t.Fatalf("response %d unexpected error: %+v", i+1, resp.Error)
		}
	}
}
