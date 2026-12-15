package assets

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed all:core all:presets all:modules
var FS embed.FS

// SkillReference is an optional supplementary Markdown document under a skill's
// references/ directory, emitted alongside SKILL.md so the main SKILL.md stays
// compact within agent context budgets.
type SkillReference struct {
	Name    string
	Content []byte
}

// Skill represents a portable Agent Skill (SKILL.md) with optional references/.
type Skill struct {
	Name        string
	Description string
	RawContent  []byte
	References  []SkillReference
}

// Agent represents a process role definition (*.md).
type Agent struct {
	Name        string
	Description string
	Body        string
	RawContent  []byte
	// Tools is the positive tool allowlist from frontmatter (Claude-style names).
	Tools []string
	// DisallowedTools is the negative tool restriction from frontmatter (Claude-style names).
	DisallowedTools []string
}

// TemplateFile represents a non-adapter project file embedded in a preset or module.
type TemplateFile struct {
	Path    string // slash-separated relative path from repo root
	Content []byte
	Managed bool
}

// CoreBundle holds the neutral core skills, agents, preset template, and attached module assets.
type CoreBundle struct {
	Preset   string
	Modules  []string
	AgentsMD []byte
	Skills   []Skill
	Agents   []Agent
	Files    []TemplateFile
}

// AvailablePresets returns the sorted list of embedded preset names.
func AvailablePresets() []string {
	return listSubdirs("presets")
}

// AvailableModules returns the sorted list of embedded attachable module names.
func AvailableModules() []string {
	return listSubdirs("modules")
}

// ModuleInfo describes an attachable module declared in modules/<name>/MODULE.md frontmatter.
type ModuleInfo struct {
	Name        string
	Description string
	// Presets lists compatible presets; empty means compatible with every preset.
	Presets []string
}

// SupportsPreset reports whether the module can be attached to the given preset.
func (m ModuleInfo) SupportsPreset(preset string) bool {
	return len(m.Presets) == 0 || containsString(m.Presets, preset)
}

// LoadModuleInfo reads metadata for an embedded module.
func LoadModuleInfo(name string) (ModuleInfo, error) {
	name = NormalizeModuleName(name)
	if !containsString(AvailableModules(), name) {
		return ModuleInfo{}, fmt.Errorf("unknown module %q (available: %s)", name, strings.Join(AvailableModules(), ", "))
	}
	info := ModuleInfo{Name: name}
	raw, err := FS.ReadFile(path.Join("modules", name, "MODULE.md"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return info, nil
		}
		return ModuleInfo{}, fmt.Errorf("read module %s metadata: %w", name, err)
	}
	meta, _ := parseFrontmatter(string(raw))
	info.Description = meta["description"]
	for _, p := range strings.Split(meta["presets"], ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			info.Presets = append(info.Presets, p)
		}
	}
	sort.Strings(info.Presets)
	return info, nil
}

// NormalizeModuleName canonicalizes a module name (lowercase, trimmed, optional leading '+' stripped).
func NormalizeModuleName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	return strings.TrimPrefix(n, "+")
}

// LoadBundle loads the neutral core skills/agents, the selected preset, and any attached modules.
func LoadBundle(preset string, modules ...string) (CoreBundle, error) {
	preset = strings.ToLower(strings.TrimSpace(preset))
	if !containsString(AvailablePresets(), preset) {
		return CoreBundle{}, fmt.Errorf("unknown preset %q (available: %s)", preset, strings.Join(AvailablePresets(), ", "))
	}

	normalizedModules, err := normalizeAndValidateModules(modules)
	if err != nil {
		return CoreBundle{}, err
	}

	agentsMD, err := FS.ReadFile(path.Join("presets", preset, "AGENTS.md"))
	if err != nil {
		return CoreBundle{}, fmt.Errorf("read preset AGENTS.md: %w", err)
	}

	skillMap := map[string]Skill{}
	agentMap := map[string]Agent{}
	fileMap := map[string]TemplateFile{}

	if err := mergeLayer("core", skillMap, agentMap, fileMap); err != nil {
		return CoreBundle{}, err
	}

	presetRoot := path.Join("presets", preset)
	if err := mergeLayer(presetRoot, skillMap, agentMap, fileMap); err != nil {
		return CoreBundle{}, err
	}

	for _, mod := range normalizedModules {
		info, err := LoadModuleInfo(mod)
		if err != nil {
			return CoreBundle{}, err
		}
		if !info.SupportsPreset(preset) {
			return CoreBundle{}, fmt.Errorf("module %q is not compatible with preset %q (supported presets: %s)",
				mod, preset, strings.Join(info.Presets, ", "))
		}

		modRoot := path.Join("modules", mod)
		if err := mergeLayer(modRoot, skillMap, agentMap, fileMap); err != nil {
			return CoreBundle{}, err
		}
		presetOverride := path.Join(modRoot, "presets", preset)
		if dirExists(presetOverride) {
			if err := mergeLayer(presetOverride, skillMap, agentMap, fileMap); err != nil {
				return CoreBundle{}, err
			}
		} else if defaultOverride := path.Join(modRoot, "presets", "default"); dirExists(defaultOverride) {
			if err := mergeLayer(defaultOverride, skillMap, agentMap, fileMap); err != nil {
				return CoreBundle{}, err
			}
		}
	}

	return CoreBundle{
		Preset:   preset,
		Modules:  normalizedModules,
		AgentsMD: agentsMD,
		Skills:   sortedSkills(skillMap),
		Agents:   sortedAgents(agentMap),
		Files:    sortedFiles(fileMap),
	}, nil
}

func normalizeAndValidateModules(modules []string) ([]string, error) {
	available := AvailableModules()
	seen := map[string]bool{}
	result := make([]string, 0, len(modules))

	for _, raw := range modules {
		mod := NormalizeModuleName(raw)
		if mod == "" {
			continue
		}
		if !containsString(available, mod) {
			return nil, fmt.Errorf("unknown module %q (available: %s)", raw, strings.Join(available, ", "))
		}
		if !seen[mod] {
			seen[mod] = true
			result = append(result, mod)
		}
	}
	sort.Strings(result)
	return result, nil
}

func mergeLayer(root string, skillMap map[string]Skill, agentMap map[string]Agent, fileMap map[string]TemplateFile) error {
	if err := mergeSkillsFromDir(path.Join(root, "skills"), skillMap); err != nil {
		return err
	}
	if err := mergeAgentsFromDir(path.Join(root, "agents"), agentMap); err != nil {
		return err
	}
	if err := mergeFilesFromDir(path.Join(root, "files"), false, fileMap); err != nil {
		return err
	}
	if err := mergeFilesFromDir(path.Join(root, "managed"), true, fileMap); err != nil {
		return err
	}
	return nil
}

func mergeSkillsFromDir(dir string, dst map[string]Skill) error {
	entries, err := fs.ReadDir(FS, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", dir, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := path.Join(dir, entry.Name(), "SKILL.md")
		raw, err := FS.ReadFile(skillPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", skillPath, err)
		}
		meta, _ := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = entry.Name()
		}
		refs, err := loadSkillReferences(FS, path.Join(dir, entry.Name()), false)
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

func loadSkillReferences(fsys fs.FS, skillDir string, validateNames bool) ([]SkillReference, error) {
	refsDir := path.Join(skillDir, "references")
	entries, err := fs.ReadDir(fsys, refsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", refsDir, err)
	}
	var refs []SkillReference
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		if validateNames {
			stem := strings.TrimSuffix(entry.Name(), ".md")
			if !validOverlayName(stem) {
				return nil, fmt.Errorf("read overlay %s: unsafe reference filename %q", refsDir, entry.Name())
			}
		}
		refPath := path.Join(refsDir, entry.Name())
		raw, err := fs.ReadFile(fsys, refPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", refPath, err)
		}
		refs = append(refs, SkillReference{
			Name:    entry.Name(),
			Content: raw,
		})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })
	return refs, nil
}

func mergeAgentsFromDir(dir string, dst map[string]Agent) error {
	entries, err := fs.ReadDir(FS, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		agentPath := path.Join(dir, entry.Name())
		raw, err := FS.ReadFile(agentPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", agentPath, err)
		}
		meta, body := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), ".md")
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

func mergeFilesFromDir(dir string, managed bool, dst map[string]TemplateFile) error {
	if !dirExists(dir) {
		return nil
	}

	return fs.WalkDir(FS, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := FS.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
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

func listSubdirs(root string) []string {
	entries, err := fs.ReadDir(FS, root)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

func dirExists(p string) bool {
	info, err := fs.Stat(FS, p)
	return err == nil && info.IsDir()
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func sortedSkills(m map[string]Skill) []Skill {
	out := make([]Skill, 0, len(m))
	for _, s := range m {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func sortedAgents(m map[string]Agent) []Agent {
	out := make([]Agent, 0, len(m))
	for _, a := range m {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func sortedFiles(m map[string]TemplateFile) []TemplateFile {
	out := make([]TemplateFile, 0, len(m))
	for _, f := range m {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// splitCSVFrontmatter splits a comma-separated (or YAML flow list `[a, b]`)
// frontmatter value into clean entries.
func splitCSVFrontmatter(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		v = strings.TrimSpace(v[1 : len(v)-1])
		if v == "" {
			return nil
		}
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = unquoteFrontmatterScalar(strings.TrimSpace(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func unquoteFrontmatterScalar(v string) string {
	if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		return v[1 : len(v)-1]
	}
	return v
}

// parseFrontmatter extracts simple key: value pairs from leading YAML frontmatter.
func parseFrontmatter(content string) (map[string]string, string) {
	meta := map[string]string{}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return meta, strings.TrimSpace(normalized)
	}

	rest := normalized[4:]
	var header, body string
	switch {
	case rest == "---":
		return meta, ""
	case strings.HasPrefix(rest, "---\n"):
		return meta, strings.TrimSpace(rest[4:])
	default:
		if endIdx := strings.Index(rest, "\n---\n"); endIdx != -1 {
			header = rest[:endIdx]
			body = strings.TrimSpace(rest[endIdx+5:])
		} else if strings.HasSuffix(rest, "\n---") {
			header = rest[:len(rest)-4]
			body = ""
		} else {
			return meta, strings.TrimSpace(normalized)
		}
	}

	for _, line := range strings.Split(header, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = unquoteFrontmatterScalar(strings.TrimSpace(v))
		meta[k] = v
	}
	return meta, body
}
