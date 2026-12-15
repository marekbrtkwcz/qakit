package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newExplainCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "explain [rule|preset|module|guide]",
		Short: "💡 Explain an audit rule, preset, module, or offline QA guide (workflow, flaky, mcp, ci, radar)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			plain := isPlainMode(opts.plain, out)

			if len(args) == 0 {
				all := engine.ExplainAllAuditRules()
				guides := engine.ExplainAllGuides()
				if opts.json {
					return writeJSON(out, map[string]any{"rules": all, "guides": guides})
				}
				fmt.Fprintf(out, "%sqakit audit rules (run 'qakit explain <rule>' for details):\n\n", headerPrefix("📖", plain))
				for _, exp := range all {
					fmt.Fprintf(out, "  %-22s %s\n", string(exp.Rule), exp.Summary)
				}
				fmt.Fprintf(out, "\n%sOffline QA guides (run 'qakit explain <guide>'):\n\n", headerPrefix("📚", plain))
				for _, g := range guides {
					fmt.Fprintf(out, "  %-22s %s\n", g.Name, g.Summary)
				}
				fmt.Fprintf(out, "\nPresets and modules: 'qakit list' — 'qakit explain web-e2e' / 'qakit explain mutation' explains those too.\n")
				return nil
			}

			res, err := engine.Explain(args[0])
			if err != nil {
				return err
			}
			if opts.json {
				return writeJSON(out, res)
			}

			switch res.Kind {
			case engine.ExplainKindAuditRule:
				exp := res.AuditRule
				fmt.Fprintf(out, "%s%s\n\n", headerPrefix("📖", plain), exp.Rule)
				fmt.Fprintf(out, "Summary: %s\n", exp.Summary)
				fmt.Fprintf(out, "Why:     %s\n", exp.Why)
				fmt.Fprintf(out, "Fix:     %s\n\n", exp.Fix)
				fmt.Fprintf(out, "Before (flagged):\n  %s\n\n", exp.BadExample)
				fmt.Fprintf(out, "After (clean):\n  %s\n", exp.GoodExample)
				if exp.WaiverExample != "" {
					fmt.Fprintf(out, "\nTemporary waiver:\n  %s\n", exp.WaiverExample)
				}
				if exp.OptInExample != "" {
					fmt.Fprintf(out, "\nConfig-gated opt-in:\n  %s\n", exp.OptInExample)
				}
			case engine.ExplainKindPreset:
				p := res.Preset
				fmt.Fprintf(out, "%spreset %s\n\n", headerPrefix("📖", plain), p.Name)
				fmt.Fprintf(out, "Description: %s\n", p.Description)
				printList := func(label string, items []string) {
					if len(items) == 0 {
						return
					}
					fmt.Fprintf(out, "%s:\n", label)
					for _, it := range items {
						fmt.Fprintf(out, "  %s\n", it)
					}
				}
				printList("Installs files", p.Files)
				printList("Bundles skills", p.Skills)
				printList("Requires tools", p.Requires)
				if len(p.MinVersions) > 0 {
					fmt.Fprintf(out, "Min versions:\n")
					for _, t := range p.Requires {
						if v, ok := p.MinVersions[t]; ok {
							fmt.Fprintf(out, "  %s >= %s\n", t, v)
						}
					}
				}
			case engine.ExplainKindModule:
				m := res.Module
				fmt.Fprintf(out, "%smodule %s\n\n", headerPrefix("📖", plain), m.Name)
				fmt.Fprintf(out, "Description: %s\n", m.Description)
				if len(m.Presets) > 0 {
					fmt.Fprintf(out, "Presets: %s\n", joinComma(m.Presets))
				}
				printList := func(label string, items []string) {
					if len(items) == 0 {
						return
					}
					fmt.Fprintf(out, "%s:\n", label)
					for _, it := range items {
						fmt.Fprintf(out, "  %s\n", it)
					}
				}
				printList("Adds skills", m.Skills)
				printList("Adds agent roles", m.Agents)
				printList("qakit-managed files", m.ManagedFiles)
				printList("starter files (repo-owned)", m.UnmanagedFiles)
			case engine.ExplainKindGuide:
				g := res.Guide
				fmt.Fprintf(out, "%s%s\n\n", headerPrefix("📚", plain), g.Title)
				fmt.Fprintf(out, "%s\n", g.Body)
			}
			return nil
		},
	}
	return cmd
}

func joinComma(items []string) string {
	out := ""
	for i, it := range items {
		if i > 0 {
			out += ", "
		}
		out += it
	}
	return out
}
