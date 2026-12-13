package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONRPCValidationAndResourceNotFoundCode(t *testing.T) {
	srv := NewServer("1.2.0")

	t.Run("null and missing method return -32600", func(t *testing.T) {
		in := strings.NewReader("null\n{\"jsonrpc\":\"2.0\"}\n")
		var out bytes.Buffer
		if err := srv.Serve(in, &out); err != nil {
			t.Fatalf("Serve: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 error responses, got %d: %s", len(lines), out.String())
		}
		for _, line := range lines {
			var resp Response
			if err := json.Unmarshal([]byte(line), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if resp.Error == nil || resp.Error.Code != ErrCodeInvalidRequest {
				t.Fatalf("expected -32600, got %+v", resp.Error)
			}
		}
	})

	t.Run("batch with invalid item returns per-item -32600", func(t *testing.T) {
		in := strings.NewReader("[1, {\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"ping\"}]\n")
		var out bytes.Buffer
		if err := srv.Serve(in, &out); err != nil {
			t.Fatalf("Serve: %v", err)
		}
		var batch []Response
		if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &batch); err != nil {
			t.Fatalf("unmarshal batch: %v (raw=%s)", err, out.String())
		}
		if len(batch) != 2 || batch[0].Error == nil || batch[0].Error.Code != ErrCodeInvalidRequest || batch[1].Error != nil {
			t.Fatalf("unexpected batch response: %+v", batch)
		}
	})

	t.Run("unknown resource returns -32002", func(t *testing.T) {
		in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"qakit://skills/does-not-exist\"}}\n")
		var out bytes.Buffer
		if err := srv.Serve(in, &out); err != nil {
			t.Fatalf("Serve: %v", err)
		}
		var resp Response
		if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Error == nil || resp.Error.Code != ErrCodeResourceNotFound {
			t.Fatalf("expected -32002, got %+v", resp.Error)
		}
	})
}
