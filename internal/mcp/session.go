package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// session holds the state of one stdio connection: the negotiated legacy
// protocol version, the serialized writer (handlers run concurrently, so frames
// must never interleave on stdout) and the registry of in-flight requests that
// notifications/cancelled targets. A slow tool call therefore never blocks
// tools/list or a cancellation.
type session struct {
	srv *Server
	enc *json.Encoder

	writeMu  sync.Mutex
	writeErr error

	mu       sync.Mutex
	version  string
	inflight map[string]*inflightRequest
	wg       sync.WaitGroup
}

// inflightRequest tracks one running request so a cancellation notification can
// stop it and suppress the response the spec forbids after a cancellation.
type inflightRequest struct {
	cancel func()

	mu        sync.Mutex
	cancelled bool
}

func (r *inflightRequest) markCancelled() {
	r.mu.Lock()
	r.cancelled = true
	r.mu.Unlock()
}

func (r *inflightRequest) isCancelled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cancelled
}

func newSession(srv *Server) *session {
	return &session{
		srv:      srv,
		version:  LegacyProtocolVersion,
		inflight: map[string]*inflightRequest{},
	}
}

// serve reads newline-delimited JSON-RPC messages until EOF. Requests are
// dispatched concurrently; notifications are handled inline.
func (sess *session) serve(in io.Reader, out io.Writer) error {
	sess.enc = json.NewEncoder(out)

	const maxLineSize = 4 * 1024 * 1024
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineSize)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		sess.dispatchLine(line)
	}
	scanErr := scanner.Err()
	if scanErr != nil && errors.Is(scanErr, bufio.ErrTooLong) {
		// A single JSON-RPC frame exceeded the buffer: report it clearly so
		// the client knows the message was too large, not malformed.
		_ = sess.write(Response{
			JSONRPC: JSONRPCVersion,
			ID:      json.RawMessage("null"),
			Error: &RPCError{
				Code:    ErrCodeParseError,
				Message: fmt.Sprintf("JSON-RPC message exceeds the %d-byte line limit; the session cannot continue", maxLineSize),
			},
		})
	}

	// STDIN closed: finish the requests already accepted (their responses still
	// matter — a client may have piped its whole session in) and only then
	// return. A client that wants to abandon a running gate sends
	// notifications/cancelled before closing the stream.
	sess.wg.Wait()
	if err := sess.writeError(); err != nil {
		return err
	}
	return scanErr
}

func (sess *session) dispatchLine(line string) {
	// Legacy JSON-RPC batching (2025-03-26): an array line is answered with a
	// single array response, or nothing when it holds only notifications.
	// Later revisions dropped batching, so this path stays serial.
	if strings.HasPrefix(line, "[") {
		sess.dispatchBatch(line)
		return
	}

	if !strings.HasPrefix(line, "{") {
		// Valid JSON primitives (null, numbers, booleans, strings) are not
		// JSON-RPC request objects -> Invalid Request (-32600); invalid JSON
		// is Parse Error (-32700).
		var anyVal any
		if err := json.Unmarshal([]byte(line), &anyVal); err != nil {
			_ = sess.write(parseErrorResponse())
			return
		}
		_ = sess.write(errResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid request: expected JSON object"))
		return
	}

	var req Request
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		_ = sess.write(parseErrorResponse())
		return
	}
	sess.dispatch(req)
}

func (sess *session) dispatchBatch(line string) {
	var rawBatch []json.RawMessage
	if err := json.Unmarshal([]byte(line), &rawBatch); err != nil {
		_ = sess.write(parseErrorResponse())
		return
	}
	// JSON-RPC 2.0: an empty batch array is an Invalid Request.
	if len(rawBatch) == 0 {
		_ = sess.write(errResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid request: empty JSON-RPC batch"))
		return
	}
	var responses []Response
	for _, raw := range rawBatch {
		trimmed := strings.TrimSpace(string(raw))
		if !strings.HasPrefix(trimmed, "{") {
			responses = append(responses, errResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid request: expected JSON object"))
			continue
		}
		var req Request
		if err := json.Unmarshal(raw, &req); err != nil {
			responses = append(responses, errResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid request: malformed JSON-RPC object"))
			continue
		}
		if strings.TrimSpace(req.Method) == "" {
			id := req.ID
			if len(id) == 0 {
				id = json.RawMessage("null")
			}
			responses = append(responses, errResponse(id, ErrCodeInvalidRequest, "invalid request: missing method"))
			continue
		}
		if isNotification(req) {
			sess.handleNotification(req)
			continue
		}
		responses = append(responses, sess.handleRequest(context.Background(), req))
	}
	if len(responses) == 0 {
		return
	}
	// JSON-RPC 2.0: the response to a batch must be an array, even when the
	// batch held a single request.
	_ = sess.write(responses)
}

// dispatch answers the initialize handshake inline (so the negotiated version is
// stored before the next line is read) and runs every other request in its own
// goroutine.
func (sess *session) dispatch(req Request) {
	if strings.TrimSpace(req.Method) == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		_ = sess.write(errResponse(id, ErrCodeInvalidRequest, "invalid request: missing method"))
		return
	}
	if isNotification(req) {
		sess.handleNotification(req)
		return
	}

	if req.Method == "initialize" {
		_ = sess.write(sess.handleRequest(context.Background(), req))
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	entry := sess.claim(req.ID, cancel)
	sess.wg.Add(1)
	go func() {
		defer sess.wg.Done()
		defer sess.release(req.ID, entry)
		defer cancel()

		resp := sess.handleRequest(ctx, req)
		if entry.isCancelled() {
			// MCP: the receiver of notifications/cancelled must not send a
			// response for the cancelled request (nor any later frame for it).
			return
		}
		_ = sess.write(resp)
	}()
}

func isNotification(req Request) bool {
	return len(req.ID) == 0 || string(req.ID) == "null"
}

func (sess *session) write(value any) error {
	sess.writeMu.Lock()
	defer sess.writeMu.Unlock()
	if sess.writeErr != nil {
		return sess.writeErr
	}
	if err := sess.enc.Encode(value); err != nil {
		sess.writeErr = err
		return err
	}
	return nil
}

func (sess *session) writeError() error {
	sess.writeMu.Lock()
	defer sess.writeMu.Unlock()
	return sess.writeErr
}

// notify writes a JSON-RPC notification (progress, logging). Notifications are
// best effort: a broken pipe must not kill the handler.
func (sess *session) notify(method string, params any) {
	_ = sess.write(Notification{JSONRPC: JSONRPCVersion, Method: method, Params: params})
}

func (sess *session) negotiatedVersion() string {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.version
}

func (sess *session) setNegotiatedVersion(v string) {
	sess.mu.Lock()
	sess.version = v
	sess.mu.Unlock()
}

// claim registers a running request under every key its id can be written with,
// so a client that sent id 7 can cancel it with "7" (and the other way round).
func (sess *session) claim(id json.RawMessage, cancel func()) *inflightRequest {
	entry := &inflightRequest{cancel: cancel}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	for _, key := range idKeys(id) {
		sess.inflight[key] = entry
	}
	return entry
}

func (sess *session) release(id json.RawMessage, entry *inflightRequest) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	for _, key := range idKeys(id) {
		if sess.inflight[key] == entry {
			delete(sess.inflight, key)
		}
	}
}

// cancelRequest stops the request with the given id if it is still running and
// reports whether anything was cancelled.
func (sess *session) cancelRequest(id json.RawMessage) bool {
	sess.mu.Lock()
	var entry *inflightRequest
	for _, key := range idKeys(id) {
		if found, ok := sess.inflight[key]; ok {
			entry = found
			break
		}
	}
	sess.mu.Unlock()
	if entry == nil {
		// Unknown, already finished or uncancellable ids are ignored, as the
		// spec allows.
		return false
	}
	entry.markCancelled()
	entry.cancel()
	return true
}

// idKeys returns the lookup keys for a JSON-RPC id: its literal form plus its
// value form (so 7 and "7" match the same request).
func idKeys(id json.RawMessage) []string {
	raw := strings.TrimSpace(string(id))
	if raw == "" || raw == "null" {
		return nil
	}
	keys := []string{"raw:" + raw}
	if strings.HasPrefix(raw, `"`) {
		var s string
		if err := json.Unmarshal([]byte(raw), &s); err == nil {
			return append(keys, "val:"+s)
		}
		return keys
	}
	return append(keys, "val:"+raw)
}

func (sess *session) handleNotification(req Request) {
	switch req.Method {
	case "notifications/cancelled":
		var params struct {
			RequestID json.RawMessage `json:"requestId"`
			Reason    string          `json:"reason"`
		}
		if len(req.Params) > 0 {
			// Lenient: extra _meta keys are legal here.
			if err := json.Unmarshal(req.Params, &params); err != nil {
				return
			}
		}
		sess.cancelRequest(params.RequestID)
	default:
		// notifications/initialized (legacy), notifications/roots/list_changed
		// (removed) and unknown notifications are silently ignored: JSON-RPC
		// notifications never get a response.
	}
}

// protoContext is the protocol era resolved for one request.
type protoContext struct {
	version   string
	stateless bool
	// progressToken is the client's token for notifications/progress, empty when
	// the client did not ask for progress.
	progressToken json.RawMessage
}

// resolveProto reads _meta from a request's params and decides which protocol
// era answers it: a known modern version switches to the stateless envelope, and
// a request without a version stays on the legacy handshake path.
func (sess *session) resolveProto(params json.RawMessage) (protoContext, *RPCError) {
	meta := extractMeta(params)
	if meta.ProtocolVersion == "" {
		return protoContext{version: sess.negotiatedVersion(), progressToken: meta.ProgressToken}, nil
	}
	if !isSupportedProtocolVersion(meta.ProtocolVersion) {
		return protoContext{}, &RPCError{
			Code:    ErrCodeUnsupportedProtocolVersion,
			Message: "Unsupported protocol version",
			Data: map[string]any{
				"supported": SupportedProtocolVersions,
				"requested": meta.ProtocolVersion,
			},
		}
	}
	proto := protoContext{
		version:       meta.ProtocolVersion,
		stateless:     meta.ProtocolVersion == ProtocolVersion,
		progressToken: meta.ProgressToken,
	}
	if proto.stateless && len(meta.ClientCapabilities) == 0 {
		return protoContext{}, &RPCError{
			Code:    ErrCodeInvalidParams,
			Message: fmt.Sprintf("missing required _meta field %s (stateless requests carry their capabilities)", metaKeyClientCapabilities),
		}
	}
	return proto, nil
}

// extractMeta pulls the _meta object out of a params bag. Unknown _meta keys are
// ignored on purpose: extensions define their own.
func extractMeta(params json.RawMessage) RequestMeta {
	if len(params) == 0 {
		return RequestMeta{}
	}
	var envelope struct {
		Meta RequestMeta `json:"_meta"`
	}
	if err := json.Unmarshal(params, &envelope); err != nil {
		return RequestMeta{}
	}
	return envelope.Meta
}

// resultMeta carries the server identity the spec asks servers to repeat in
// every stateless result.
func (srv *Server) resultMeta() map[string]any {
	return map[string]any{metaKeyServerInfo: ServerInfo{Name: "qakit", Version: srv.version}}
}

// completePayload adds the mandatory resultType (and server identity) to a
// stateless result. Legacy responses are returned untouched.
func (srv *Server) completePayload(proto protoContext, payload map[string]any) map[string]any {
	if !proto.stateless {
		return payload
	}
	payload["resultType"] = "complete"
	payload["_meta"] = srv.resultMeta()
	return payload
}

// cacheablePayload adds resultType plus the caching hints (ttlMs, cacheScope)
// required on catalog and resource results.
func (srv *Server) cacheablePayload(proto protoContext, payload map[string]any) map[string]any {
	payload = srv.completePayload(proto, payload)
	if proto.stateless {
		payload["ttlMs"] = listTTLMs
		payload["cacheScope"] = "public"
	}
	return payload
}

// discoverResult answers server/discover: which revisions, capabilities and
// identity this server offers.
func (srv *Server) discoverResult() DiscoverResult {
	return DiscoverResult{
		ResultType:        "complete",
		SupportedVersions: SupportedProtocolVersions,
		Capabilities:      srv.capabilities(),
		Instructions: "QA overlay toolkit. qakit_init/sync/status/diff manage the overlay; " +
			"qakit_verify runs the preset's quality gates twice and streams notifications/progress " +
			"(honors notifications/cancelled). Read qakit://skills/* for the QA rules.",
		TTLMs:      listTTLMs,
		CacheScope: "public",
		Meta:       srv.resultMeta(),
	}
}

func (srv *Server) capabilities() ServerCapabilities {
	return ServerCapabilities{
		Tools:     map[string]any{},
		Resources: map[string]any{},
		Prompts:   map[string]any{},
	}
}
