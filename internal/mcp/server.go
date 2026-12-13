package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/marekbrtkwcz/qakit/assets"
)

// Server implements a newline-delimited JSON-RPC 2.0 MCP server over stdio. It
// speaks both protocol eras: the stateless 2026-07-28 revision (_meta carries
// the version, server/discover advertises capabilities, every result carries
// resultType) and the legacy initialize handshake of 2025-03-26 and later.
type Server struct {
	version string

	catalogOnce    sync.Once
	resources      []embeddedResource
	resourcesByURI map[string]embeddedResource
	agents         []assets.Agent
	agentsByName   map[string]assets.Agent
	catalogErr     error
}

// NewServer creates a new qakit MCP server reporting the given version.
func NewServer(version string) *Server {
	if version == "" {
		version = "dev"
	}
	return &Server{version: version}
}

// Serve reads newline-delimited JSON-RPC requests from in and writes responses to out until EOF.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	return newSession(s).serve(in, out)
}

func parseErrorResponse() Response {
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      json.RawMessage("null"),
		Error:   &RPCError{Code: ErrCodeParseError, Message: "parse JSON: invalid JSON-RPC message"},
	}
}

func (sess *session) handleRequest(ctx context.Context, req Request) Response {
	if req.JSONRPC != "" && req.JSONRPC != JSONRPCVersion {
		return errResponse(req.ID, ErrCodeInvalidRequest, fmt.Sprintf("invalid request: unsupported jsonrpc version %q", req.JSONRPC))
	}
	if strings.TrimSpace(req.Method) == "" {
		return errResponse(req.ID, ErrCodeInvalidRequest, "invalid request: missing method")
	}
	srv := sess.srv
	if req.Method == "server/discover" {
		return okResponse(req.ID, srv.discoverResult())
	}
	if req.Method == "initialize" {
		return sess.initialize(req)
	}

	proto, rpcErr := sess.resolveProto(req.Params)
	if rpcErr != nil {
		return Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: rpcErr}
	}

	switch req.Method {

	case "ping":
		if proto.stateless {
			// Removed from the protocol in 2026-07-28; server/discover replaced it.
			return errResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("method not found: ping (removed in %s; use server/discover)", ProtocolVersion))
		}
		return okResponse(req.ID, map[string]any{})

	case "tools/list":
		return okResponse(req.ID, srv.cacheablePayload(proto, map[string]any{"tools": srv.listTools()}))

	case "tools/call":
		res, rpcErr := sess.callTool(ctx, proto, req.Params)
		if rpcErr != nil {
			return Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: rpcErr}
		}
		if proto.stateless {
			res.ResultType = "complete"
			res.Meta = srv.resultMeta()
		}
		return okResponse(req.ID, res)

	case "resources/list":
		resources, err := srv.listResources()
		if err != nil {
			return errResponse(req.ID, ErrCodeInternalError, err.Error())
		}
		return okResponse(req.ID, srv.cacheablePayload(proto, map[string]any{"resources": resources}))

	case "resources/templates/list":
		// qakit exposes only concrete resources; an empty list (instead of
		// "method not found") keeps clients that always probe templates quiet.
		return okResponse(req.ID, srv.cacheablePayload(proto, map[string]any{"resourceTemplates": []any{}}))

	case "resources/read":
		contents, rpcErr := srv.readResource(req.Params)
		if rpcErr != nil {
			return Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: rpcErr}
		}
		return okResponse(req.ID, srv.cacheablePayload(proto, map[string]any{"contents": contents}))

	case "prompts/list":
		prompts, err := srv.listPrompts()
		if err != nil {
			return errResponse(req.ID, ErrCodeInternalError, err.Error())
		}
		return okResponse(req.ID, srv.cacheablePayload(proto, map[string]any{"prompts": prompts}))

	case "prompts/get":
		res, rpcErr := srv.getPrompt(req.Params)
		if rpcErr != nil {
			return Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: rpcErr}
		}
		payload := map[string]any{"messages": res.Messages}
		if res.Description != "" {
			payload["description"] = res.Description
		}
		return okResponse(req.ID, srv.completePayload(proto, payload))

	default:
		return errResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("method not found: %s", req.Method))
	}
}

// initialize answers the legacy handshake. The version is echoed when this server
// speaks it; otherwise the client is told the legacy revision it can use. Modern
// clients skip this method entirely and send the version in _meta instead.
func (sess *session) initialize(req Request) Response {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return Response{JSONRPC: JSONRPCVersion, ID: req.ID, Error: &RPCError{
				Code:    ErrCodeInvalidParams,
				Message: fmt.Sprintf("invalid initialize params: %v (supported protocol versions: %s)", err, strings.Join(SupportedProtocolVersions, ", ")),
			}}
		}
	}
	negotiated := LegacyProtocolVersion
	if requested := params.ProtocolVersion; isSupportedProtocolVersion(requested) {
		negotiated = requested
	}
	sess.setNegotiatedVersion(negotiated)

	return okResponse(req.ID, InitializeResult{
		ProtocolVersion: negotiated,
		Capabilities:    sess.srv.capabilities(),
		ServerInfo: ServerInfo{
			Name:    "qakit",
			Version: sess.srv.version,
		},
	})
}

func okResponse(id json.RawMessage, result any) Response {
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Result:  result,
	}
}

func errResponse(id json.RawMessage, code int, msg string) Response {
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error:   &RPCError{Code: code, Message: msg},
	}
}
