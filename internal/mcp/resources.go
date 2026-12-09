package mcp

import (
	"encoding/json"
	"fmt"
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

func collectResources() ([]embeddedResource, error) {
	byURI := map[string]embeddedResource{}

	// 1. Core bundle skills & agents.
	coreBundle, err := assets.LoadBundle("ai-overlay")
	if err != nil {
		return nil, err
	}
	for _, sk := range coreBundle.Skills {
		uri := "qakit://skills/" + sk.Name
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
	for _, ag := range coreBundle.Agents {
		uri := "qakit://agents/" + ag.Name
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

	// 2. Preset AGENTS.md overlays and preset-specific skills/agents.
	for _, preset := range assets.AvailablePresets() {
		bundle, err := assets.LoadBundle(preset)
		if err != nil {
			return nil, err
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
	}

	// 3. Module documentation, skills, and extra agent roles.
	for _, mod := range assets.AvailableModules() {
		info, err := assets.LoadModuleInfo(mod)
		if err != nil {
			return nil, err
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
			return nil, err
		}
		for _, sk := range bundle.Skills {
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
		for _, ag := range bundle.Agents {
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
		}
	}

	out := make([]embeddedResource, 0, len(byURI))
	for _, r := range byURI {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].meta.URI < out[j].meta.URI
	})
	return out, nil
}

func (s *Server) listResources() ([]Resource, error) {
	items, err := collectResources()
	if err != nil {
		return nil, err
	}
	out := make([]Resource, 0, len(items))
	for _, item := range items {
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

	items, err := collectResources()
	if err != nil {
		return nil, &RPCError{Code: ErrCodeInternalError, Message: err.Error()}
	}
	for _, item := range items {
		if item.meta.URI == params.URI {
			return []ResourceContent{{
				URI:      item.meta.URI,
				MimeType: item.meta.MimeType,
				Text:     item.content,
			}}, nil
		}
	}
	return nil, &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("resource not found: %s", params.URI)}
}

func (s *Server) listPrompts() ([]Prompt, error) {
	bundle, err := assets.LoadBundle("ai-overlay")
	if err != nil {
		return nil, err
	}
	prompts := make([]Prompt, 0, len(bundle.Agents))
	for _, ag := range bundle.Agents {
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

	bundle, err := assets.LoadBundle("ai-overlay")
	if err != nil {
		return GetPromptResult{}, &RPCError{Code: ErrCodeInternalError, Message: err.Error()}
	}

	var matched *assets.Agent
	for i := range bundle.Agents {
		if bundle.Agents[i].Name == params.Name {
			matched = &bundle.Agents[i]
			break
		}
	}
	if matched == nil {
		return GetPromptResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("unknown prompt: %s", params.Name)}
	}

	var sb strings.Builder
	sb.WriteString(matched.Body)

	if dir := strings.TrimSpace(params.Arguments["dir"]); dir != "" {
		if agentsRaw, readErr := os.ReadFile(filepath.Join(dir, "AGENTS.md")); readErr == nil && len(agentsRaw) > 0 {
			sb.WriteString("\n\n---\n## Local Project Overlay (AGENTS.md)\n\n")
			sb.WriteString(strings.TrimSpace(string(agentsRaw)))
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
