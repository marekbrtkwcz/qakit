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
		seed   int64
		count  int
		force  bool
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:   "gen <kind> <target>",
		Short: "✨ Generate a single file following the active preset's conventions (test | page | screen | fixture | data)",
		Long: "Generate a single file following the active preset's conventions.\n\n" +
			"  gen test tests/api/login.spec.ts   test file (all 13 code presets: web-e2e, api-only, vitest,\n" +
			"                                     python-pytest, go-api, web-scraping, mobile-e2e, llm-evals,\n" +
			"                                     pact, java-junit, java-playwright, dotnet-playwright,\n" +
			"                                     python-playwright; runner imports, fixtures, correlation\n" +
			"                                     headers with the ci-diagnostics module)\n" +
			"  gen page LoginPage                 web-e2e page object at src/pages/LoginPage.ts\n" +
			"  gen screen LoginScreen             mobile-e2e screen object at src/screens/LoginScreen.ts\n" +
			"  gen fixture tests/fixtures/api.ts  web-e2e Playwright fixture (test.extend)\n" +
			"  gen data tests/data/users.json --seed 42 --count 5   deterministic JSON test data\n\n" +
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
				Seed:   seed,
				Count:  count,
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
	cmd.Flags().Int64Var(&seed, "seed", 1, "Seed for gen data (same seed produces byte-identical JSON)")
	cmd.Flags().IntVar(&count, "count", 3, "Number of records for gen data")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite the target file if it already exists")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Render the template and report the result without writing the file")

	return cmd
}
