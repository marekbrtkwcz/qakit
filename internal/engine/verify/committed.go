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

	out, err := gitShowHEAD(dir, manifest.FileName)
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

// ErrUncommittedQuarantine marks a refusal to honor .qakit.quarantine.json
// entries that are not committed. Callers can match it with errors.Is.
var ErrUncommittedQuarantine = errors.New(QuarantineFileName + " is not committed")

// checkCommittedQuarantine returns nil when qf has no entries, or when every
// entry is identical to an entry of .qakit.quarantine.json at HEAD in dir.
// Removing entries (stricter verification) is always allowed.
//
// A quarantine entry makes a failing gate non-blocking. Without this check an
// AI agent could write .qakit.quarantine.json and call qakit_verify over MCP to
// silence the very gate it is supposed to make green.
func checkCommittedQuarantine(dir string, qf QuarantineFile) error {
	if len(qf.Entries) == 0 {
		return nil
	}
	refuse := func(reason string) error {
		return fmt.Errorf("%w: %s; over MCP qakit_verify only honors quarantine entries that match HEAD (commit %s, or run `qakit verify` in a terminal)", ErrUncommittedQuarantine, reason, QuarantineFileName)
	}
	out, err := gitShowHEAD(dir, QuarantineFileName)
	if err != nil {
		return refuse(fmt.Sprintf("cannot read %s at HEAD (%s)", QuarantineFileName, gitErrSummary(err)))
	}
	var committed QuarantineFile
	if err := json.Unmarshal(out, &committed); err != nil {
		return refuse(fmt.Sprintf("%s at HEAD is not valid JSON", QuarantineFileName))
	}
	byGate := make(map[string]QuarantineEntry, len(committed.Entries))
	for _, e := range committed.Entries {
		byGate[strings.TrimSpace(e.Gate)] = e
	}
	for _, e := range qf.Entries {
		c, ok := byGate[strings.TrimSpace(e.Gate)]
		if !ok || c != e {
			return refuse(fmt.Sprintf("entry for gate %q differs from HEAD", strings.TrimSpace(e.Gate)))
		}
	}
	return nil
}

// gitShowHEAD returns the content of file (relative to dir) at HEAD.
// "HEAD:./<file>" resolves relative to -C dir, so this works when the file
// lives in a subdirectory of the repository.
func gitShowHEAD(dir, file string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), committedGatesTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "show", "HEAD:./"+file)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd.Output()
}

func gitErrSummary(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
		return strings.TrimSpace(strings.SplitN(string(exitErr.Stderr), "\n", 2)[0])
	}
	return err.Error()
}
