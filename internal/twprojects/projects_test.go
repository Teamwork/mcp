package twprojects_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/mcp/internal/testutil"
	"github.com/teamwork/mcp/internal/twprojects"
)

func TestProjectCreate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusCreated, []byte(`{"id":"123"}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectCreate.String(), map[string]any{
		"name":        "Example",
		"description": "This is an example project.",
		"start_at":    "20230101",
		"end_at":      "20231231",
		"company_id":  float64(123),
		"owner_id":    float64(456),
		"tag_ids":     []float64{1, 2, 3},
	})
}

func TestProjectUpdate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectUpdate.String(), map[string]any{
		"id":          float64(123),
		"name":        "Example",
		"description": "This is an example project.",
		"start_at":    "20230101",
		"end_at":      "20231231",
		"company_id":  float64(123),
		"owner_id":    float64(456),
		"tag_ids":     []float64{1, 2, 3},
		"status":      "archived",
	})
}

func TestProjectTimelogRequiresTaskReachesTheWire(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		status    int
		arguments map[string]any
		want      any
		absent    bool
	}{{
		name:      "create not named",
		method:    twprojects.MethodProjectCreate.String(),
		status:    http.StatusCreated,
		arguments: map[string]any{"name": "Example"},
		want:      false,
	}, {
		name:      "create set",
		method:    twprojects.MethodProjectCreate.String(),
		status:    http.StatusCreated,
		arguments: map[string]any{"name": "Example", "timelog_requires_task": true},
		want:      true,
	}, {
		name:      "update not named",
		method:    twprojects.MethodProjectUpdate.String(),
		status:    http.StatusOK,
		arguments: map[string]any{"id": float64(123), "name": "Example"},
		absent:    true,
	}, {
		name:      "update set",
		method:    twprojects.MethodProjectUpdate.String(),
		status:    http.StatusOK,
		arguments: map[string]any{"id": float64(123), "timelog_requires_task": true},
		want:      true,
	}, {
		name:      "update cleared",
		method:    twprojects.MethodProjectUpdate.String(),
		status:    http.StatusOK,
		arguments: map[string]any{"id": float64(123), "timelog_requires_task": false},
		want:      false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, body := mcpServerMockWithRequestBody(t, tt.status, []byte(`{"id":"123"}`))
			testutil.ExecuteToolRequest(t, mcpServer, tt.method, tt.arguments)

			var payload struct {
				Project map[string]any `json:"project"`
			}
			if err := json.Unmarshal(*body, &payload); err != nil {
				t.Fatalf("failed to decode request body: %s", err)
			}
			got, ok := payload.Project["timelogRequiresTask"]
			switch {
			case tt.absent && ok:
				t.Errorf("expected timelogRequiresTask to be absent from the request body, got %v", got)
			case !tt.absent && !ok:
				t.Errorf("expected timelogRequiresTask in the request body, got %v", payload.Project)
			case !tt.absent && got != tt.want:
				t.Errorf("expected timelogRequiresTask to be %v, got %v", tt.want, got)
			}
		})
	}
}

func TestProjectDelete(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectDelete.String(), map[string]any{
		"id": float64(123),
	})
}

func TestProjectClone(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{"projectId":123}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectClone.String(), map[string]any{
		"id":                   float64(123),
		"name":                 "Cloned Project",
		"description":          "This is a cloned project.",
		"company_id":           float64(123),
		"new_from_template":    true,
		"to_template":          false,
		"template_date_target": "start",
		"target_date":          "20240101",
		"days_offset":          float64(7),
	})
}

func TestProjectGet(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectGet.String(), map[string]any{
		"id": float64(123),
	})
}

func TestProjectList(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectList.String(), map[string]any{
		"search_term":    "test",
		"tag_ids":        []float64{1, 2, 3},
		"match_all_tags": true,
		"page":           float64(1),
		"page_size":      float64(10),
	})
}

// TestProjectUpdateClearDatesReachesTheWire pins that clear_dates sends both
// dates blank: the endpoint keeps a date whose key is missing and refuses to
// remove one date alone.
func TestProjectUpdateClearDatesReachesTheWire(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]any
		want      map[string]any
	}{{
		name:      "omitted keeps both",
		arguments: map[string]any{},
		want:      map[string]any{},
	}, {
		name:      "clear",
		arguments: map[string]any{"clear_dates": true},
		want:      map[string]any{"start-date": "", "end-date": ""},
	}, {
		name:      "false is not a clear",
		arguments: map[string]any{"clear_dates": false},
		want:      map[string]any{},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, tool := range []struct {
				method string
				wrap   func(map[string]any) map[string]any
			}{{
				method: twprojects.MethodProjectUpdate.String(),
				wrap:   func(item map[string]any) map[string]any { return item },
			}, {
				method: twprojects.MethodProjectUpdateBatch.String(),
				wrap: func(item map[string]any) map[string]any {
					return map[string]any{"projects": []any{item}}
				},
			}} {
				item := map[string]any{"id": float64(12345), "name": "Example"}
				maps.Copy(item, tt.arguments)

				mcpServer, requestBody := testutil.ProjectsMCPServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
				testutil.ExecuteToolRequest(t, mcpServer, tool.method, tool.wrap(item))

				var payload struct {
					Project map[string]any `json:"project"`
				}
				if err := json.Unmarshal(*requestBody, &payload); err != nil {
					t.Fatalf("%s: failed to decode request body %q: %v", tool.method, *requestBody, err)
				}
				for _, key := range []string{"start-date", "end-date"} {
					want, wantOK := tt.want[key]
					got, gotOK := payload.Project[key]
					if gotOK != wantOK || got != want {
						t.Errorf("%s: %s is %v (present %t), want %v (present %t); body %q",
							tool.method, key, got, gotOK, want, wantOK, *requestBody)
					}
				}
			}
		})
	}
}

func TestProjectUpdateClearDatesRejectsADate(t *testing.T) {
	for _, key := range []string{"start_at", "end_at"} {
		mcpServer, requestBody := testutil.ProjectsMCPServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodProjectUpdate.String(), map[string]any{
			"id":          float64(12345),
			key:           "20261112",
			"clear_dates": true,
		}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
			t.Helper()
			if toolResult, ok := result.(*mcp.CallToolResult); !ok || !toolResult.IsError {
				t.Fatalf("expected an error result with %s, got %#v", key, result)
			}
		}))
		if len(*requestBody) > 0 {
			t.Errorf("sent a request with %s: %s", key, *requestBody)
		}
	}
}
