package cli_test

import (
	"strings"
	"testing"
)

// `explain <preset>` and `explain <module>` work like `explain <audit-rule>`.
func TestCLIExplainPresetAndModule(t *testing.T) {
	t.Parallel()
	out, _, err := runCLI("explain", "web-e2e", "--plain")
	if err != nil {
		t.Fatalf("explain web-e2e: %v", err)
	}
	if !strings.Contains(out, "preset web-e2e") || !strings.Contains(out, "playwright.config") {
		t.Fatalf("plain output should describe the preset and its files:\n%s", out)
	}

	out, _, err = runCLI("explain", "mutation", "--plain")
	if err != nil {
		t.Fatalf("explain mutation: %v", err)
	}
	if !strings.Contains(out, "module mutation") {
		t.Fatalf("plain output should describe the module:\n%s", out)
	}

	// --json carries the kind discriminator.
	out, _, err = runCLI("explain", "web-e2e", "--json")
	if err != nil {
		t.Fatalf("explain web-e2e --json: %v", err)
	}
	if !strings.Contains(out, `"kind": "preset"`) {
		t.Fatalf("JSON output should have kind=preset:\n%s", out)
	}

	// Unknown names error loudly.
	_, _, err = runCLI("explain", "no-such-thing", "--plain")
	if err == nil {
		t.Fatal("unknown name must be an error")
	}
}
