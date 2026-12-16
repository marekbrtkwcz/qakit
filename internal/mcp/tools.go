package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/engine/dirlock"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

// newMCPRadarClient is injectable so MCP tests can run offline against httptest.
var newMCPRadarClient = func(timeout time.Duration, token string, fetchNotes bool) *toolradar.Client {
	return toolradar.NewClient(timeout, token, fetchNotes)
}

// denyRemoteFetch is the MCP-wide overlay approver: an MCP tool call must
// never download a new remote source. A warm cache at the lockfile-pinned
// commit still resolves offline (the approver is only consulted on a cache
// miss), so read-only MCP calls keep working in CI; anything that would
// clone is refused — a human runs `qakit init/overlay update` in a terminal.
func denyRemoteFetch(string) bool { return false }

type callToolParams struct {
	Name string `json:"name"`
	// _meta is parsed by the session (protocol version, capabilities, progress
	// token) and deliberately left raw here.
	Meta      json.RawMessage `json:"_meta,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	// inputResponses/requestState belong to the multi-round-trip pattern. qakit
	// never asks for additional input, but rejecting them would break a
	// spec-compliant client that always sends the fields.
	InputResponses json.RawMessage `json:"inputResponses,omitempty"`
	RequestState   string          `json:"requestState,omitempty"`
}

func (sess *session) callTool(ctx context.Context, proto protoContext, rawParams json.RawMessage) (CallToolResult, *RPCError) {
	s := sess.srv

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
		if warnings := doctor.RepoWarnings(args.Dir, m); len(warnings) > 0 {
			payload["warnings"] = warnings
		}
		return toolJSON(payload), nil

	case "qakit_doctor_fix":
		var args struct {
			Dir string `json:"dir"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		dir := args.Dir
		if strings.TrimSpace(dir) == "" {
			dir = "."
		}
		// Serialize with qakit_sync/qakit_add on the same repository: the
		// fixes rewrite CLAUDE.md/GEMINI.md and git config.
		unlock := dirlock.Lock(dir)
		defer unlock()
		m, err := loadManifestForDir(dir)
		if err != nil {
			return toolError(fmt.Errorf("load %s: %w", manifest.FileName, err)), nil
		}
		if m == nil {
			return toolError(fmt.Errorf("no %s in %s: run qakit_init first", manifest.FileName, dir)), nil
		}
		fixes := doctor.FixRepoIssues(dir, m)
		return toolJSON(map[string]any{"dir": dir, "fixes": fixes}), nil

	case "qakit_list":
		var args struct {
			Verbose bool `json:"verbose"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		if args.Verbose {
			res, err := engine.ListVerbose()
			if err != nil {
				return toolError(err), nil
			}
			return toolJSON(res), nil
		}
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
		res, err := engine.Status(engine.StatusOptions{Dir: args.Dir, QakitVersion: s.version, OverlayApprover: denyRemoteFetch})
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
		res, err := engine.Diff(engine.DiffOptions{Dir: args.Dir, OverlayApprover: denyRemoteFetch})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_report":
		var args struct {
			Dir        string   `json:"dir"`
			Last       *int     `json:"last"`
			Compare    int      `json:"compare"`
			JUnitPaths []string `json:"junitPaths"`
			Pyramid    bool     `json:"pyramid"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		last := 0
		if args.Last != nil {
			if *args.Last < 1 || *args.Last > 500 {
				return toolError(fmt.Errorf("last must be between 1 and 500, got %d", *args.Last)), nil
			}
			last = *args.Last
		}
		if args.Compare < 0 {
			return toolError(fmt.Errorf("compare must be >= 0, got %d", args.Compare)), nil
		}
		res, rerr := engine.Report(engine.ReportOptions{Dir: args.Dir, Last: last, Compare: args.Compare, JUnitPaths: args.JUnitPaths, Pyramid: args.Pyramid})
		if rerr != nil {
			return toolError(rerr), nil
		}
		return toolJSON(res), nil

	case "qakit_trace":
		var args struct {
			Dir    string `json:"dir"`
			Plans  string `json:"plans"`
			Strict bool   `json:"strict"`
			Since  string `json:"since"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, terr := engine.Trace(engine.TraceOptions{Dir: args.Dir, PlansDir: args.Plans, Strict: args.Strict, Since: args.Since})
		if terr != nil {
			return toolError(terr), nil
		}
		return toolJSON(res), nil

	case "qakit_audit":
		var args struct {
			Dir        string   `json:"dir"`
			Exclude    []string `json:"exclude"`
			NoBaseline bool     `json:"no_baseline"`
			Since      string   `json:"since"`
			Ratchet    bool     `json:"ratchet"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Audit(engine.AuditOptions{Dir: args.Dir, Exclude: args.Exclude, IgnoreBaseline: args.NoBaseline, Since: args.Since, Ratchet: args.Ratchet})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_explain":
		var args struct {
			Rule string `json:"rule"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		if strings.TrimSpace(args.Rule) == "" {
			return toolJSON(map[string]any{"rules": engine.ExplainAllAuditRules()}), nil
		}
		res, err := engine.Explain(args.Rule)
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_radar":
		var args struct {
			Dir            string `json:"dir"`
			Presets        bool   `json:"presets"`
			Only           string `json:"only"`
			Notes          bool   `json:"notes"`
			Security       bool   `json:"security"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		dir := strings.TrimSpace(args.Dir)
		if dir == "" {
			dir = "."
		}
		usePresets := args.Presets
		if !usePresets && toolradar.HasPresetsDir(dir) {
			_, pkgErr := os.Stat(filepath.Join(dir, "package.json"))
			_, pyErr := os.Stat(filepath.Join(dir, "pyproject.toml"))
			if pkgErr != nil && pyErr != nil {
				usePresets = true
			}
		}
		var (
			targets []toolradar.Target
			err     error
		)
		if usePresets {
			targets, err = toolradar.DiscoverTargets(dir)
		} else {
			targets, err = toolradar.DiscoverProjectTargets(dir)
		}
		if err != nil {
			return toolError(err), nil
		}
		targets = toolradar.FilterTargets(targets, args.Only)
		if len(targets) == 0 {
			return toolError(fmt.Errorf("no tracked QA tools or manifests found in %s", dir)), nil
		}
		timeout := 15 * time.Second
		if args.TimeoutSeconds > 0 {
			timeout = time.Duration(args.TimeoutSeconds) * time.Second
		}
		token := os.Getenv("GITHUB_TOKEN")
		if token == "" {
			token = os.Getenv("GH_TOKEN")
		}
		client := newMCPRadarClient(timeout, token, args.Notes)
		client.CheckSecurity = args.Security
		rctx, cancel := context.WithTimeout(ctx, timeout*4)
		defer cancel()
		rep := client.CheckAll(rctx, targets)
		rep.SchemaDrifts = toolradar.DetectBiomeSchemaDrifts(dir, usePresets)
		rep.Summary.SchemaDrifts = len(rep.SchemaDrifts)
		rep.RuntimeDrifts = toolradar.DetectRuntimeMinVersionDrifts(dir, usePresets, doctor.MinVersions())
		rep.Summary.RuntimeDrifts = len(rep.RuntimeDrifts)
		return toolJSON(rep), nil

	case "qakit_overlay_status":
		var args struct {
			Dir string `json:"dir"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		// MCP stays 100% offline: Check is always false and denyRemoteFetch is enforced.
		res, err := engine.OverlayStatus(engine.OverlayStatusOptions{
			Dir:             args.Dir,
			Check:           false,
			OverlayApprover: denyRemoteFetch,
		})
		if errors.Is(err, engine.ErrNoOverlayConfigured) {
			// A repository without a team overlay is a normal state, not a
			// failure: report it as data so agents do not treat it as broken.
			dir := strings.TrimSpace(args.Dir)
			if dir == "" {
				dir = "."
			}
			return toolJSON(map[string]any{"dir": dir, "configured": false}), nil
		}
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(struct {
			engine.OverlayStatusResult
			Configured bool `json:"configured"`
		}{res, true}), nil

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
			// Detect defaults to true: on a fresh repository without an explicit
			// preset, stack detection SUGGESTS a preset in the result's
			// detection field (never installs it implicitly; pass preset to
			// install the suggested one).
			Detect *bool `json:"detect"`
			// Git defaults to false, unlike the CLI: an agent never creates a
			// repository or a commit in the user's directory unless the call
			// asks for it explicitly.
			Git *bool `json:"git"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		detect := args.Detect == nil || *args.Detect
		// Empty preset/adapters inherit from an existing .qakit.json (or default
		// to ai-overlay/all for a fresh repository) inside engine.Init.
		res, err := engine.Init(engine.InitOptions{
			Dir:             args.Dir,
			Preset:          args.Preset,
			Overlay:         args.Overlay,
			Modules:         args.Modules,
			Adapters:        args.Adapters,
			DryRun:          args.DryRun,
			Force:           args.Force,
			GoModule:        args.GoModule,
			QakitVersion:    s.version,
			DetectPreset:    detect,
			OverlayApprover: denyRemoteFetch,
			GitInit:         args.Git != nil && *args.Git,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_verify":
		var args struct {
			Dir      string   `json:"dir"`
			FailFast bool     `json:"fail_fast"`
			Gates    []string `json:"gates"`
			Tags     []string `json:"tags"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		// qakit_verify is the one long tool: it streams notifications/progress
		// when the client asked for them and stops (killing the gate process
		// tree) on notifications/cancelled.
		res, err := engine.Verify(engine.VerifyOptions{
			Dir:      args.Dir,
			Gates:    args.Gates,
			Tags:     args.Tags,
			FailFast: args.FailFast,
			Context:  ctx,
			Hooks:    verifyHooks(newProgressReporter(ctx, sess, proto.progressToken)),
			// Custom gates are arbitrary commands: over MCP they must be
			// committed, so editing .qakit.json is not a shell bypass.
			RequireCommittedGates: true,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_check":
		var args struct {
			Dir        string   `json:"dir"`
			SkipDoctor bool     `json:"skip_doctor"`
			SkipStatus bool     `json:"skip_status"`
			SkipAudit  bool     `json:"skip_audit"`
			SkipVerify bool     `json:"skip_verify"`
			FailFast   bool     `json:"fail_fast"`
			Ratchet    bool     `json:"ratchet"`
			Since      string   `json:"since"`
			Tags       []string `json:"tags"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.Check(engine.CheckOptions{
			Dir:                   args.Dir,
			QakitVersion:          s.version,
			SkipDoctor:            args.SkipDoctor,
			SkipStatus:            args.SkipStatus,
			SkipAudit:             args.SkipAudit,
			SkipVerify:            args.SkipVerify,
			FailFast:              args.FailFast,
			Ratchet:               args.Ratchet,
			Since:                 args.Since,
			Tags:                  args.Tags,
			OverlayApprover:       denyRemoteFetch,
			RequireCommittedGates: true,
			Context:               ctx,
			VerifyHooks:           verifyHooks(newProgressReporter(ctx, sess, proto.progressToken)),
		})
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
			Dir:             args.Dir,
			DryRun:          args.DryRun,
			Force:           args.Force,
			QakitVersion:    s.version,
			OverlayApprover: denyRemoteFetch,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_mutation":
		var args struct {
			Dir       string  `json:"dir"`
			Threshold float64 `json:"threshold"`
			Command   string  `json:"command"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		res, err := engine.MutationRun(engine.MutationOptions{
			Dir:       args.Dir,
			Threshold: args.Threshold,
			Command:   args.Command,
			Context:   ctx,
		})
		if err != nil {
			return toolError(err), nil
		}
		return toolJSON(res), nil

	case "qakit_gen":
		var args struct {
			Dir    string `json:"dir"`
			Kind   string `json:"kind"`
			Path   string `json:"path"`
			Name   string `json:"name"`
			Seed   int64  `json:"seed"`
			Count  int    `json:"count"`
			Force  bool   `json:"force"`
			DryRun bool   `json:"dry_run"`
		}
		if err := unmarshalOptionalArgs(params.Arguments, &args); err != nil {
			return CallToolResult{}, err
		}
		if strings.TrimSpace(args.Kind) == "" {
			args.Kind = "test"
		}
		// The engine keeps the path inside the repository and refuses to
		// overwrite without force, so an agent cannot write outside dir or
		// clobber existing files through this tool.
		res, err := engine.Gen(engine.GenOptions{
			Dir:    args.Dir,
			Kind:   args.Kind,
			Path:   args.Path,
			Name:   args.Name,
			Seed:   args.Seed,
			Count:  args.Count,
			Force:  args.Force,
			DryRun: args.DryRun,
		})
		if err != nil {
			return toolError(err), nil
		}
		// Same contract as the CLI (exit 3): an existing target without
		// force is an error, not a silent no-op.
		if res.Action == engine.ActionSkipExists {
			return toolError(fmt.Errorf("gen: %s already exists — not overwritten (pass force=true to replace it)", res.Path)), nil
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
			Dir:             args.Dir,
			Modules:         args.Modules,
			DryRun:          args.DryRun,
			Force:           args.Force,
			QakitVersion:    s.version,
			OverlayApprover: denyRemoteFetch,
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
			Dir:             args.Dir,
			Modules:         args.Modules,
			DryRun:          args.DryRun,
			Force:           args.Force,
			QakitVersion:    s.version,
			OverlayApprover: denyRemoteFetch,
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

// loadManifestForDir loads .qakit.json from dir, returning nil when absent.
func loadManifestForDir(dir string) (*manifest.Manifest, error) {
	if dir == "" {
		dir = "."
	}
	m, err := manifest.Load(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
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
