package doctor

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// defaultProbeVersion runs "<binary> <flag>" and returns the first version-like
// token (e.g. "23.6.0" from "v23.6.0\n"), or "" when the probe fails.
func defaultProbeVersion(binary, flag string) string {
	return probeVersionWithTimeout(binary, flag, defaultProbeTimeout)
}

func probeVersionWithTimeout(binary, flag string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, flag).CombinedOutput()
	if err != nil {
		return ""
	}
	return extractVersionToken(string(out))
}

// extractVersionToken returns the first numeric version token from command
// output (e.g. "23.6.0" from "v23.6.0\n", "20.19.0" from "v20.19.0-rc.1", or
// "24" from "v24\n"), ignoring bare integers without a "v" prefix (e.g. build numbers).
func extractVersionToken(output string) string {
	for _, field := range strings.Fields(output) {
		hasV := strings.HasPrefix(field, "v")
		v := strings.TrimPrefix(field, "v")
		// Strip pre-release or build metadata suffixes (e.g. "-rc.1", "+meta")
		// and trailing punctuation (e.g. "3.12.1,").
		v = strings.TrimRight(v, ",;)")
		if idx := strings.IndexAny(v, "-+"); idx > 0 {
			v = v[:idx]
		}
		if (hasV || strings.Contains(v, ".")) && looksDottedNumber(v) {
			return v
		}
	}
	return ""
}

func looksDottedNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
		}
	}
	return true
}

func defaultProbeMCP(binPath string) error {
	return probeMCPWithTimeout(binPath, defaultProbeTimeout)
}

func probeMCPWithTimeout(binPath string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, binPath, "mcp")
	// Probe both protocol eras: server/discover is the stateless handshake of the
	// newest revision (no version literal here — internal/mcp imports doctor, so
	// importing it back would be a cycle), initialize is what older clients send.
	cmd.Stdin = strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"qakit-doctor","version":"1.0"}}}` + "\n" +
			`{"jsonrpc":"2.0","id":3,"method":"tools/list"}` + "\n",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	out := stdout.String()
	if !strings.Contains(out, `"name":"qakit"`) || !strings.Contains(out, `"qakit_status"`) {
		return fmt.Errorf("unexpected MCP response")
	}
	// The stateless handshake must answer with a result envelope and the list of
	// supported revisions.
	if !strings.Contains(out, `"resultType":"complete"`) || !strings.Contains(out, `"supportedVersions":["`) {
		return fmt.Errorf("MCP server/discover is not answered (no resultType/supportedVersions); the binary is too old for this doctor")
	}
	return nil
}
