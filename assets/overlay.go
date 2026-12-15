package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ApplyOverlayDir merges an external team overlay directory (skills/, agents/,
// files/, managed/) on top of bundle. Skills, agents, and files with matching
// names override built-in entries; new ones are added.
func ApplyOverlayDir(bundle *CoreBundle, overlayDir string) error {
	info, err := os.Stat(overlayDir)
	if err != nil {
		return fmt.Errorf("stat overlay %q: %w", overlayDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("overlay %q is not a directory", overlayDir)
	}

	root, err := os.OpenRoot(overlayDir)
	if err != nil {
		return fmt.Errorf("open overlay %q: %w", overlayDir, err)
	}
	defer root.Close()

	fsys := overlayFS{root: root}
	skillMap := make(map[string]Skill, len(bundle.Skills))
	for _, s := range bundle.Skills {
		skillMap[s.Name] = s
	}
	agentMap := make(map[string]Agent, len(bundle.Agents))
	for _, a := range bundle.Agents {
		agentMap[a.Name] = a
	}
	fileMap := make(map[string]TemplateFile, len(bundle.Files))
	for _, f := range bundle.Files {
		fileMap[f.Path] = f
	}

	if err := mergeSkillsFromFS(fsys, "skills", skillMap); err != nil {
		return err
	}
	if err := mergeAgentsFromFS(fsys, "agents", agentMap); err != nil {
		return err
	}
	if err := mergeFilesFromFS(fsys, "files", false, fileMap); err != nil {
		return err
	}
	if err := mergeFilesFromFS(fsys, "managed", true, fileMap); err != nil {
		return err
	}

	bundle.Skills = sortedSkills(skillMap)
	bundle.Agents = sortedAgents(agentMap)
	bundle.Files = sortedFiles(fileMap)
	return nil
}

// overlayFS is an fs.FS backed by os.Root that never follows a symbolic link
// and never reads anything but regular files and directories. os.Root enforces
// kernel-level root confinement (eliminating TOCTOU symlink escapes), while
// checkPath rejects internal symlinks, FIFOs, sockets, and devices with clear
// diagnostics.
type overlayFS struct {
	root *os.Root
}

// checkPath validates name and lstats every component inside the root so a
// symlink or special file anywhere along the way fails before any read.
func (f overlayFS) checkPath(name string) (string, error) {
	// A backslash is a path separator on Windows, so it must never appear in a
	// name that is resolved component by component.
	if !fs.ValidPath(name) || strings.Contains(name, `\`) {
		return "", fmt.Errorf("unsafe overlay path %q", name)
	}
	if name == "." {
		return ".", nil
	}
	rel := ""
	for _, part := range strings.Split(name, "/") {
		rel = path.Join(rel, part)
		info, err := f.root.Lstat(filepath.FromSlash(rel))
		if err != nil {
			return "", err
		}
		if err := assertOverlayMode(rel, info.Mode()); err != nil {
			return "", err
		}
	}
	return filepath.FromSlash(name), nil
}

// assertOverlayMode rejects anything that is not a regular file or directory:
// symlinks (which escape the overlay), FIFOs (which block a read forever),
// sockets, and devices.
func assertOverlayMode(name string, mode fs.FileMode) error {
	switch {
	case mode&fs.ModeSymlink != 0:
		return fmt.Errorf("overlay entry %q is a symbolic link; overlays may only contain regular files and directories", name)
	case mode.IsDir(), mode.IsRegular():
		return nil
	default:
		return fmt.Errorf("overlay entry %q is not a regular file or directory (mode %s)", name, mode)
	}
}

func (f overlayFS) Open(name string) (fs.File, error) {
	p, err := f.checkPath(name)
	if err != nil {
		return nil, err
	}
	return f.root.Open(p)
}

func (f overlayFS) ReadFile(name string) ([]byte, error) {
	p, err := f.checkPath(name)
	if err != nil {
		return nil, err
	}
	return f.root.ReadFile(p)
}

func (f overlayFS) Stat(name string) (fs.FileInfo, error) {
	p, err := f.checkPath(name)
	if err != nil {
		return nil, err
	}
	return f.root.Stat(p)
}

func (f overlayFS) ReadDir(name string) ([]fs.DirEntry, error) {
	p, err := f.checkPath(name)
	if err != nil {
		return nil, err
	}
	dir, err := f.root.Open(p)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	// ReadDir reports entry types from lstat, so a symlinked file or
	// directory is visible here before fs.WalkDir would follow it.
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if entry.IsDir() || entry.Type().IsRegular() {
			continue
		}
		return nil, assertOverlayMode(path.Join(name, entry.Name()), entry.Type())
	}
	return entries, nil
}

// validOverlayName reports whether a frontmatter-provided skill/agent name is a
// single safe path segment. A name like "../../../x" would otherwise escape the
// target directory when the adapter renders it into .agents/skills/<name>/.
func validOverlayName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\") {
		return false
	}
	return path.Clean(name) == name
}

func mergeSkillsFromFS(fsys fs.FS, dir string, dst map[string]Skill) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read overlay %s: %w", dir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := path.Join(dir, entry.Name(), "SKILL.md")
		raw, err := fs.ReadFile(fsys, skillPath)
		if err != nil {
			return fmt.Errorf("read overlay %s: %w", skillPath, err)
		}
		meta, _ := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = entry.Name()
		}
		if !validOverlayName(name) {
			return fmt.Errorf("read overlay %s: unsafe skill name %q", skillPath, name)
		}
		refs, err := loadSkillReferences(fsys, path.Join(dir, entry.Name()), true)
		if err != nil {
			return err
		}
		dst[name] = Skill{
			Name:        name,
			Description: meta["description"],
			RawContent:  raw,
			References:  refs,
		}
	}
	return nil
}

func mergeAgentsFromFS(fsys fs.FS, dir string, dst map[string]Agent) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read overlay %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		agentPath := path.Join(dir, entry.Name())
		raw, err := fs.ReadFile(fsys, agentPath)
		if err != nil {
			return fmt.Errorf("read overlay %s: %w", agentPath, err)
		}
		meta, body := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), ".md")
		}
		if !validOverlayName(name) {
			return fmt.Errorf("read overlay %s: unsafe agent name %q", agentPath, name)
		}
		dst[name] = Agent{
			Name:            name,
			Description:     meta["description"],
			Body:            body,
			RawContent:      raw,
			Tools:           splitCSVFrontmatter(meta["tools"]),
			DisallowedTools: splitCSVFrontmatter(meta["disallowedTools"]),
		}
	}
	return nil
}

func mergeFilesFromFS(fsys fs.FS, dir string, managed bool, dst map[string]TemplateFile) error {
	info, err := fs.Stat(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat overlay %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil
	}
	return fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("read overlay %s: %w", p, err)
		}
		rel := strings.TrimPrefix(p, dir+"/")
		rel = strings.TrimSuffix(rel, ".tmpl")
		if rel == "" || rel == "." || strings.HasSuffix(rel, "/") || !fs.ValidPath(rel) {
			return fmt.Errorf("overlay %s: invalid template path %q", p, rel)
		}
		dst[rel] = TemplateFile{
			Path:    rel,
			Content: raw,
			Managed: managed,
		}
		return nil
	})
}
