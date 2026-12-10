package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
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

	fsys := os.DirFS(overlayDir)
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
		dst[name] = Skill{
			Name:        name,
			Description: meta["description"],
			RawContent:  raw,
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
		dst[rel] = TemplateFile{
			Path:    rel,
			Content: raw,
			Managed: managed,
		}
		return nil
	})
}
