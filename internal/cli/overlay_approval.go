package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// overlayApprover returns an engine.OverlayApprover that asks the user before a
// remote Git overlay is fetched over the network. Local directory overlays and
// sources passed explicitly on the command line (explicit=true) are already
// user consent and are approved without prompting, as is --yes (CI/hooks).
// In non-interactive mode without --yes a fetch is refused instead of happening
// silently — but note the engine only calls this on a cache miss: a warm cache
// at the lockfile-pinned commit resolves offline and needs no approval at all.
// The refusal goes to stderr so --json stdout stays machine-readable.
func overlayApprover(cmd *cobra.Command, opts *globalOptions, explicit bool) engine.OverlayApprover {
	return func(source string) bool {
		if explicit || opts.yes || !engine.IsRemoteOverlaySource(source) {
			return true
		}
		in := cmd.InOrStdin()
		f, ok := in.(*os.File)
		if !ok || !term.IsTerminal(int(f.Fd())) {
			fmt.Fprintf(cmd.ErrOrStderr(), "Refusing to fetch remote overlay %q without approval in non-interactive mode; re-run in a terminal to approve it, or pass --yes (CI/hooks).\n", source)
			return false
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Fetch team overlay from %q? [y/N] ", source)
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		return answer == "y" || answer == "yes"
	}
}
