package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// overlayApprover returns an engine.OverlayApprover that asks the user before a
// remote Git overlay recorded in .qakit.json is cloned. Local directory overlays
// and sources passed explicitly on the command line (explicit=true) are already
// user consent and are approved without prompting. In non-interactive mode (no
// TTY on stdin) a remote overlay is refused instead of fetched silently.
func overlayApprover(cmd *cobra.Command, explicit bool) engine.OverlayApprover {
	return func(source string) bool {
		if explicit || !engine.IsRemoteOverlaySource(source) {
			return true
		}
		in := cmd.InOrStdin()
		out := cmd.OutOrStdout()
		f, ok := in.(*os.File)
		if !ok || !term.IsTerminal(int(f.Fd())) {
			fmt.Fprintf(out, "Refusing to fetch remote overlay %q without approval in non-interactive mode; re-run in a terminal to approve it.\n", source)
			return false
		}
		fmt.Fprintf(out, "Fetch team overlay from %q? [y/N] ", source)
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil {
			return false
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		return answer == "y" || answer == "yes"
	}
}
