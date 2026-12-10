package mcp

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func boolPtr(v bool) *bool { return &v }

func readOnlyAnnotations() *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	}
}

func mutatingAnnotations(idempotent bool) *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(true),
		IdempotentHint:  boolPtr(idempotent),
		OpenWorldHint:   boolPtr(false),
	}
}

func (s *Server) listTools() []Tool {
	presets := assets.AvailablePresets()
	modules := assets.AvailableModules()
	adapters := adapter.Available()
	tools := doctor.ToolNames()

	return []Tool{
		{
			Name:        "qakit_doctor",
			Description: "Check local runtimes and AI CLI binaries without modifying the system (auto-detects preset requirements from .qakit.json when dir is provided).",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Optional repository directory to read .qakit.json preset/module requirements.",
					},
					"tools": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": tools},
						"description": fmt.Sprintf("Optional list of tool names to check (%s).", strings.Join(tools, ", ")),
					},
				},
			},
		},
		{
			Name:        "qakit_list",
			Description: "List available qakit presets, attachable modules (with compatibility), and AI client adapters.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties":           map[string]any{},
			},
		},
		{
			Name:        "qakit_status",
			Description: "Report drift against .qakit.json without modifying files (ok, modified, outdated, missing, orphaned).",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_diff",
			Description: "Show unified diffs for drifted managed files without modifying disk.",
			Annotations: readOnlyAnnotations(),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_init",
			Description: "Initialize QA skills, agent roles, domain presets, and AI client adapters in a repository (supports dry_run).",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"preset": map[string]any{
						"type":        "string",
						"enum":        presets,
						"description": fmt.Sprintf("Preset name (%s). Omit to keep the preset from an existing .qakit.json (default ai-overlay).", strings.Join(presets, ", ")),
					},
					"overlay": map[string]any{
						"type":        "string",
						"description": "Optional external team overlay directory path or Git URL (pass 'none' to clear).",
					},
					"adapters": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": fmt.Sprintf("AI client adapters (%s, or ['all']). Omit to keep adapters from an existing .qakit.json (default ['all']).", strings.Join(adapters, ", ")),
					},
					"modules": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": modules},
						"description": fmt.Sprintf("Optional modules to attach during init (%s).", strings.Join(modules, ", ")),
					},
					"go_module": map[string]any{
						"type":        "string",
						"description": "Optional Go module path for go-api scaffolds (defaults to directory name).",
					},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview planned changes without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite existing managed files (never overwrites local overlays)."},
				},
			},
		},
		{
			Name:        "qakit_verify",
			Description: "Run the active preset's quality gates twice in a row (green twice) and report every gate execution as JSON.",
			Annotations: &ToolAnnotations{
				ReadOnlyHint:    boolPtr(false),
				DestructiveHint: boolPtr(false),
				IdempotentHint:  boolPtr(false),
				OpenWorldHint:   boolPtr(false),
			},
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
				},
			},
		},
		{
			Name:        "qakit_sync",
			Description: "Safely update managed qakit files using .qakit.json SHA-256 digests and prune unmodified orphans.",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview sync actions without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite locally modified managed files."},
				},
			},
		},
		{
			Name:        "qakit_add",
			Description: "Attach one or more optional QA modules to an existing repository (.qakit.json).",
			Annotations: mutatingAnnotations(true),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"required":             []string{"modules"},
				"properties": map[string]any{
					"dir": map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"modules": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": modules},
						"description": fmt.Sprintf("Modules to attach (%s).", strings.Join(modules, ", ")),
					},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview changes without writing to disk."},
					"force":   map[string]any{"type": "boolean", "description": "Overwrite locally modified managed files."},
				},
			},
		},
		{
			Name:        "qakit_remove",
			Description: "Detach one or more QA modules from an existing repository and remove unmodified managed files.",
			Annotations: mutatingAnnotations(false),
			InputSchema: map[string]any{
				"additionalProperties": false,
				"type":                 "object",
				"required":             []string{"modules"},
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Target repository directory (defaults to '.')."},
					"modules": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Modules to detach."},
					"dry_run": map[string]any{"type": "boolean", "description": "Preview removal without modifying disk."},
					"force":   map[string]any{"type": "boolean", "description": "Remove locally modified managed orphans."},
				},
			},
		},
	}
}

type callToolParams struct {
	Name string `json:"name"`
	// _meta is reserved by the MCP spec (e.g. progressToken); accepted and ignored.
	Meta      json.RawMessage `json:"_meta,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

func (s *Server) callTool(rawParams json.RawMessage) (CallToolResult, *RPCError) {
	var params callToolParams
	dec := json.NewDecoder(strings.NewReader(string(rawParams)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&params); err != nil {
		return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("invalid params: %v", err)}
	}

	switch params.Name {
	case "qakit_doctor":
		var args struct {
			Dir   string   `json:"dir"`
			Tools []string `json:"tools"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		results, m, runErr := doctor.RunForDir(args.Tools, args.Dir, runtime.GOOS, nil)
		if runErr != nil {
			return toolError(runErr), nil
		}
		missing := 0
		for _, r := range results {
			if !r.Satisfied() && !r.Tool.Optional {
				missing++
			}
		}
		payload := map[string]any{
			"os":              runtime.GOOS,
			"arch":            runtime.GOARCH,
			"missingRequired": missing,
			"tools":           results,
		}
		if m != nil {
			payload["preset"] = m.Preset
			payload["modules"] = m.Modules
		}
		return toolJSON(payload), nil

	case "qakit_list":
		res, err := engine.List()
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_status":
		var args struct {
			Dir string `json:"dir"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Status(engine.StatusOptions{Dir: args.Dir, QakitVersion: s.version})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_diff":
		var args struct {
			Dir string `json:"dir"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Diff(engine.DiffOptions{Dir: args.Dir})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_init":
		var args struct {
			Dir      string   `json:"dir"`
			Preset   string   `json:"preset"`
			Overlay  string   `json:"overlay"`
			Adapters []string `json:"adapters"`
			Modules  []string `json:"modules"`
			GoModule string   `json:"go_module"`
			DryRun   bool     `json:"dry_run"`
			Force    bool     `json:"force"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		// Empty preset/adapters inherit from an existing .qakit.json (or default
		// to ai-overlay/all for a fresh repository) inside engine.Init.
		res, err := engine.Init(engine.InitOptions{
			Dir:          args.Dir,
			Preset:       args.Preset,
			Overlay:      args.Overlay,
			Modules:      args.Modules,
			Adapters:     args.Adapters,
			DryRun:       args.DryRun,
			Force:        args.Force,
			GoModule:     args.GoModule,
			QakitVersion: s.version,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_verify":
		var args struct {
			Dir string `json:"dir"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Verify(engine.VerifyOptions{Dir: args.Dir})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_sync":
		var args struct {
			Dir    string `json:"dir"`
			DryRun bool   `json:"dry_run"`
			Force  bool   `json:"force"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Sync(engine.SyncOptions{
			Dir:          args.Dir,
			DryRun:       args.DryRun,
			Force:        args.Force,
			QakitVersion: s.version,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_add":
		var args struct {
			Dir     string   `json:"dir"`
			Modules []string `json:"modules"`
			DryRun  bool     `json:"dry_run"`
			Force   bool     `json:"force"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Add(engine.AddOptions{
			Dir:          args.Dir,
			Modules:      args.Modules,
			DryRun:       args.DryRun,
			Force:        args.Force,
			QakitVersion: s.version,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_remove":
		var args struct {
			Dir     string   `json:"dir"`
			Modules []string `json:"modules"`
			DryRun  bool     `json:"dry_run"`
			Force   bool     `json:"force"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Remove(engine.RemoveOptions{
			Dir:          args.Dir,
			Modules:      args.Modules,
			DryRun:       args.DryRun,
			Force:        args.Force,
			QakitVersion: s.version,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	default:
		return CallToolResult{}, &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("unknown tool: %s", params.Name)}
	}
}

func unmarshalOptionalArgs(raw json.RawMessage, dst any) *RPCError {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return &RPCError{Code: ErrCodeInvalidParams, Message: fmt.Sprintf("invalid tool arguments: %v (check the tool's input schema for exact field names)", err)}
	}
	return nil
}

func toolJSON(v any) CallToolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return toolError(err)
	}
	return CallToolResult{
		Content: []TextContent{{Type: "text", Text: string(b)}},
	}
}

func toolError(err error) CallToolResult {
	return CallToolResult{
		Content: []TextContent{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
}
