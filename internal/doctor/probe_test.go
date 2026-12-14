package doctor_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

// The probes spawn real processes. Instead of relying on tools installed on the
// machine, the test binary re-executes itself as a fake tool when these are set.
const (
	helperModeEnv   = "QAKIT_DOCTOR_TEST_HELPER"
	helperOutputEnv = "QAKIT_DOCTOR_TEST_OUTPUT"
	helperArgEnv    = "QAKIT_DOCTOR_TEST_ARG"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(helperModeEnv); mode != "" {
		os.Exit(runHelper(mode))
	}
	os.Exit(m.Run())
}

func runHelper(mode string) int {
	if want := os.Getenv(helperArgEnv); len(os.Args) != 2 || os.Args[1] != want {
		fmt.Fprintf(os.Stderr, "unexpected args %q, want [%q]", os.Args[1:], want)
		return 64
	}
	switch mode {
	case "print":
		fmt.Print(os.Getenv(helperOutputEnv))
		return 0
	case "fail":
		// Valid-looking stdout: the exit code must win over the output.
		fmt.Print("23.6.0")
		fmt.Fprint(os.Stderr, os.Getenv(helperOutputEnv))
		return 3
	case "hang":
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="helper subprocess intentionally hangs to test probe timeout"
		time.Sleep(time.Minute)
		return 0
	case "mcp":
		if err := mcp.NewServer("test").Serve(os.Stdin, os.Stdout); err != nil {
			return 1
		}
		return 0
	}
	return 65
}

// fakeTool configures the helper process and returns the path to run.
func fakeTool(t *testing.T, mode, wantArg, output string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	t.Setenv(helperModeEnv, mode)
	t.Setenv(helperArgEnv, wantArg)
	t.Setenv(helperOutputEnv, output)
	return exe
}

func missingBinary(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "no-such-binary")
}

func TestDefaultProbeVersionParsesToolOutput(t *testing.T) {
	tests := []struct {
		name, output, want string
	}{
		{"node style v prefix", "v23.6.0\n", "23.6.0"},
		{"version after words", "git version 2.47.1\n", "2.47.1"},
		{"CRLF output", "v22.1.0\r\n", "22.1.0"},
		{"first version wins", "tool 1.2.3 (runtime 9.9.9)\n", "1.2.3"},
		{"major only", "v24\n", "24"},
		{"skips non-numeric parts", "1.x 1..2 1.2. v 4.5.6\n", "4.5.6"},
		{"no version", "hello world\n", ""},
		{"empty output", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := fakeTool(t, "print", "--version", tt.output)
			if got := doctor.DefaultProbeVersion(bin, "--version"); got != tt.want {
				t.Fatalf("version from %q = %q, want %q", tt.output, got, tt.want)
			}
		})
	}
}

func TestDefaultProbeVersionReturnsEmptyOnFailure(t *testing.T) {
	t.Run("missing binary", func(t *testing.T) {
		if got := doctor.DefaultProbeVersion(missingBinary(t), "--version"); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
	t.Run("non-zero exit ignores output", func(t *testing.T) {
		bin := fakeTool(t, "fail", "--version", "")
		if got := doctor.DefaultProbeVersion(bin, "--version"); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
}

func TestDefaultProbeMCPAcceptsRealServer(t *testing.T) {
	if err := doctor.DefaultProbeMCP(fakeTool(t, "mcp", "mcp", "")); err != nil {
		t.Fatalf("handshake with the real qakit MCP server failed: %v", err)
	}
}

func TestDefaultProbeMCPReportsFailures(t *testing.T) {
	t.Run("missing binary", func(t *testing.T) {
		if err := doctor.DefaultProbeMCP(missingBinary(t)); err == nil {
			t.Fatal("expected error for missing binary")
		}
	})
	t.Run("crash includes stderr", func(t *testing.T) {
		err := doctor.DefaultProbeMCP(fakeTool(t, "fail", "mcp", "  boom: bad config\n"))
		if err == nil || !strings.Contains(err.Error(), "exit status 3: boom: bad config") {
			t.Fatalf("expected exit status and trimmed stderr, got %v", err)
		}
	})
	t.Run("crash without stderr", func(t *testing.T) {
		err := doctor.DefaultProbeMCP(fakeTool(t, "fail", "mcp", ""))
		if err == nil || err.Error() != "exit status 3" {
			t.Fatalf("expected bare exit status, got %v", err)
		}
	})

	for name, output := range map[string]string{
		"empty response":      "",
		"not qakit":           `{"name":"other","tools":["qakit_status"]}`,
		"qakit without tools": `{"name":"qakit"}`,
	} {
		t.Run(name, func(t *testing.T) {
			err := doctor.DefaultProbeMCP(fakeTool(t, "print", "mcp", output))
			if err == nil || !strings.Contains(err.Error(), "unexpected MCP response") {
				t.Fatalf("expected unexpected-response error, got %v", err)
			}
		})
	}
}

// A hung tool must not hang doctor. The helper sleeps for a minute.
func TestProbesTimeOutOnHungTool(t *testing.T) {
	const timeout = 300 * time.Millisecond
	const limit = 20 * time.Second

	start := time.Now()
	if got := doctor.ProbeVersionWithTimeout(fakeTool(t, "hang", "--version", ""), "--version", timeout); got != "" {
		t.Errorf("hung version probe returned %q, want empty", got)
	}
	if err := doctor.ProbeMCPWithTimeout(fakeTool(t, "hang", "mcp", ""), timeout); err == nil {
		t.Error("hung MCP probe returned no error")
	}
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("probes took %v; timeout not enforced", elapsed)
	}
}

func TestRunForDirManifestErrors(t *testing.T) {
	lookup := func(string) (string, error) { return "", errors.New("missing") }

	t.Run("corrupt manifest is reported", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, manifest.FileName), []byte("{not json"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, m, err := doctor.RunForDir([]string{"git"}, dir, "linux", lookup)
		if err == nil || !strings.Contains(err.Error(), "load "+manifest.FileName) {
			t.Fatalf("expected manifest load error, got %v", err)
		}
		if m != nil {
			t.Fatalf("expected no manifest, got %+v", m)
		}
	})
	t.Run("absent manifest is fine", func(t *testing.T) {
		res, m, err := doctor.RunForDir([]string{"go"}, t.TempDir(), "linux", lookup)
		if err != nil || m != nil {
			t.Fatalf("expected no manifest and no error, got %+v, %v", m, err)
		}
		if len(res) != 1 || !res[0].Tool.Optional {
			t.Fatalf("expected go to stay optional, got %+v", res)
		}
	})
}

func TestRunNormalizesNamesAndFallsBackToLinuxHint(t *testing.T) {
	lookup := func(string) (string, error) { return "", errors.New("missing") }
	res, err := doctor.Run([]string{" GIT ", "", "  "}, "plan9", lookup)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(res) != 1 || res[0].Tool.Name != "git" {
		t.Fatalf("expected only git, got %+v", res)
	}
	if want := res[0].Tool.InstallHint["linux"]; res[0].InstallHint != want {
		t.Fatalf("hint = %q, want linux fallback %q", res[0].InstallHint, want)
	}
}

func TestToolNamesAreAllAcceptedByRun(t *testing.T) {
	names := doctor.ToolNames()
	if !slices.Contains(names, "git") || !slices.Contains(names, "mcp") {
		t.Fatalf("expected git and mcp in %v", names)
	}
	// Empty goos exercises the host-OS default.
	res, err := doctor.Run(names, "", func(string) (string, error) { return "", errors.New("missing") })
	if err != nil {
		t.Fatalf("Run rejected a listed tool: %v", err)
	}
	for i, r := range res {
		if r.Tool.Name != names[i] || r.InstallHint == "" {
			t.Errorf("result %d = %q (hint %q), want %q with a hint", i, r.Tool.Name, r.InstallHint, names[i])
		}
	}
	if len(res) != len(names) {
		t.Fatalf("got %d results for %d names", len(res), len(names))
	}
}
