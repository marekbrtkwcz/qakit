package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newGenCmd(opts *globalOptions) *cobra.Command {
	var (
		dir    string
		name   string
		force  bool
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:   "gen test <path>",
		Short: "Generate a single test file following the active preset's conventions",
		Long: "Generate a single test file at <path> (e.g. tests/api/login.spec.ts) following the\n" +
			"active preset's conventions — runner imports, fixtures, and, when the ci-diagnostics\n" +
			"module is attached, deterministic X-Request-ID/traceparent correlation headers.\n\n" +
			"The test title is derived from the file name unless --name is given. The file is user\n" +
			"code: it is not tracked in .qakit.json. An existing file is never overwritten without\n" +
			"--force.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Gen(engine.GenOptions{
				Dir:    dir,
				Kind:   args[0],
				Path:   args[1],
				Name:   name,
				Force:  force,
				DryRun: dryRun,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
			} else {
				plain := isPlainMode(opts.plain, out)
				if res.Action == engine.ActionSkipExists {
					fmt.Fprintf(out, "%s%s already exists — not overwritten (re-run with --force to replace it)\n",
						headerPrefix("⚠️", plain), res.Path)
					return exitError(ExitCodeConflicts, fmt.Errorf("gen: %s already exists (exit code %d)", res.Path, ExitCodeConflicts))
				}
				mode := "created"
				icon := "🧪"
				if res.DryRun {
					mode = "would create (dry-run)"
					icon = "🔍"
				}
				fmt.Fprintf(out, "%sqakit gen %s preset=%s path=%s test=%q (%d bytes)\n",
					headerPrefix(icon, plain), mode, res.Preset, res.Path, res.TestName, res.Bytes)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().StringVar(&name, "name", "", "Test title (defaults to a title derived from the file name)")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite the target file if it already exists")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Render the template and report the result without writing the file")

	return cmd
}
