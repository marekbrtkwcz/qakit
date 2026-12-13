package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
)

type embeddedResource struct {
	meta    Resource
	content string
}

func (s *Server) ensureCatalog() error {
	s.catalogOnce.Do(func() {
		s.resources, s.resourcesByURI, s.agents, s.agentsByName, s.catalogErr = collectCatalog()
	})
	return s.catalogErr
}

func collectCatalog() ([]embeddedResource, map[string]embeddedResource, []assets.Agent, map[string]assets.Agent, error) {
	byURI := map[string]embeddedResource{}
	agentsByName := map[string]assets.Agent{}

	addSkill := func(sk assets.Skill) {
		uri := "qakit://skills/" + sk.Name
		if _, exists := byURI[uri]; !exists {
			byURI[uri] = embeddedResource{
				meta: Resource{
					URI:         uri,
					Name:        sk.Name,
					Description: sk.Description,
					MimeType:    "text/markdown",
				},
				content: string(sk.RawContent),
			}
		}
	}
	addAgent := func(ag assets.Agent) {
		uri := "qakit://agents/" + ag.Name
		if _, exists := byURI[uri]; !exists {
			byURI[uri] = embeddedResource{
				meta: Resource{
					URI:         uri,
					Name:        ag.Name,
					Description: ag.Description,
					MimeType:    "text/markdown",
				},
				content: string(ag.RawContent),
			}
		}
		if _, exists := agentsByName[ag.Name]; !exists {
			agentsByName[ag.Name] = ag
		}
	}

	// 1. Core bundle skills & agents.
	coreBundle, err := assets.LoadBundle("ai-overlay")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, sk := range coreBundle.Skills {
		addSkill(sk)
	}
	for _, ag := range coreBundle.Agents {
		addAgent(ag)
	}

	// 2. Preset AGENTS.md overlays and preset-specific skills/agents.
	for _, preset := range assets.AvailablePresets() {
		bundle, err := assets.LoadBundle(preset)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		presetURI := fmt.Sprintf("qakit://presets/%s/AGENTS.md", preset)
		byURI[presetURI] = embeddedResource{
			meta: Resource{
				URI:         presetURI,
				Name:        preset + "/AGENTS.md",
				Description: fmt.Sprintf("Project overlay template for the %s preset", preset),
				MimeType:    "text/markdown",
			},
			content: string(bundle.AgentsMD),
		}
		for _, sk := range bundle.Skills {
			addSkill(sk)
		}
		for _, ag := range bundle.Agents {
			addAgent(ag)
		}
	}

	// 3. Module documentation, skills, and extra agent roles.
	for _, mod := range assets.AvailableModules() {
		info, err := assets.LoadModuleInfo(mod)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if raw, err := assets.FS.ReadFile(path.Join("modules", mod, "MODULE.md")); err == nil {
			modURI := "qakit://modules/" + mod
			byURI[modURI] = embeddedResource{
				meta: Resource{
					URI:         modURI,
					Name:        mod,
					Description: info.Description,
					MimeType:    "text/markdown",
				},
				content: string(raw),
			}
		}

		// Load module skills/agents using a compatible preset.
		samplePreset := "ai-overlay"
		if len(info.Presets) > 0 {
			samplePreset = info.Presets[0]
		}
		bundle, err := assets.LoadBundle(samplePreset, mod)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		for _, sk := range bundle.Skills {
			addSkill(sk)
		}
		for _, ag := range bundle.Agents {
			addAgent(ag)
		}
	}

	resources := make([]embeddedResource, 0, len(byURI))
	for _, r := range byURI {
		resources = append(resources, r)
	}
	sort.Slice(resources, func(i, j int) bool {
		return resources[i].meta.URI < resources[j].meta.URI
	})

	agents := make([]assets.Agent, 0, len(agentsByName))
	for _, ag := range agentsByName {
		agents = append(agents, ag)
	}
	sort.Slice(agents, func(i, j int) bool {
		return agents[i].Name < agents[j].Name
	})

	return resources, byURI, agents, agentsByName, nil
}

func (s *Server) listResources() ([]Resource, error) {
	if err := s.ensureCatalog(); err != nil {
		return nil, err
	}
	out := make([]Resource, 0, len(s.resources))
	for _, item := range s.resources {
		out = append(out, item.meta)
	}
	return out, nil
}

func (s *Server) readResource(rawParams json.RawMessage) ([]ResourceContent, *RPCError) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		return nil, &RPCError{Code: ErrCodeInvalidParams, Message: "uri is required"}
	}

	if err := s.ensureCatalog(); err != nil {
		return nil, &RPCError{Code: ErrCodeInternalError, Message: err.Error()}
	}
	if item, ok := s.resourcesByURI[params.URI]; ok {
		return []ResourceContent{{
			URI:      item.meta.URI,
			MimeType: item.meta.MimeType,
			Text:     item.content,
		}}, nil
	}
	return nil, &RPCError{Code: ErrCodeResourceNotFound, Message: fmt.Sprintf("resource not found: %s", params.URI)}
}

func (s *Server) listPrompts() ([]Prompt, error) {
	if err := s.ensureCatalog(); err != nil {
		return nil, err
	}
	prompts := make([]Prompt, 0, len(s.agents))
	for _, ag := range s.agents {
		prompts = append(prompts, Prompt{
			Name:        ag.Name,
			Description: ag.Description,
			Arguments: []PromptArgument{
				{
					Name:        "task",
					Description: "Target feature, spec, or test change for this QA role",
					Required:    false,
				},
				{
					Name:        "dir",
					Description: "Optional repository directory to auto-include local AGENTS.md context",
					Required:    false,
				},
			},
		})
	}
	return prompts, nil
}

func (s *Server) getPrompt(rawParams json.RawMessage) (GetPromptResult, *RPCError) {
	var params struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return GetPromptResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: "prompt name is required"}
	}

	if err := s.ensureCatalog(); err != nil {
		return GetPromptResult{}, &RPCError{Code: ErrCodeInternalError, Message: err.Error()}
	}

	matched, ok := s.agentsByName[params.Name]
	if !ok {
		return GetPromptResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("unknown prompt: %s", params.Name)}
	}

	var sb strings.Builder
	sb.WriteString(matched.Body)

	if dir := strings.TrimSpace(params.Arguments["dir"]); dir != "" {
		const maxPromptAgentsBytes = 64 * 1024
		if agentsRaw, readErr := readFileLimited(filepath.Join(dir, "AGENTS.md"), maxPromptAgentsBytes+1); readErr == nil && len(agentsRaw) > 0 {
			sb.WriteString("\n\n---\n## Local Project Overlay (AGENTS.md)\n\n")
			if len(agentsRaw) > maxPromptAgentsBytes {
				truncated := string(agentsRaw[:maxPromptAgentsBytes])
				if idx := strings.LastIndexByte(truncated, '\n'); idx > 0 {
					truncated = truncated[:idx]
				}
				sb.WriteString(strings.TrimSpace(truncated))
				sb.WriteString("\n\n[... AGENTS.md truncated to 64 KiB ...]")
			} else {
				sb.WriteString(strings.TrimSpace(string(agentsRaw)))
			}
		}
	}

	if task := strings.TrimSpace(params.Arguments["task"]); task != "" {
		sb.WriteString("\n\n---\n## Task\n\n")
		sb.WriteString(task)
	}

	return GetPromptResult{
		Description: matched.Description,
		Messages: []PromptMessage{
			{
				Role: "user",
				Content: TextContent{
					Type: "text",
					Text: sb.String(),
				},
			},
		},
	}, nil
}

func readFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBytes))
}
