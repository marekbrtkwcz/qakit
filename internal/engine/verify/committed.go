package verify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// committedGatesTimeout bounds the `git show` used to read the committed manifest.
const committedGatesTimeout = 10 * time.Second

// ErrUncommittedGates marks a refusal to run custom gates that are not
// committed. Callers can match it with errors.Is.
var ErrUncommittedGates = errors.New("custom verify.gates are not committed")

// checkCommittedGates returns nil when m has no custom verify.gates, or when
// they are identical to the verify.gates of .qakit.json at HEAD in dir.
//
// Custom gates are arbitrary commands. An AI agent that can edit .qakit.json
// and then call qakit_verify over MCP would otherwise run any command without
// the client's shell-permission prompt. Requiring the gates to be committed
// means a change to them has to go through a reviewed `git commit` first.
func checkCommittedGates(dir string, m manifest.Manifest) error {
	if m.Verify == nil || len(m.Verify.Gates) == 0 {
		return nil
	}
	refuse := func(reason string) error {
		return fmt.Errorf("%w: %s; over MCP qakit_verify only runs custom gates that match HEAD (commit .qakit.json, or run `qakit verify` in a terminal)", ErrUncommittedGates, reason)
	}

	ctx, cancel := context.WithTimeout(context.Background(), committedGatesTimeout)
	defer cancel()
	// "HEAD:./<file>" resolves relative to -C dir, so this works when the
	// manifest lives in a subdirectory of the repository.
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "show", "HEAD:./"+manifest.FileName)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return refuse(fmt.Sprintf("cannot read %s at HEAD (%s)", manifest.FileName, gitErrSummary(err)))
	}

	var committed manifest.Manifest
	if err := json.Unmarshal(out, &committed); err != nil {
		return refuse(fmt.Sprintf("%s at HEAD is not valid JSON", manifest.FileName))
	}
	var committedGates []manifest.VerifyGate
	if committed.Verify != nil {
		committedGates = committed.Verify.Gates
	}
	if !reflect.DeepEqual(committedGates, m.Verify.Gates) {
		return refuse("verify.gates in the working tree differ from HEAD")
	}
	return nil
}

func gitErrSummary(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
		return strings.TrimSpace(strings.SplitN(string(exitErr.Stderr), "\n", 2)[0])
	}
	return err.Error()
}
