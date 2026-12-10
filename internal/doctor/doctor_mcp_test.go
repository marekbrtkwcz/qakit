package doctor

import (
	"errors"
	"strings"
	"testing"
)

func TestRunMCPCheckSuccessFailureAndMissing(t *testing.T) {
	// 1. qakit found + MCP handshake succeeds.
	okProbes := probeFuncs{
		mcp: func(bin string) error {
			if bin != "/usr/local/bin/qakit" {
				t.Fatalf("unexpected bin passed to probeMCP: %q", bin)
			}
			return nil
		},
	}
	res, err := runWithRequired([]string{"mcp"}, nil, nil, "linux", func(bin string) (string, error) {
		if bin == "qakit" {
			return "/usr/local/bin/qakit", nil
		}
		return "", errors.New("not found")
	}, okProbes)
	if err != nil {
		t.Fatalf("Run(mcp) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || !strings.Contains(res[0].ResolvedPath, "mcp stdio ok") {
		t.Fatalf("expected mcp check to pass, got %+v", res)
	}

	// 2. qakit found, but MCP handshake fails -> Found=false with actionable hint.
	failProbes := probeFuncs{mcp: func(string) error { return errors.New("exit status 1") }}
	resFail, err := runWithRequired([]string{"mcp"}, nil, nil, "linux", func(string) (string, error) {
		return "/usr/local/bin/qakit", nil
	}, failProbes)
	if err != nil {
		t.Fatalf("Run(mcp) on probe failure returned error: %v", err)
	}
	if resFail[0].Found || !strings.Contains(resFail[0].InstallHint, "MCP stdio self-test failed") {
		t.Fatalf("expected Found=false with self-test hint, got %+v", resFail[0])
	}

	// 3. qakit missing from PATH -> Found=false (optional) with go install hint.
	resMissing, err := runWithRequired([]string{"mcp"}, nil, nil, "windows", func(string) (string, error) {
		return "", errors.New("not found")
	}, failProbes)
	if err != nil {
		t.Fatalf("Run(mcp) on missing binary returned error: %v", err)
	}
	if resMissing[0].Found || !resMissing[0].Tool.Optional || !strings.Contains(resMissing[0].InstallHint, "PATH") {
		t.Fatalf("expected optional missing mcp check with PATH hint, got %+v", resMissing[0])
	}
}
