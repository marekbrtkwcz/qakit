package toolradar

import (
	"fmt"
	"strings"
)

// FormatMarkdown renders a human- and agent-readable Markdown summary of a
// toolradar Report. When outdatedOnly is true, up-to-date entries are omitted
// from the table.
func FormatMarkdown(rep Report, outdatedOnly bool) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# 📡 qakit Tool Radar (%s)\n\n", rep.GeneratedAt.Format("2006-01-02"))
	fmt.Fprintf(&b,
		"Total: **%d** | 🔴 Major: **%d** | 🟡 Minor: **%d** | 🟢 Patch: **%d** | ℹ️ Unpinned: **%d** | ✅ Up-to-date: **%d** | ⚠️ Errors: **%d**",
		rep.Summary.Total,
		rep.Summary.Major,
		rep.Summary.Minor,
		rep.Summary.Patch,
		rep.Summary.Unpinned,
		rep.Summary.UpToDate,
		rep.Summary.Errors,
	)
	if rep.Summary.Vulnerable > 0 {
		fmt.Fprintf(&b, " | 🛡️ Vulnerable: **%d**", rep.Summary.Vulnerable)
	}
	if rep.Summary.Deprecated > 0 {
		fmt.Fprintf(&b, " | ⛔ Deprecated/Archived: **%d**", rep.Summary.Deprecated)
	}
	if rep.Summary.SchemaDrifts > 0 {
		fmt.Fprintf(&b, " | 📐 Schema drifts: **%d**", rep.Summary.SchemaDrifts)
	}
	if rep.Summary.RuntimeDrifts > 0 {
		fmt.Fprintf(&b, " | ⚙️ Runtime floor drifts: **%d**", rep.Summary.RuntimeDrifts)
	}
	b.WriteString("\n\n")

	var rows []Result
	for _, r := range rep.Results {
		if outdatedOnly && r.Severity == SeverityUpToDate {
			continue
		}
		rows = append(rows, r)
	}

	if len(rows) == 0 {
		b.WriteString("✅ All tracked tools are up to date.\n")
		if len(rep.SchemaDrifts) > 0 {
			b.WriteString("\n## 📐 Config Schema Drifts\n\n")
			for _, d := range rep.SchemaDrifts {
				fmt.Fprintf(&b, "- `%s` (`%s`): `$schema` is `%s`, `package.json` pins `%s`\n", d.File, d.Tool, d.SchemaVersion, d.PackageVersion)
			}
		}
		return b.String()
	}

	b.WriteString("| Status | Tool | Ecosystem | Current | Latest | Presets | Release / Notes |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	for _, r := range rows {
		current := r.Target.Current
		if current == "" {
			current = "—"
		}
		latest := r.Latest
		if latest == "" {
			latest = "—"
		}
		presets := strings.Join(r.Target.Presets, ", ")
		if presets == "" {
			presets = "—"
		}
		linkCol := "—"
		if r.Error != "" {
			linkCol = fmt.Sprintf("error: %s", sanitizeCell(r.Error))
		} else if r.ReleaseURL != "" {
			label := "releases"
			if r.PublishedAt != "" {
				label = r.PublishedAt
			}
			linkCol = fmt.Sprintf("[%s](%s)", label, r.ReleaseURL)
		}
		if r.Deprecated != "" {
			linkCol += " — **DEPRECATED:** " + sanitizeCell(r.Deprecated)
		}
		if r.Archived {
			linkCol += " — **ARCHIVED repo**"
		}
		if len(r.Vulnerabilities) > 0 {
			ids := make([]string, 0, len(r.Vulnerabilities))
			for _, v := range r.Vulnerabilities {
				ids = append(ids, fmt.Sprintf("[%s](%s)", v.ID, v.URL))
			}
			linkCol += " — **CVE:** " + strings.Join(ids, ", ")
		}
		if r.Target.Notes != "" {
			linkCol += " — " + sanitizeCell(r.Target.Notes)
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | `%s` | `%s` | %s | %s |\n",
			severityBadge(r.Severity),
			r.Target.Name,
			r.Target.Ecosystem,
			current,
			latest,
			presets,
			linkCol,
		)
	}

	// Emit release note snippets if --notes populated any.
	var withNotes []Result
	for _, r := range rows {
		if r.ReleaseNotes != "" {
			withNotes = append(withNotes, r)
		}
	}
	if len(withNotes) > 0 {
		b.WriteString("\n## 📝 Latest Release Notes\n\n")
		for _, r := range withNotes {
			fmt.Fprintf(&b, "### `%s` (`%s` → `%s`)\n", r.Target.Name, fallbackDash(r.Target.Current), r.Latest)
			if r.ReleaseURL != "" {
				fmt.Fprintf(&b, "Source: %s\n\n", r.ReleaseURL)
			}
			b.WriteString(r.ReleaseNotes)
			b.WriteString("\n\n")
		}
	}

	if len(rep.SchemaDrifts) > 0 {
		b.WriteString("\n## 📐 Config Schema Drifts\n\n")
		for _, d := range rep.SchemaDrifts {
			fmt.Fprintf(&b, "- `%s` (`%s`): `$schema` is `%s`, `package.json` pins `%s`\n", d.File, d.Tool, d.SchemaVersion, d.PackageVersion)
		}
	}
	if len(rep.RuntimeDrifts) > 0 {
		b.WriteString("\n## ⚙️ Runtime Min-Version Drifts\n\n")
		for _, d := range rep.RuntimeDrifts {
			fmt.Fprintf(&b, "- `%s` (`%s`): manifest declares `%s`, `qakit doctor` enforces `%s`\n", d.File, d.Runtime, d.Declared, d.DoctorMin)
		}
	}

	return b.String()
}

func severityBadge(s Severity) string {
	switch s {
	case SeverityMajor:
		return "🔴 major"
	case SeverityMinor:
		return "🟡 minor"
	case SeverityPatch:
		return "🟢 patch"
	case SeverityUpToDate:
		return "✅ ok"
	case SeverityUnpinned:
		return "ℹ️ runtime"
	case SeverityError:
		return "⚠️ error"
	default:
		return string(s)
	}
}

func sanitizeCell(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return s
}

func fallbackDash(s string) string {
	if s == "" {
		return "unpinned"
	}
	return s
}
