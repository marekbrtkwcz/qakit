package assets

import (
	"slices"
	"testing"
)

func TestParseFrontmatterEdgeCases(t *testing.T) {
	// Closing delimiter at EOF without trailing newline.
	meta, body := parseFrontmatter("---\nname: eof-agent\ndescription: Follow \"Make it work\"\n---")
	if meta["name"] != "eof-agent" || body != "" {
		t.Fatalf("EOF frontmatter failed: meta=%v body=%q", meta, body)
	}
	if meta["description"] != `Follow "Make it work"` {
		t.Fatalf("over-eager quote trim broke description: %q", meta["description"])
	}

	// Empty frontmatter must not swallow body until a markdown horizontal rule.
	meta, body = parseFrontmatter("---\n---\n# Title\n\n---\n\nkey: not-meta\n")
	if len(meta) != 0 || body == "" {
		t.Fatalf("empty frontmatter parsed body as metadata: meta=%v body=%q", meta, body)
	}

	// YAML flow list in splitCSVFrontmatter.
	tools := splitCSVFrontmatter(`[Read, "Grep", 'Glob']`)
	if !slices.Equal(tools, []string{"Read", "Grep", "Glob"}) {
		t.Fatalf("splitCSVFrontmatter flow list = %v, want [Read Grep Glob]", tools)
	}
}
