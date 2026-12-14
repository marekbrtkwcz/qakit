package engine

import (
	"fmt"
	"io"
	"strings"
)

// WriteReportMarkdown renders a ReportResult as GitHub-Flavored Markdown:
// the CI step summary is where flaky and quarantine trends matter most, so
// the report gets the same summary surface `qakit check` has.
func WriteReportMarkdown(w io.Writer, res ReportResult) error {
	var sb strings.Builder
	if !res.Exists || res.TotalRuns == 0 {
		fmt.Fprintf(&sb, "## qakit report — no local history\n\n")
		fmt.Fprintf(&sb, "No runs recorded yet at `%s`. Opt in locally (zero network) with `qakit check --record` (or `verify`/`audit --record`).\n",
			res.HistoryPath)
		_, err := io.WriteString(w, sb.String())
		return err
	}

	fmt.Fprintf(&sb, "## qakit report — %s\n\n", res.Dir)
	fmt.Fprintf(&sb, "| Runs | Window | Passed | Failed | Pass rate |\n")
	fmt.Fprintf(&sb, "| :--- | :--- | :--- | :--- | :--- |\n")
	fmt.Fprintf(&sb, "| %d | %d | %d | %d | %.1f%% |\n",
		res.TotalRuns, res.WindowRuns, res.PassedRuns, res.FailedRuns, res.PassRate)

	writeGateCounts := func(title string, counts []GateCount) {
		if len(counts) == 0 {
			return
		}
		parts := make([]string, 0, len(counts))
		for _, c := range counts {
			parts = append(parts, fmt.Sprintf("`%s` (%dx)", c.Gate, c.Count))
		}
		fmt.Fprintf(&sb, "\n**%s:** %s\n", title, strings.Join(parts, ", "))
	}
	writeGateCounts("Flaky gates", res.TopFlakyGates)
	writeGateCounts("Failed gates", res.TopFailedGates)
	writeGateCounts("Quarantined gates", res.TopQuarantined)
	if res.Waivers.Samples > 0 {
		fmt.Fprintf(&sb, "\n**Waivers:** %d -> %d (%+d across %d audit/check run(s))\n",
			res.Waivers.First, res.Waivers.Latest, res.Waivers.Delta, res.Waivers.Samples)
	}

	fmt.Fprintf(&sb, "\n### Recent runs\n\n")
	fmt.Fprintf(&sb, "| Timestamp | Command | Result | Notes |\n")
	fmt.Fprintf(&sb, "| :--- | :--- | :--- | :--- |\n")
	for _, e := range res.Recent {
		result := "PASS"
		if !e.Passed {
			result = "FAIL"
		}
		var notes []string
		if len(e.FlakyGates) > 0 {
			notes = append(notes, "flaky: "+strings.Join(e.FlakyGates, ", "))
		}
		if len(e.FailedGates) > 0 {
			notes = append(notes, "failed: "+strings.Join(e.FailedGates, ", "))
		}
		if len(e.QuarantinedGates) > 0 {
			notes = append(notes, "quarantined: "+strings.Join(e.QuarantinedGates, ", "))
		}
		if e.AuditFindings > 0 {
			notes = append(notes, fmt.Sprintf("findings: %d", e.AuditFindings))
		}
		if e.Waived > 0 {
			notes = append(notes, fmt.Sprintf("waived: %d", e.Waived))
		}
		fmt.Fprintf(&sb, "| `%s` | `%s` | **%s** | %s |\n",
			e.Timestamp, e.Command, result, strings.Join(notes, "; "))
	}

	_, err := io.WriteString(w, sb.String())
	return err
}
