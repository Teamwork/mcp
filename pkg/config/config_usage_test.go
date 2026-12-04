package config

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teamwork/mcp/v2/pkg/request"
	"github.com/teamwork/mcp/v2/pkg/twctx"
	"github.com/teamwork/mcp/v2/pkg/usage"
)

type usageRecorderStub struct{ calls []usage.Call }

func (r *usageRecorderStub) Record(_ context.Context, call usage.Call) {
	r.calls = append(r.calls, call)
}

func usageTestContext(userAgent string) context.Context {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("User-Agent", userAgent)
	info := request.NewInfo(r)
	info.SetAuth(12345, "https://test.teamwork.com", 777)
	info.SetClient("client", "anthropic")
	return request.WithInfo(context.Background(), info)
}

func usageTestMiddleware(result mcp.Result, err error) (mcp.MethodHandler, *usageRecorderStub) {
	recorder := &usageRecorderStub{}
	var resources Resources
	resources.usageRecorder = recorder
	resources.Info.Usage.InternalClients = []string{"example-assistant"}
	handler := usageMiddleware(resources)(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return result, err
	})
	return handler, recorder
}

func toolCallRequest(name string) mcp.Request {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name}}
}

func TestUsageMiddlewareRecordsToolCalls(t *testing.T) {
	t.Run("external", func(t *testing.T) {
		handler, recorder := usageTestMiddleware(&mcp.CallToolResult{IsError: true}, nil)
		if _, err := handler(usageTestContext("claude-user"), "tools/call", toolCallRequest("twprojects-get_task")); err != nil {
			t.Fatal(err)
		}
		want := usage.Call{
			InstallationID: 12345,
			UserID:         777,
			Tool:           "twprojects-get_task",
			IsError:        true,
			Source:         usage.SourceExternal,
			ClientVendor:   "anthropic",
		}
		if len(recorder.calls) != 1 || recorder.calls[0] != want {
			t.Errorf("got %+v, want %+v", recorder.calls, want)
		}
	})

	t.Run("internal", func(t *testing.T) {
		handler, recorder := usageTestMiddleware(&mcp.CallToolResult{}, nil)
		ctx := usageTestContext("example-assistant/chat ai-sdk/5.0")
		if _, err := handler(ctx, "tools/call", toolCallRequest("twprojects-get_task")); err != nil {
			t.Fatal(err)
		}
		got := recorder.calls[0]
		if got.Source != usage.SourceInternal || got.Feature != "chat" || got.ClientVendor != "" {
			t.Errorf("got %+v", got)
		}
	})
}

func TestUsageMiddlewareSkips(t *testing.T) {
	tests := []struct {
		name   string
		ctx    context.Context
		method string
		req    mcp.Request
		err    error
	}{
		{"other methods", usageTestContext(""), "tools/list", &mcp.ListToolsRequest{Params: &mcp.ListToolsParams{}}, nil},
		{"protocol errors", usageTestContext(""), "tools/call", toolCallRequest("unknown"), errors.New("unknown tool")},
		{
			"restricted installations",
			twctx.WithRestrictedData(usageTestContext(""), true),
			"tools/call", toolCallRequest("twprojects-get_task"), nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, recorder := usageTestMiddleware(&mcp.CallToolResult{}, tt.err)
			_, _ = handler(tt.ctx, tt.method, tt.req)
			if len(recorder.calls) != 0 {
				t.Errorf("recorded %+v", recorder.calls)
			}
		})
	}
}
