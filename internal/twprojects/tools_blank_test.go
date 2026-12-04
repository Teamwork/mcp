package twprojects_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/mcp/v2/internal/testutil"
	"github.com/teamwork/mcp/v2/internal/twprojects"
	"github.com/teamwork/mcp/v2/pkg/toolsets"
)

// TestUpdateToolsRejectBlankDates pins that a blank date on an update tool is
// an error, not "not provided". Treated as omitted, it reported success for a
// change that never reached the API.
func TestUpdateToolsRejectBlankDates(t *testing.T) {
	tests := []struct {
		method toolsets.Method
		param  string
		valid  string
	}{
		{twprojects.MethodMilestoneUpdate, "due_date", "20261112"},
		{twprojects.MethodTaskUpdate, "start_date", "2026-11-12"},
		{twprojects.MethodTaskUpdate, "due_date", "2026-11-12"},
		{twprojects.MethodProjectUpdate, "start_at", "20261112"},
		{twprojects.MethodProjectUpdate, "end_at", "20261112"},
		{twprojects.MethodTimelogUpdate, "date", "2026-11-12"},
		{twprojects.MethodTimelogUpdate, "time", "09:00:00"},
		{twprojects.MethodAllocationUpdate, "start_date", "2026-11-12"},
		{twprojects.MethodAllocationUpdate, "end_date", "2026-11-12"},
	}
	for _, tt := range tests {
		t.Run(tt.method.String()+"/"+tt.param, func(t *testing.T) {
			// Control: a real value is sent, so the blank case below cannot pass
			// just because the tool never sends anything.
			mcpServer, urls := testutil.ProjectsMCPServerMockWithRequestURLs(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, tt.method.String(), map[string]any{
				"id":     float64(123),
				tt.param: tt.valid,
			})
			if len(*urls) == 0 {
				t.Fatalf("%s sent no request for a valid %s", tt.method, tt.param)
			}

			mcpServer, urls = testutil.ProjectsMCPServerMockWithRequestURLs(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, tt.method.String(), map[string]any{
				"id":     float64(123),
				tt.param: "",
			}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
				t.Helper()
				toolResult, ok := result.(*mcp.CallToolResult)
				if !ok {
					t.Fatalf("unexpected result type: %T", result)
				}
				if !toolResult.IsError {
					t.Fatalf("%s accepted a blank %s", tt.method, tt.param)
				}
				text, ok := toolResult.Content[0].(*mcp.TextContent)
				if !ok {
					t.Fatalf("unexpected content type: %T", toolResult.Content[0])
				}
				if !strings.Contains(text.Text, tt.param) {
					t.Errorf("error does not name %s: %q", tt.param, text.Text)
				}
			}))
			if len(*urls) > 0 {
				t.Errorf("%s sent a request for a blank %s: %v", tt.method, tt.param, *urls)
			}
		})
	}
}
