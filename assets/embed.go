package assets

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed core presets
var FS embed.FS

// Skill represents a portable Agent Skill (SKILL.md) from assets/core/skills/.
type Skill struct {
	Name        string
	Description string
	RawContent  []byte
}

// Agent represents a process role definition from assets/core/agents/.
type Agent struct {
	Name        string
	Description string
	Body        string
	RawContent  []byte
}

// CoreBundle holds the neutral core skills, agents, and preset template.
type CoreBundle struct {
	Preset       string
	AgentsMD     []byte
	Skills       []Skill
	Agents       []Agent
}

// AvailablePresets returns the list of embedded preset names.
func AvailablePresets() []string {
	return []string{"ai-overlay"}
}

// LoadBundle loads the neutral core skills/agents and the selected preset template.
func LoadBundle(preset string) (CoreBundle, error) {
	if preset != "ai-overlay" {
		return CoreBundle{}, fmt.Errorf("unknown preset %q (available: %s)", preset, strings.Join(AvailablePresets(), ", "))
	}

	agentsMD, err := FS.ReadFile(path.Join("presets", preset, "AGENTS.md"))
	if err != nil {
		return CoreBundle{}, fmt.Errorf("read preset AGENTS.md: %w", err)
	}

	skills, err := loadSkills()
	if err != nil {
		return CoreBundle{}, err
	}

	agents, err := loadAgents()
	if err != nil {
		return CoreBundle{}, err
	}

	return CoreBundle{
		Preset:   preset,
		AgentsMD: agentsMD,
		Skills:   skills,
		Agents:   agents,
	}, nil
}

func loadSkills() ([]Skill, error) {
	entries, err := fs.ReadDir(FS, "core/skills")
	if err != nil {
		return nil, fmt.Errorf("read core/skills: %w", err)
	}

	var skills []Skill
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := path.Join("core/skills", entry.Name(), "SKILL.md")
		raw, err := FS.ReadFile(skillPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", skillPath, err)
		}
		meta, _ := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = entry.Name()
		}
		skills = append(skills, Skill{
			Name:        name,
			Description: meta["description"],
			RawContent:  raw,
		})
	}

	sort.Slice(skills, func(i, j int) bool {
		return skills[i].Name < skills[j].Name
	})
	return skills, nil
}

func loadAgents() ([]Agent, error) {
	entries, err := fs.ReadDir(FS, "core/agents")
	if err != nil {
		return nil, fmt.Errorf("read core/agents: %w", err)
	}

	var agents []Agent
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		agentPath := path.Join("core/agents", entry.Name())
		raw, err := FS.ReadFile(agentPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", agentPath, err)
		}
		meta, body := parseFrontmatter(string(raw))
		name := meta["name"]
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), ".md")
		}
		agents = append(agents, Agent{
			Name:        name,
			Description: meta["description"],
			Body:        body,
			RawContent:  raw,
		})
	}

	sort.Slice(agents, func(i, j int) bool {
		return agents[i].Name < agents[j].Name
	})
	return agents, nil
}

// parseFrontmatter extracts simple key: value pairs from leading YAML frontmatter.
func parseFrontmatter(content string) (map[string]string, string) {
	meta := map[string]string{}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return meta, strings.TrimSpace(normalized)
	}

	rest := normalized[4:]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx == -1 {
		return meta, strings.TrimSpace(normalized)
	}

	header := rest[:endIdx]
	body := strings.TrimSpace(rest[endIdx+5:])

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
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		meta[k] = v
	}
	return meta, body
}
