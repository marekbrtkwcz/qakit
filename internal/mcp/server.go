package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/marekbrtkwcz/qakit/assets"
)

// Server implements a newline-delimited JSON-RPC 2.0 MCP server over stdio.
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
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// MCP 2025-03-26 requires JSON-RPC batching: a line holding an array of
		// requests/notifications must be answered with a single batch response
		// (or none at all when it contains only notifications).
		if strings.HasPrefix(line, "[") {
			var batch []Request
			if err := json.Unmarshal([]byte(line), &batch); err != nil {
				if encErr := enc.Encode(parseErrorResponse()); encErr != nil {
					return encErr
				}
				continue
			}
			var responses []Response
			for _, req := range batch {
				if len(req.ID) == 0 || string(req.ID) == "null" {
					continue
				}
				responses = append(responses, s.handleRequest(req))
			}
			if len(responses) == 0 {
				continue
			}
			if len(responses) == 1 {
				if err := enc.Encode(responses[0]); err != nil {
					return err
				}
				continue
			}
			if err := enc.Encode(responses); err != nil {
				return err
			}
			continue
		}

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			if encErr := enc.Encode(parseErrorResponse()); encErr != nil {
				return encErr
			}
			continue
		}

		// JSON-RPC 2.0 notifications (such as MCP's notifications/initialized and other
		// notifications/* events) have no "id" and must NOT produce a response.
		// They are intentionally ignored here; do not send an error or ack frame.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := s.handleRequest(req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}

	return scanner.Err()
}

func parseErrorResponse() Response {
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      json.RawMessage("null"),
		Error:   &RPCError{Code: ErrCodeParseError, Message: "parse JSON: invalid JSON-RPC message"},
	}
}

func (s *Server) handleRequest(req Request) Response {
	switch req.Method {
	case "initialize":
		return okResponse(req.ID, InitializeResult{
			ProtocolVersion: ProtocolVersion,
			Capabilities: ServerCapabilities{
				Tools:     map[string]any{},
				Resources: map[string]any{},
				Prompts:   map[string]any{},
			},
			ServerInfo: ServerInfo{
				Name:    "qakit",
				Version: s.version,
			},
		})

	case "ping":
		return okResponse(req.ID, map[string]any{})

	case "tools/list":
		return okResponse(req.ID, map[string]any{"tools": s.listTools()})

	case "tools/call":
		res, rpcErr := s.callTool(req.Params)
		if rpcErr != nil {
			return errResponse(req.ID, rpcErr.Code, rpcErr.Message)
		}
		return okResponse(req.ID, res)

	case "resources/list":
		resources, err := s.listResources()
		if err != nil {
			return errResponse(req.ID, ErrCodeInternalError, err.Error())
		}
		return okResponse(req.ID, map[string]any{"resources": resources})

	case "resources/read":
		contents, rpcErr := s.readResource(req.Params)
		if rpcErr != nil {
			return errResponse(req.ID, rpcErr.Code, rpcErr.Message)
		}
		return okResponse(req.ID, map[string]any{"contents": contents})

	case "prompts/list":
		prompts, err := s.listPrompts()
		if err != nil {
			return errResponse(req.ID, ErrCodeInternalError, err.Error())
		}
		return okResponse(req.ID, map[string]any{"prompts": prompts})

	case "prompts/get":
		res, rpcErr := s.getPrompt(req.Params)
		if rpcErr != nil {
			return errResponse(req.ID, rpcErr.Code, rpcErr.Message)
		}
		return okResponse(req.ID, res)

	default:
		return errResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("method not found: %s", req.Method))
	}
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
