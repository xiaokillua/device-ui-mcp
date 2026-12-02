package link

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

func TestLostToolReply(t *testing.T) {
	for _, name := range []string{"click_element", "set_element_text", "click", "set_text", "open_app", "scroll", "find_element", "snapshot"} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
			server.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				calls.Add(1)
				return &mcp.CallToolResult{}, nil
			})
			handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
				var rpc struct{ Method string }
				if json.Unmarshal(body, &rpc) == nil && rpc.Method == "tools/call" {
					handler.ServeHTTP(httptest.NewRecorder(), r)
					panic(http.ErrAbortHandler) // Drop the connection after delivery, before the HTTP reply.
				}
				handler.ServeHTTP(w, r)
			}))
			defer host.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, err := callRemote(ctx, host.URL, host.Client(), name, map[string]any{})
			wantUnknown := name != "find_element" && name != "snapshot"
			if err == nil || errors.Is(err, ui.Unknown) != wantUnknown || calls.Load() != 1 {
				t.Fatalf("calls=%d, err=%v, want exactly one delivery and unknown=%t", calls.Load(), err, wantUnknown)
			}
		})
	}
}
