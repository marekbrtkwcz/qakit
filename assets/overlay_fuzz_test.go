package assets

import (
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// FuzzValidOverlayName guards the path-traversal check on frontmatter names:
// anything accepted must be a single local path segment that adapters can
// safely render under .agents/skills/<name>/.
func FuzzValidOverlayName(f *testing.F) {
	seeds := []string{
		"qa-planner",
		"../../../x",
		"..",
		".",
		"",
		"a/b",
		`a\b`,
		"a//b",
		"..x",
		"x..",
		".hidden",
		"ok name",
		"con",
		"a/../b",
		"\x00nul",
		"name\r\n",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		valid := validOverlayName(name)
		if !valid {
			return
		}
		if name == "" || name == "." || name == ".." ||
			strings.ContainsAny(name, "/\\") || path.Clean(name) != name {
			t.Fatalf("validOverlayName(%q) = true for an unsafe name", name)
		}
		// A valid overlay name must stay inside the target dir when joined
		// (filepath.IsLocal alone is too strict on Windows: reserved device
		// names like "con" are single segments but not IsLocal).
		joined := filepath.Join("base", name)
		rel, err := filepath.Rel("base", joined)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("validOverlayName(%q) = true but joining escapes the target dir: %q", name, joined)
		}
	})
}

// FuzzOverlaySkillName: whatever name an overlay SKILL.md frontmatter carries,
// merging must either reject it or accept only a name that stays inside the
// target directory when rendered.
func FuzzOverlaySkillName(f *testing.F) {
	seeds := []string{
		"team-auth",
		"../../../etc/cron.d/x",
		`..\..\x`,
		"a/b",
		"..",
		"",
		"normal-name",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		content := "---\nname: " + name + "\ndescription: fuzz\n---\nbody\n"
		fsys := fstest.MapFS{
			"skills/s/SKILL.md": &fstest.MapFile{Data: []byte(content)},
		}
		dst := map[string]Skill{}
		err := mergeSkillsFromFS(fsys, "skills", dst)
		if err != nil {
			return
		}
		// Whatever frontmatter parsing does with the fuzzed name, every
		// accepted skill name must be a single safe path segment.
		if len(dst) != 1 {
			t.Fatalf("expected exactly one merged skill for frontmatter name %q, got %v", name, keysOf(dst))
		}
		for _, merged := range dst {
			rel, err := filepath.Rel("base", filepath.Join("base", merged.Name))
			if !validOverlayName(merged.Name) || err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Fatalf("mergeSkillsFromFS accepted unsafe skill name %q (from frontmatter %q)", merged.Name, name)
			}
		}
	})
}

func keysOf(m map[string]Skill) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
