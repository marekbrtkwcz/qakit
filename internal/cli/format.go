package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func isPlainMode(plainFlag bool) bool {
	return plainFlag || os.Getenv("NO_COLOR") != ""
}

func doctorBadge(found, optional, plain bool) string {
	if plain {
		switch {
		case found:
			return "[OK]      "
		case optional:
			return "[OPTIONAL]"
		default:
			return "[MISSING] "
		}
	}
	switch {
	case found:
		return "✅ OK      "
	case optional:
		return "⚠️  OPTIONAL"
	default:
		return "❌ MISSING "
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
		return "♻️  overwrite"
	case engine.ActionUnchanged:
		return "✅ unchanged"
	case engine.ActionSkipExists:
		return "⏭️  skip-exists"
	case engine.ActionSkipUnmanaged:
		return "🛡️  skip-unmanaged"
	case engine.ActionConflictSkip:
		return "⚠️  conflict-skip"
	case engine.ActionRemove:
		return "🗑️  remove"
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
		return "⚠️  modified"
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
		fmt.Fprintf(out, "  %-18s %-48s (%s)\n", actionBadge(f.Action, plain), f.Path, managedTag(f.Managed))
	}
}

// printStatusFiles renders the shared drift table (status).
func printStatusFiles(out io.Writer, files []engine.StatusFile, plain bool) {
	for _, f := range files {
		fmt.Fprintf(out, "  %-14s %-48s (%s)\n", statusBadge(f.State, plain), f.Path, managedTag(f.Managed))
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
	}
}
