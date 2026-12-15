// Command toolradar inspects QA tools and dependencies pinned across qakit
// presets and runtimes, queries npm / PyPI / GitHub Releases, and prints a
// Markdown or JSON upgrade report.
//
// Usage:
//
//	go run ./cmd/toolradar
//	go run ./cmd/toolradar --outdated-only --notes
//	go run ./cmd/toolradar --only web-e2e,k6 --json
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

func main() {
	var (
		root         = flag.String("dir", ".", "Path to the qakit repository root")
		only         = flag.String("only", "", "Comma-separated filter by tool name, preset, or ecosystem (e.g. web-e2e,k6,python)")
		outdatedOnly = flag.Bool("outdated-only", false, "Hide up-to-date tools in Markdown output")
		jsonOut      = flag.Bool("json", false, "Emit machine-readable JSON instead of Markdown")
		notes        = flag.Bool("notes", false, "Fetch latest GitHub release notes for tools with updates")
		security     = flag.Bool("security", false, "Query OSV.dev for known CVEs and check GitHub repo archived status")
		timeout      = flag.Duration("timeout", 15*time.Second, "Per-request HTTP timeout")
	)
	flag.Parse()

	targets, err := toolradar.DiscoverTargets(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "toolradar: %v\n", err)
		os.Exit(1)
	}

	targets = toolradar.FilterTargets(targets, *only)
	if len(targets) == 0 {
		fmt.Fprintf(os.Stderr, "toolradar: no targets matched filter %q\n", *only)
		os.Exit(1)
	}

	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}

	client := toolradar.NewClient(*timeout, token, *notes)
	client.CheckSecurity = *security
	ctx, cancel := context.WithTimeout(context.Background(), *timeout*4)
	defer cancel()

	report := client.CheckAll(ctx, targets)
	report.SchemaDrifts = toolradar.DetectBiomeSchemaDrifts(*root, true)
	report.Summary.SchemaDrifts = len(report.SchemaDrifts)
	report.RuntimeDrifts = toolradar.DetectRuntimeMinVersionDrifts(*root, true, doctor.MinVersions())
	report.Summary.RuntimeDrifts = len(report.RuntimeDrifts)

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "toolradar: encode json: %v\n", err)
			os.Exit(1)
		}
		return
	}

	fmt.Print(toolradar.FormatMarkdown(report, *outdatedOnly))
}
