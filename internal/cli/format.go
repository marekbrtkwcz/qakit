package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rivo/uniseg"
	"golang.org/x/term"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// isPlainMode reports whether output to out must be ASCII-only: --plain,
// NO_COLOR, or out being a file that is not a terminal (redirect, pipe, CI
// log), where emoji only clutter logs and grep. In-memory writers (tests,
// embedding callers) keep the caller's choice.
func isPlainMode(plainFlag bool, out io.Writer) bool {
	if plainFlag || os.Getenv("NO_COLOR") != "" {
		return true
	}
	if f, ok := out.(*os.File); ok && !isTerminal(f) {
		return true
	}
	return false
}

// isTerminal is a variable so tests can simulate a TTY.
var isTerminal = func(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// padRight pads s with spaces to width terminal columns. Unlike fmt's %-Ns,
// which counts runes, it measures display width so a wide emoji badge keeps
// the next column aligned.
//
// Table badges use only single-code-point emoji with East Asian Width "W"
// (always two columns). Emoji that need a U+FE0F variation selector (⚠️, ♻️,
// 🛡️, 🗑️, ⏭️) are avoided in tables: terminals disagree on whether they take
// one column or two, so no padding can align them everywhere.
func padRight(s string, width int) string {
	if w := uniseg.StringWidth(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

func doctorResultBadge(found, versionOK, optional, plain bool) string {
	if found && !versionOK {
		if plain {
			return "[OUTDATED]"
		}
		return "🔄 OUTDATED"
	}
	return doctorBadge(found && versionOK, optional, plain)
}

func doctorBadge(found, optional, plain bool) string {
	if plain {
		switch {
		case found:
			return "[OK]"
		case optional:
			return "[OPTIONAL]"
		default:
			return "[MISSING]"
		}
	}
	switch {
	case found:
		return "✅ OK"
	case optional:
		return "🟡 OPTIONAL"
	default:
		return "❌ MISSING"
	}
}

func actionBadge(action engine.Action, plain bool) string {
	if plain {
		return string(action)
	}
	switch action {
	case engine.ActionCreate:
		return "✨ create"
	case engine.ActionUpdate:
		return "🔄 update"
	case engine.ActionOverwrite:
		return "🔁 overwrite"
	case engine.ActionUnchanged:
		return "✅ unchanged"
	case engine.ActionSkipExists:
		return "⏩ skip-exists"
	case engine.ActionSkipUnmanaged:
		return "🔒 skip-unmanaged"
	case engine.ActionConflictSkip:
		return "🟡 conflict-skip"
	case engine.ActionRemove:
		return "🚮 remove"
	case engine.ActionUntrack:
		return "📤 untrack"
	default:
		return string(action)
	}
}

func statusBadge(state engine.FileState, plain bool) string {
	if plain {
		return string(state)
	}
	switch state {
	case engine.StatusOK:
		return "✅ ok"
	case engine.StatusModified:
		return "🟡 modified"
	case engine.StatusOutdated:
		return "🔄 outdated"
	case engine.StatusMissing:
		return "❌ missing"
	case engine.StatusOrphaned:
		return "👻 orphaned"
	default:
		return string(state)
	}
}

// Display widths of the badge columns in the shared tables.
const (
	actionColumnWidth = 18
	statusColumnWidth = 14
	doctorColumnWidth = 11
	auditColumnWidth  = 18
	gateColumnWidth   = 8
)

func headerPrefix(icon string, plain bool) string {
	if plain {
		return ""
	}
	return icon + " "
}

// managedTag renders the managed/local-overlay suffix used by file tables.
func managedTag(managed bool) string {
	if managed {
		return "managed"
	}
	return "local-overlay"
}

// printFileResults renders the shared action table (init, add, remove, sync).
func printFileResults(out io.Writer, files []engine.FileResult, plain bool) {
	for _, f := range files {
		fmt.Fprintf(out, "  %s %-48s (%s)\n", padRight(actionBadge(f.Action, plain), actionColumnWidth), f.Path, managedTag(f.Managed))
	}
}

// printStatusFiles renders the shared drift table (status).
func printStatusFiles(out io.Writer, files []engine.StatusFile, plain bool) {
	for _, f := range files {
		fmt.Fprintf(out, "  %s %-48s (%s)\n", padRight(statusBadge(f.State, plain), statusColumnWidth), f.Path, managedTag(f.Managed))
	}
}

// printWarnings renders warnings on their own lines. blankFirst inserts an
// empty line before the first warning (used by mutating commands).
func printWarnings(out io.Writer, warnings []string, plain bool, blankFirst bool) {
	prefix := ""
	if blankFirst {
		prefix = "\n"
	}
	for _, w := range warnings {
		fmt.Fprintf(out, "%s%s%s\n", prefix, headerPrefix("⚠️", plain), w)
		prefix = ""
	}
}
