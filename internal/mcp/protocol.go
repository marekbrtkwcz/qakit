package mcp

import "encoding/json"

const (
	JSONRPCVersion = "2.0"

	// ProtocolVersion is the newest MCP revision qakit speaks. A request that
	// carries it in _meta is answered statelessly: no initialize handshake, and
	// every result carries resultType plus caching hints.
	ProtocolVersion = "2026-07-28"
	// LegacyProtocolVersion is used for clients that still open the connection
	// with the initialize handshake and send no per-request _meta version.
	LegacyProtocolVersion = "2025-03-26"

	ErrCodeParseError     = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternalError  = -32603
	// ErrCodeResourceNotFound is the MCP error code for unknown resource URIs.
	ErrCodeResourceNotFound = -32002
	// ErrCodeMissingClientCapability is the MCP error code reserved for
	// requests requiring a specific client capability (e.g. sampling) that the
	// client did not advertise. Missing _meta.clientCapabilities itself returns
	// ErrCodeInvalidParams (-32602).
	ErrCodeMissingClientCapability = -32021
	// ErrCodeUnsupportedProtocolVersion is emitted for an unknown revision; its
	// data carries the versions this server does support.
	ErrCodeUnsupportedProtocolVersion = -32022

	// _meta keys defined by the MCP protocol (string keys carry a namespaced
	// prefix so extensions cannot collide with them).
	metaKeyProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaKeyClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaKeyClientInfo         = "io.modelcontextprotocol/clientInfo"
	metaKeyServerInfo         = "io.modelcontextprotocol/serverInfo"
	metaKeyProgressToken      = "progressToken"

	// listTTLMs is the caching freshness hint attached to catalog results.
	listTTLMs = 300000
)

// SupportedProtocolVersions lists every revision this server answers, newest
// first. server/discover advertises it and version mismatches quote it.
var SupportedProtocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"}

// isSupportedProtocolVersion reports whether v is a revision this server speaks.
func isSupportedProtocolVersion(v string) bool {
	for _, supported := range SupportedProtocolVersions {
		if supported == v {
			return true
		}
	}
	return false
}

// Request is an incoming JSON-RPC 2.0 request or notification.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is an outgoing JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// Notification is an outgoing JSON-RPC 2.0 notification (no id, no response).
type Notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// RPCError represents a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	// Data carries machine-readable details (e.g. supported protocol versions).
	Data any `json:"data,omitempty"`
}

// RequestMeta is the _meta bag of a request. Every field is optional so both
// protocol eras parse: stateless revisions send the version and client
// capabilities on each request, legacy clients send nothing.
type RequestMeta struct {
	ProtocolVersion    string          `json:"io.modelcontextprotocol/protocolVersion,omitempty"`
	ClientCapabilities json.RawMessage `json:"io.modelcontextprotocol/clientCapabilities,omitempty"`
	ClientInfo         json.RawMessage `json:"io.modelcontextprotocol/clientInfo,omitempty"`
	ProgressToken      json.RawMessage `json:"progressToken,omitempty"`
}

// InitializeResult is returned in response to the MCP "initialize" handshake.
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
}

// ServerCapabilities declares supported MCP primitives.
type ServerCapabilities struct {
	Tools     map[string]any `json:"tools"`
	Resources map[string]any `json:"resources"`
	Prompts   map[string]any `json:"prompts"`
}

// ServerInfo identifies the MCP server name and version.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// DiscoverResult answers server/discover: the revisions, capabilities and
// identity a client needs before its first tool call.
type DiscoverResult struct {
	ResultType        string             `json:"resultType"`
	SupportedVersions []string           `json:"supportedVersions"`
	Capabilities      ServerCapabilities `json:"capabilities"`
	Instructions      string             `json:"instructions,omitempty"`
	TTLMs             int                `json:"ttlMs"`
	CacheScope        string             `json:"cacheScope"`
	Meta              map[string]any     `json:"_meta,omitempty"`
}

// ProgressParams is the params object of a notifications/progress message.
type ProgressParams struct {
	ProgressToken json.RawMessage `json:"progressToken"`
	Progress      float64         `json:"progress"`
	Total         *float64        `json:"total,omitempty"`
	Message       string          `json:"message,omitempty"`
}

// ToolAnnotations provides MCP 2025-03-26 behavioral hints so clients can
// distinguish read-only tools from disk-mutating or destructive ones.
type ToolAnnotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool `json:"openWorldHint,omitempty"`
}

// Tool describes an MCP tool and its JSON Schema input contract.
type Tool struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema map[string]any   `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

// TextContent represents a single text content block in tool/prompt responses.
type TextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallToolResult is returned by tools/call. ResultType and Meta are only set
// for stateless (2026-07-28+) requests; legacy clients get the bare result.
type CallToolResult struct {
	Content    []TextContent  `json:"content"`
	IsError    bool           `json:"isError,omitempty"`
	ResultType string         `json:"resultType,omitempty"`
	Meta       map[string]any `json:"_meta,omitempty"`
}

// Resource describes an embedded qakit resource readable via resources/read.
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// ResourceContent holds the body of a resource returned by resources/read.
type ResourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text"`
}

// PromptArgument describes an optional or required argument for a prompt template.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// Prompt describes a reusable QA role prompt exposed via prompts/list.
type Prompt struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// PromptMessage is a single role/content message returned by prompts/get.
type PromptMessage struct {
	Role    string      `json:"role"`
	Content TextContent `json:"content"`
}

// GetPromptResult is returned by prompts/get.
type GetPromptResult struct {
	Description string          `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}
