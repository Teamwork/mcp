package twprojects_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/mcp/internal/testutil"
	"github.com/teamwork/mcp/internal/twprojects"
	pkgtestutil "github.com/teamwork/mcp/pkg/testutil"
	twapi "github.com/teamwork/twapi-go-sdk"
)

func TestTaskCreate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusCreated, []byte(`{"task":{"id":123}}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskCreate.String(), map[string]any{
		"name":              "Example",
		"tasklist_id":       float64(123),
		"description":       "This is an example task.",
		"priority":          "high",
		"progress":          float64(50),
		"start_date":        "2023-10-01",
		"due_date":          "2023-10-15",
		"estimated_minutes": float64(120),
		"parent_task_id":    float64(456),
		"assignees": map[string]any{
			"user_ids":     []float64{1, 2, 3},
			"team_ids":     []float64{4, 5},
			"company_ids":  []float64{6, 7},
			"job_role_ids": []float64{8, 9},
		},
		"tag_ids": []float64{1, 2, 3},
		"predecessors": []map[string]any{
			{
				"task_id": float64(456),
				"type":    "start",
			},
			{
				"task_id": float64(789),
				"type":    "complete",
			},
		},
	})
}

func TestTaskUpdate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":                float64(123),
		"name":              "Example",
		"tasklist_id":       float64(123),
		"description":       "This is an example task.",
		"priority":          "high",
		"progress":          float64(50),
		"start_date":        "2023-10-01",
		"due_date":          "2023-10-15",
		"estimated_minutes": float64(120),
		"parent_task_id":    float64(456),
		"assignees": map[string]any{
			"user_ids":     []float64{1, 2, 3},
			"team_ids":     []float64{4, 5},
			"company_ids":  []float64{6, 7},
			"job_role_ids": []float64{8, 9},
		},
		"tag_ids": []float64{1, 2, 3},
		"predecessors": []map[string]any{
			{
				"task_id": float64(456),
				"type":    "start",
			},
			{
				"task_id": float64(789),
				"type":    "complete",
			},
		},
	})
}

func TestTaskUpdateClearAssignees(t *testing.T) {
	mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":              float64(123),
		"clear_assignees": true,
	})

	var payload struct {
		Task struct {
			Assignees struct {
				UserIDs    []int64 `json:"userIds"`
				CompanyIDs []int64 `json:"companyIds"`
				TeamIDs    []int64 `json:"teamIds"`
				JobRoleIDs []int64 `json:"jobRoleIds"`
			} `json:"assignees"`
		} `json:"task"`
	}
	if err := json.Unmarshal(*requestBody, &payload); err != nil {
		t.Fatalf("failed to decode request body %q: %v", string(*requestBody), err)
	}

	assignees := payload.Task.Assignees
	// Empty (non-null) arrays are what the API expects to unassign a task; a
	// null value would leave the dimension unchanged.
	if assignees.UserIDs == nil || assignees.CompanyIDs == nil ||
		assignees.TeamIDs == nil || assignees.JobRoleIDs == nil {
		t.Fatalf("expected empty (non-null) assignee arrays, got body %q", string(*requestBody))
	}
	if len(assignees.UserIDs) != 0 || len(assignees.CompanyIDs) != 0 ||
		len(assignees.TeamIDs) != 0 || len(assignees.JobRoleIDs) != 0 {
		t.Errorf("expected all assignee arrays to be empty, got %+v", assignees)
	}
}

func TestTaskUpdateAssignJobRoles(t *testing.T) {
	mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id": float64(123),
		"assignees": map[string]any{
			"job_role_ids": []float64{8, 9},
		},
	})

	var payload struct {
		Task struct {
			Assignees struct {
				JobRoleIDs []int64 `json:"jobRoleIds"`
			} `json:"assignees"`
		} `json:"task"`
	}
	if err := json.Unmarshal(*requestBody, &payload); err != nil {
		t.Fatalf("failed to decode request body %q: %v", string(*requestBody), err)
	}
	if got := payload.Task.Assignees.JobRoleIDs; len(got) != 2 || got[0] != 8 || got[1] != 9 {
		t.Errorf("expected jobRoleIds [8 9], got %v (body %q)", got, string(*requestBody))
	}
}

func TestTaskUpdateClearAssigneesConflictsWithAssignees(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":              float64(123),
		"clear_assignees": true,
		"assignees": map[string]any{
			"user_ids": []float64{1, 2, 3},
		},
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		toolResult, ok := result.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("unexpected result type: %T", result)
		}
		if !toolResult.IsError {
			t.Errorf("expected an error when combining clear_assignees with a non-empty assignees value")
		}
	}))
}

func TestTaskUpdateClearParentTask(t *testing.T) {
	mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":                float64(123),
		"clear_parent_task": true,
	})

	var payload struct {
		Task struct {
			ParentTaskID *int64 `json:"parentTaskId"`
		} `json:"task"`
	}
	if err := json.Unmarshal(*requestBody, &payload); err != nil {
		t.Fatalf("failed to decode request body %q: %v", string(*requestBody), err)
	}

	// Zero is the sentinel the v3 API accepts to detach a subtask. Omitting the
	// field entirely leaves the parent link intact, which is the silent no-op
	// this parameter exists to avoid.
	if payload.Task.ParentTaskID == nil {
		t.Fatalf("expected parentTaskId to reach the wire, got body %q", string(*requestBody))
	}
	if *payload.Task.ParentTaskID != 0 {
		t.Errorf("expected parentTaskId 0, got %d (body %q)", *payload.Task.ParentTaskID, string(*requestBody))
	}
}

func TestTaskUpdateClearParentTaskConflictsWithParentTaskID(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":                float64(123),
		"clear_parent_task": true,
		"parent_task_id":    float64(456),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		toolResult, ok := result.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("unexpected result type: %T", result)
		}
		if !toolResult.IsError {
			t.Errorf("expected an error when combining clear_parent_task with parent_task_id")
		}
	}))
}

// TestTaskUpdateNullParentTaskIDIsNotAClear pins the meaning of an explicit
// null. Every optional parameter advertises null so OpenAI strict-mode clients,
// which must send every property, can fill the unset ones (see commit be42c41).
// Treating null as "detach from parent" would silently promote a subtask to
// top-level on any unrelated update those clients make.
func TestTaskUpdateNullParentTaskIDIsNotAClear(t *testing.T) {
	mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":             float64(123),
		"parent_task_id": nil,
		"name":           "renamed",
	})

	var payload struct {
		Task map[string]any `json:"task"`
	}
	if err := json.Unmarshal(*requestBody, &payload); err != nil {
		t.Fatalf("failed to decode request body %q: %v", string(*requestBody), err)
	}
	if _, ok := payload.Task["parentTaskId"]; ok {
		t.Errorf("expected parentTaskId to be omitted for a null value, got body %q", string(*requestBody))
	}
}

func requestsOfMethod(recorded []testutil.ProjectsRecordedRequest, method string) []testutil.ProjectsRecordedRequest {
	var matched []testutil.ProjectsRecordedRequest
	for _, entry := range recorded {
		if entry.Method == method {
			matched = append(matched, entry)
		}
	}
	return matched
}

func TestTaskMoveUpdatesEachTaskOnce(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, []testutil.ProjectsMockRoute{
		{Method: http.MethodGet, Match: "/tasks/2.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":2,"tasklist":{"id":10}}}`)},
		{Method: http.MethodGet, Match: "/tasks/5.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":5,"tasklist":{"id":10}}}`)},
	}, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{2, 5},
		"tasklist_id": float64(20),
	})

	// v3 carries the subtree and drops an invalidated parent itself, so each
	// unrelated task costs exactly one write.
	writes := requestsOfMethod(*recorded, http.MethodPut)
	if len(writes) != 2 {
		t.Fatalf("expected 2 writes, got %d", len(writes))
	}
	for i, entry := range writes {
		if entry.Method != http.MethodPut {
			t.Errorf("request %d: expected PUT, got %s", i, entry.Method)
		}
		var payload struct {
			Task struct {
				TasklistID   *int64 `json:"tasklistId"`
				ParentTaskID *int64 `json:"parentTaskId"`
			} `json:"task"`
		}
		if err := json.Unmarshal(entry.Body, &payload); err != nil {
			t.Fatalf("request %d: failed to decode body %q: %v", i, string(entry.Body), err)
		}
		if payload.Task.TasklistID == nil || *payload.Task.TasklistID != 20 {
			t.Errorf("request %d: expected tasklistId 20, got %v", i, payload.Task.TasklistID)
		}
		// Sending a parent would make the API validate it instead of dropping the
		// inherited one, which is what re-introduces "parent task is in another
		// list".
		if payload.Task.ParentTaskID != nil {
			t.Errorf("request %d: expected no parentTaskId, got %d", i, *payload.Task.ParentTaskID)
		}
	}

	for i, want := range []string{"/projects/api/v3/tasks/2.json", "/projects/api/v3/tasks/5.json"} {
		if got := writes[i].URL.Path; got != want {
			t.Errorf("request %d: expected path %s, got %s", i, want, got)
		}
	}
}

// TestTaskMoveReadsNothingForASingleTask keeps the common case at one request:
// with one task named, nothing can be an ancestor of anything else.
func TestTaskMoveReadsNothingForASingleTask(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, nil, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{2},
		"tasklist_id": float64(20),
	})

	if len(*recorded) != 1 {
		t.Fatalf("expected a single request, got %d", len(*recorded))
	}
	if (*recorded)[0].Method != http.MethodPut {
		t.Errorf("expected the only request to be the write, got %s", (*recorded)[0].Method)
	}
}

// TestTaskMoveSkipsDescendantListedFirst is the ordering hazard. The API detaches
// a task whose parent stays behind, so moving task 3 before its parent task 2
// would flatten the subtree instead of letting task 2 carry it.
func TestTaskMoveSkipsDescendantListedFirst(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, []testutil.ProjectsMockRoute{
		{Method: http.MethodGet, Match: "/tasks/2.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":2,"tasklist":{"id":10}}}`)},
		{Method: http.MethodGet, Match: "/tasks/3.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":3,"tasklist":{"id":10},"parentTask":{"id":2}}}`)},
	}, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{3, 2},
		"tasklist_id": float64(20),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		testutil.CheckMessage(t, result)
		text := result.(*mcp.CallToolResult).Content[0].(*mcp.TextContent).Text
		if want := "Carried by another requested task: 3."; !strings.Contains(text, want) {
			t.Errorf("expected %q in the report, got %q", want, text)
		}
	}))

	writes := requestsOfMethod(*recorded, http.MethodPut)
	if len(writes) != 1 {
		t.Fatalf("expected only the ancestor to be written, got %d writes", len(writes))
	}
	if want := "/projects/api/v3/tasks/2.json"; writes[0].URL.Path != want {
		t.Errorf("expected the write to target %s, got %s", want, writes[0].URL.Path)
	}
}

// TestTaskMoveCarriedTaskFailsWithItsCarrier pins the report when the task that
// would carry others fails: they stayed behind, so reporting them as carried
// would tell the caller they moved. Task 4 is carried through task 3, which is
// itself carried by the failing task 2.
func TestTaskMoveCarriedTaskFailsWithItsCarrier(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, []testutil.ProjectsMockRoute{
		{Method: http.MethodGet, Match: "/tasks/2.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":2,"tasklist":{"id":10}}}`)},
		{Method: http.MethodGet, Match: "/tasks/3.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":3,"tasklist":{"id":10},"parentTask":{"id":2}}}`)},
		{Method: http.MethodGet, Match: "/tasks/4.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":4,"tasklist":{"id":10},"parentTask":{"id":3}}}`)},
		{Method: http.MethodPut, Match: "/tasks/2.json", Status: http.StatusUnprocessableEntity,
			Body: []byte(`{}`)},
	}, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{4, 3, 2},
		"tasklist_id": float64(20),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		toolResult, ok := result.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("unexpected result type: %T", result)
		}
		if !toolResult.IsError {
			t.Errorf("expected an error result")
		}
		text := toolResult.Content[0].(*mcp.TextContent).Text
		if strings.Contains(text, "Carried by") {
			t.Errorf("expected no carried tasks in the report, got %q", text)
		}
		for _, want := range []string{
			"Failed: task 3: not moved, because task 2 failed.",
			"Failed: task 4: not moved, because task 2 failed.",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("expected %q in the report, got %q", want, text)
			}
		}
	}))

	if writes := requestsOfMethod(*recorded, http.MethodPut); len(writes) != 1 {
		t.Errorf("expected only the carrier to be written, got %d writes", len(writes))
	}
}

// TestTaskMoveMovesChildOfTaskAlreadyInDestination guards the other half: a
// requested ancestor that is not moving carries nothing, so the child still has
// to move itself.
func TestTaskMoveMovesChildOfTaskAlreadyInDestination(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, []testutil.ProjectsMockRoute{
		{Method: http.MethodGet, Match: "/tasks/2.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":2,"tasklist":{"id":20}}}`)},
		{Method: http.MethodGet, Match: "/tasks/3.json", Status: http.StatusOK,
			Body: []byte(`{"task":{"id":3,"tasklist":{"id":10},"parentTask":{"id":2}}}`)},
	}, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{2, 3},
		"tasklist_id": float64(20),
	})

	writes := requestsOfMethod(*recorded, http.MethodPut)
	if len(writes) != 2 {
		t.Fatalf("expected both tasks to be written, got %d writes", len(writes))
	}
}

// TestTaskMoveRejectsOversizedList keeps the fan-out bounded: each task costs a
// read and a write, in sequence.
func TestTaskMoveRejectsOversizedList(t *testing.T) {
	ids := make([]float64, 51)
	for i := range ids {
		ids[i] = float64(i + 1)
	}
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    ids,
		"tasklist_id": float64(20),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		toolResult, ok := result.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("unexpected result type: %T", result)
		}
		if !toolResult.IsError {
			t.Errorf("expected an error when task_ids exceeds the cap")
		}
	}))
}

func TestTaskMoveDeduplicatesTaskIDs(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, nil, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{2, 2, 2},
		"tasklist_id": float64(20),
	})

	if len(*recorded) != 1 {
		t.Fatalf("expected a repeated ID to be written once, got %d requests", len(*recorded))
	}
}

func TestTaskMoveRequiresTaskIDs(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskMove.String(), map[string]any{
		"task_ids":    []float64{},
		"tasklist_id": float64(20),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		toolResult, ok := result.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("unexpected result type: %T", result)
		}
		if !toolResult.IsError {
			t.Errorf("expected an error when task_ids is empty")
		}
	}))
}

func TestTaskDelete(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskDelete.String(), map[string]any{
		"id": float64(123),
	})
}

func TestTaskComplete(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskComplete.String(), map[string]any{
		"id": float64(123),
	})
}

func TestTaskUncompleteReachesTheWire(t *testing.T) {
	mcpServer, requestURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUncomplete.String(), map[string]any{
		"id": float64(123),
	})
	if requestURL.Path != "/tasks/123/uncomplete.json" {
		t.Errorf("expected path /tasks/123/uncomplete.json, got %q", requestURL.Path)
	}
}

func TestTaskGet(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(), map[string]any{
		"id": float64(123),
	})
}

func TestTaskList(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), map[string]any{
		"search_term":         "test",
		"tag_ids":             []float64{1, 2, 3},
		"match_all_tags":      true,
		"assignee_user_ids":   []float64{4, 5, 6},
		"created_after":       "2023-10-01T00:00:00Z",
		"created_before":      "2023-10-31T23:59:59Z",
		"created_by_user_ids": []float64{7, 8, 9},
		"updated_after":       "2023-10-01T00:00:00Z",
		"updated_before":      "2023-10-31T23:59:59Z",
		"completed_after":     "2023-10-01T00:00:00Z",
		"completed_before":    "2023-10-31T23:59:59Z",
		"due_after":           "2023-10-01",
		"due_before":          "2023-10-31",
		"show_completed":      true,
		"only_unassigned":     true,
		"only_unplanned":      true,
		"page":                float64(1),
		"page_size":           float64(10),
	})
}

func TestTaskListByTasklist(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), map[string]any{
		"tasklist_id":         float64(123),
		"search_term":         "test",
		"tag_ids":             []float64{1, 2, 3},
		"match_all_tags":      true,
		"assignee_user_ids":   []float64{4, 5, 6},
		"created_after":       "2023-10-01T00:00:00Z",
		"created_before":      "2023-10-31T23:59:59Z",
		"created_by_user_ids": []float64{7, 8, 9},
		"updated_after":       "2023-10-01T00:00:00Z",
		"updated_before":      "2023-10-31T23:59:59Z",
		"completed_after":     "2023-10-01T00:00:00Z",
		"completed_before":    "2023-10-31T23:59:59Z",
		"due_after":           "2023-10-01",
		"due_before":          "2023-10-31",
		"show_completed":      true,
		"only_unassigned":     true,
		"only_unplanned":      true,
		"page":                float64(1),
		"page_size":           float64(10),
	})
}

func TestTaskListByProject(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), map[string]any{
		"project_id":          float64(123),
		"search_term":         "test",
		"assignee_user_ids":   []float64{4, 5, 6},
		"tag_ids":             []float64{1, 2, 3},
		"match_all_tags":      true,
		"created_after":       "2023-10-01T00:00:00Z",
		"created_before":      "2023-10-31T23:59:59Z",
		"created_by_user_ids": []float64{7, 8, 9},
		"updated_after":       "2023-10-01T00:00:00Z",
		"updated_before":      "2023-10-31T23:59:59Z",
		"completed_after":     "2023-10-01T00:00:00Z",
		"completed_before":    "2023-10-31T23:59:59Z",
		"due_after":           "2023-10-01",
		"due_before":          "2023-10-31",
		"show_completed":      true,
		"only_unassigned":     true,
		"only_unplanned":      true,
		"page":                float64(1),
		"page_size":           float64(10),
	})
}

// TestTaskGetCarriesCompletedWork pins the pair of filters that decide whether a
// get answers with the task's completed subtasks and predecessors. The
// related-task filter reports active ones only, so a parent whose subtasks are
// all done came back with an empty subTaskIds — indistinguishable from a task
// that never had any, and with no parameter the caller could pass to tell them
// apart. includeCompletedPredecessors widens the whole related-task response
// despite its name, and cannot drop the row: the endpoint addresses the task by
// ID.
//
// Asserted on the query string, because the mock replies with the same canned
// body whether the filters are sent or not.
func TestTaskGetCarriesCompletedWork(t *testing.T) {
	mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(), map[string]any{
		"id": float64(777),
	})

	for name, want := range map[string]string{
		"includeRelatedTasks":          "true",
		"includeCompletedPredecessors": "true",
	} {
		if got := lastURL.Query().Get(name); got != want {
			t.Errorf("expected %s=%s but got %q (raw query: %s)", name, want, got, lastURL.RawQuery)
		}
	}
}

// TestTaskGetHidesDeletedTasks pins hideDeleted on both branches of the get.
// The endpoint serves a deleted task with 200 by default, so without the
// parameter the tool hands one back as an ordinary task and nothing in the
// response says it is gone. The sparse branch rebuilds the filters from
// scratch, which is where the flag is easiest to drop.
//
// Asserted on the query string, because the mock replies with the same canned
// body whether the parameter is sent or not.
func TestTaskGetHidesDeletedTasks(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"full":   {"id": float64(777)},
		"sparse": {"id": float64(777), "fields": []any{"name"}},
	} {
		t.Run(name, func(t *testing.T) {
			mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(), args)

			if got := lastURL.Query().Get("hideDeleted"); got != "true" {
				t.Errorf("expected hideDeleted=true but got %q (raw query: %s)", got, lastURL.RawQuery)
			}
		})
	}
}

// TestTaskSparseFieldsSubTaskIDsCarryRelatedTasks covers subTaskIds the way
// TestSparseFieldsPredecessorsCarryRelatedTasks covers predecessors: the API
// leaves it empty unless the request also asks for related tasks, and empty
// reads as "this task has no subtasks". Completed subtasks need the second flag
// on top, since the related-task filter reports active ones only.
func TestTaskSparseFieldsSubTaskIDsCarryRelatedTasks(t *testing.T) {
	for _, testCase := range []struct {
		method string
		args   map[string]any
	}{
		{method: twprojects.MethodTaskList.String()},
		{method: twprojects.MethodTaskGet.String(), args: map[string]any{"id": float64(777)}},
	} {
		t.Run(testCase.method, func(t *testing.T) {
			mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, testCase.method,
				argsWithFields(testCase.args, "subTaskIds"))
			if got := lastURL.Query().Get("includeRelatedTasks"); got != "true" {
				t.Errorf("expected includeRelatedTasks=true alongside a subTaskIds selection but got %q "+
					"(raw query: %s)", got, lastURL.RawQuery)
			}

			// Control: the filter rides on the selection naming subTaskIds, not on
			// every selection, so an unrelated one must not carry it.
			mcpServer, lastURL = testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, testCase.method,
				argsWithFields(testCase.args, "name"))
			if got := lastURL.Query().Get("includeRelatedTasks"); got != "" {
				t.Errorf("expected no includeRelatedTasks without a subTaskIds selection but got %q", got)
			}
		})
	}
}

// TestTaskGetSparseFieldsSubTaskIDsCarryCompletedWork is the get-only half of
// the above: a selection naming subTaskIds must still reach completed subtasks,
// which the related-task filter alone leaves out.
func TestTaskGetSparseFieldsSubTaskIDsCarryCompletedWork(t *testing.T) {
	mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(),
		argsWithFields(map[string]any{"id": float64(777)}, "subTaskIds"))
	if got := lastURL.Query().Get("includeCompletedPredecessors"); got != "true" {
		t.Errorf("expected includeCompletedPredecessors=true alongside a subTaskIds selection but got %q "+
			"(raw query: %s)", got, lastURL.RawQuery)
	}

	// Control: a selection that needs no related tasks must not widen the get.
	mcpServer, lastURL = testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(),
		argsWithFields(map[string]any{"id": float64(777)}, "name"))
	if got := lastURL.Query().Get("includeCompletedPredecessors"); got != "" {
		t.Errorf("expected no includeCompletedPredecessors without a related-task selection but got %q", got)
	}
}

// TestTaskListShowCompletedReachesTheWire pins the flag a caller needs to find
// work that is already done. Scoped to a tasklist with a search term, a list
// that omits it answers zero rows for tasks that plainly exist, which is
// indistinguishable from no match.
//
// It governs the related-task lists a row carries too: a caller that asked to
// hide completed work would not expect completed IDs in `subTaskIds`. The SDK
// models that third filter as a plain bool, so "false" and "unset" both send
// nothing — only the true case reaches the wire.
func TestTaskListShowCompletedReachesTheWire(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		args     map[string]any
		expected map[string]string
	}{{
		name: "omitted keeps the API default",
		args: map[string]any{"tasklist_id": float64(777), "search_term": "design"},
		expected: map[string]string{
			"includeCompletedTasks":        "",
			"showCompletedLists":           "",
			"includeCompletedPredecessors": "",
		},
	}, {
		name: "true asks for completed work",
		args: map[string]any{
			"tasklist_id":    float64(777),
			"search_term":    "design",
			"show_completed": true,
		},
		expected: map[string]string{
			"includeCompletedTasks":        "true",
			"showCompletedLists":           "true",
			"includeCompletedPredecessors": "true",
		},
	}, {
		name: "false keeps it out",
		args: map[string]any{
			"tasklist_id":    float64(777),
			"search_term":    "design",
			"show_completed": false,
		},
		expected: map[string]string{
			"includeCompletedTasks":        "false",
			"showCompletedLists":           "false",
			"includeCompletedPredecessors": "",
		},
	}} {
		t.Run(testCase.name, func(t *testing.T) {
			mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), testCase.args)

			for name, want := range testCase.expected {
				if got := lastURL.Query().Get(name); got != want {
					t.Errorf("expected %s=%q but got %q (raw query: %s)", name, want, got, lastURL.RawQuery)
				}
			}
		})
	}
}

// A task row carries its project's ID only, so the verbose list sideloads the
// project's name and nothing else about it.
func TestTaskListSideloadsProjectNames(t *testing.T) {
	mcpServer, lastURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), map[string]any{})
	if got := lastURL.Query().Get("include"); !strings.Contains(got, "projects") {
		t.Errorf("expected include to carry projects, got %q", got)
	}
	if got := lastURL.Query().Get("fields[projects]"); got != "id,name" {
		t.Errorf("expected fields[projects]=id,name, got %q", got)
	}

	mcpServer, lastURL = testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskList.String(), map[string]any{
		"fields": []any{"name"},
	})
	if got := lastURL.Query().Get("include"); got != "" {
		t.Errorf("expected no sideload with a field selection, got %q", got)
	}
}

// The mocks answer the same body either way, so only the request shows whether
// the placement travelled.
func TestTaskCreateWorkflowPlacementReachesTheWire(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]any
		want      *struct{ WorkflowID, StageID int64 }
	}{{
		name: "placed in a stage",
		arguments: map[string]any{
			"name":        "Test Task",
			"tasklist_id": float64(777),
			"workflow_id": float64(123),
			"stage_id":    float64(456),
		},
		want: &struct{ WorkflowID, StageID int64 }{123, 456},
	}, {
		// Sending one on every create would change the payload for callers that
		// never mention a workflow.
		name: "omitted when not asked for",
		arguments: map[string]any{
			"name":        "Test Task",
			"tasklist_id": float64(777),
		},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusCreated,
				[]byte(`{"task":{"id":12345}}`))
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskCreate.String(), tt.arguments)

			var payload struct {
				Task      map[string]any `json:"task"`
				Workflows *struct {
					WorkflowID int64 `json:"workflowId"`
					StageID    int64 `json:"stageId"`
				} `json:"workflows"`
			}
			if err := json.Unmarshal(*requestBody, &payload); err != nil {
				t.Fatalf("failed to decode request body %q: %v", string(*requestBody), err)
			}

			// Read beside "task", never inside it.
			if _, ok := payload.Task["workflows"]; ok {
				t.Errorf("workflows must sit beside task, not inside it (body %q)", string(*requestBody))
			}

			switch {
			case tt.want == nil && payload.Workflows != nil:
				t.Errorf("expected no workflows block, got %+v (body %q)",
					*payload.Workflows, string(*requestBody))
			case tt.want != nil && payload.Workflows == nil:
				t.Fatalf("expected a workflows block (body %q)", string(*requestBody))
			case tt.want != nil:
				if payload.Workflows.WorkflowID != tt.want.WorkflowID {
					t.Errorf("expected workflowId %d, got %d", tt.want.WorkflowID, payload.Workflows.WorkflowID)
				}
				if payload.Workflows.StageID != tt.want.StageID {
					t.Errorf("expected stageId %d, got %d", tt.want.StageID, payload.Workflows.StageID)
				}
			}
		})
	}
}

// Either ID alone is dropped, and the 201 looks like success.
func TestTaskCreateWorkflowPlacementNeedsBothIDs(t *testing.T) {
	for _, arguments := range []map[string]any{
		{"name": "Test Task", "tasklist_id": float64(777), "stage_id": float64(456)},
		{"name": "Test Task", "tasklist_id": float64(777), "workflow_id": float64(123)},
	} {
		mcpServer := mcpServerMock(t, http.StatusCreated, []byte(`{"task":{"id":12345}}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskCreate.String(), arguments,
			testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
				toolResult, ok := result.(*mcp.CallToolResult)
				if !ok {
					t.Fatalf("unexpected result type: %T", result)
				}
				if !toolResult.IsError {
					t.Errorf("expected an error for %v, got success", arguments)
				}
			}),
		)
	}
}

// The mocks answer the same body whatever the flag, so read it off the request.
func TestTaskNotifyReachesTheWire(t *testing.T) {
	tests := []struct {
		name   string
		notify any
		want   bool
	}{
		{name: "omitted notifies", want: true},
		{name: "explicitly enabled", notify: true, want: true},
		{name: "disabled sends no email", notify: false, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, tool := range []struct {
				method    string
				status    int
				arguments map[string]any
			}{{
				method: twprojects.MethodTaskCreate.String(),
				status: http.StatusCreated,
				arguments: map[string]any{
					"name":        "Test Task",
					"tasklist_id": float64(777),
				},
			}, {
				method: twprojects.MethodTaskUpdate.String(),
				status: http.StatusOK,
				arguments: map[string]any{
					"id":   float64(12345),
					"name": "Test Task",
				},
			}} {
				method, arguments := tool.method, tool.arguments
				if tt.notify != nil {
					arguments["notify"] = tt.notify
				}

				mcpServer, requestBody := mcpServerMockWithRequestBody(t, tool.status,
					[]byte(`{"task":{"id":12345}}`))
				testutil.ExecuteToolRequest(t, mcpServer, method, arguments)

				var payload struct {
					Options struct {
						Notify bool `json:"notify"`
					} `json:"taskOptions"`
				}
				if err := json.Unmarshal(*requestBody, &payload); err != nil {
					t.Fatalf("%s: failed to decode request body %q: %v", method, string(*requestBody), err)
				}
				if payload.Options.Notify != tt.want {
					t.Errorf("%s: expected taskOptions.notify %t, got %t (body %q)",
						method, tt.want, payload.Options.Notify, string(*requestBody))
				}
			}
		})
	}
}

// TestTaskGetKeepsAttachments pins that the typed round-trip keeps the file relationships the
// response carries: the ID in them is what twprojects-download_file takes.
func TestTaskGetKeepsAttachments(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{"task":{"id":123,"attachments":[{"id":555,"type":"files"}]}}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskGet.String(), map[string]any{
		"id": float64(123),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		testutil.CheckMessage(t, result)
		text := result.(*mcp.CallToolResult).Content[0].(*mcp.TextContent).Text
		var payload struct {
			Entity struct {
				Files []struct {
					ID   int64  `json:"id"`
					Type string `json:"type"`
				} `json:"attachments"`
			} `json:"task"`
		}
		if err := json.Unmarshal([]byte(text), &payload); err != nil {
			t.Fatalf("failed to decode the response: %v", err)
		}
		if len(payload.Entity.Files) != 1 || payload.Entity.Files[0].ID != 555 || payload.Entity.Files[0].Type != "files" {
			t.Errorf("expected the file relationship to survive the round-trip, got %q", text)
		}
	}))
}

// statusSequenceMCPServer answers each request with the next status in order,
// repeating the last one, and counts the requests.
func statusSequenceMCPServer(t *testing.T, body []byte, statuses ...int) (*mcp.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	engine := twapi.NewEngine(testutil.ProjectsSessionMock{},
		twapi.WithMiddleware(func(twapi.HTTPClient) twapi.HTTPClient {
			return twapi.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
				n := int(calls.Add(1)) - 1
				return pkgtestutil.NewMockHTTPResponse(statuses[min(n, len(statuses)-1)], body), nil
			})
		}),
	)
	return pkgtestutil.MCPServer(t, twprojects.DefaultToolsetGroup(false, true, engine)), &calls
}

func TestTaskUpdateRetriesTransientServerError(t *testing.T) {
	mcpServer, calls := statusSequenceMCPServer(t, []byte(`{}`),
		http.StatusInternalServerError, http.StatusOK)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":   float64(123),
		"name": "Example",
	})
	if got := calls.Load(); got != 2 {
		t.Errorf("expected 2 attempts, got %d", got)
	}
}

func TestTaskUpdateDoesNotRetryClientError(t *testing.T) {
	mcpServer, calls := statusSequenceMCPServer(t, []byte(`{}`), http.StatusBadRequest, http.StatusOK)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":   float64(123),
		"name": "Example",
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		if toolResult, ok := result.(*mcp.CallToolResult); !ok || !toolResult.IsError {
			t.Errorf("expected an error result, got %#v", result)
		}
	}))
	if got := calls.Load(); got != 1 {
		t.Errorf("expected 1 attempt, got %d", got)
	}
}

// Attaching consumes the upload reference, so a committed first attempt would
// make the retry fail.
func TestTaskUpdateWithPendingFilesDoesNotRetry(t *testing.T) {
	mcpServer, calls := statusSequenceMCPServer(t, []byte(`{}`),
		http.StatusInternalServerError, http.StatusOK)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), map[string]any{
		"id":              float64(123),
		"attachment_refs": []any{"tf_A"},
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		if toolResult, ok := result.(*mcp.CallToolResult); !ok || !toolResult.IsError {
			t.Errorf("expected an error result, got %#v", result)
		}
	}))
	if got := calls.Load(); got != 1 {
		t.Errorf("expected 1 attempt, got %d", got)
	}
}

// A create is not safe to repeat: a 500 does not say whether the task exists.
func TestTaskCreateDoesNotRetryServerError(t *testing.T) {
	mcpServer, calls := statusSequenceMCPServer(t, []byte(`{"task":{"id":123}}`),
		http.StatusInternalServerError, http.StatusCreated)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskCreate.String(), map[string]any{
		"name":        "Example",
		"tasklist_id": float64(123),
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		if toolResult, ok := result.(*mcp.CallToolResult); !ok || !toolResult.IsError {
			t.Errorf("expected an error result, got %#v", result)
		}
	}))
	if got := calls.Load(); got != 1 {
		t.Errorf("expected 1 attempt, got %d", got)
	}
}

// TestTaskUpdateClearDatesReachesTheWire pins the three states of a task date
// on the request body: the endpoint removes a date on null and keeps it when
// the key is missing.
func TestTaskUpdateClearDatesReachesTheWire(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]any
		want      map[string]any
	}{{
		name:      "omitted keeps both",
		arguments: map[string]any{},
		want:      map[string]any{},
	}, {
		name:      "clear both",
		arguments: map[string]any{"clear_start_date": true, "clear_due_date": true},
		want:      map[string]any{"startAt": nil, "dueAt": nil},
	}, {
		name:      "clear due, set start",
		arguments: map[string]any{"start_date": "2026-11-12", "clear_due_date": true},
		want:      map[string]any{"startAt": "2026-11-12", "dueAt": nil},
	}, {
		name:      "false is not a clear",
		arguments: map[string]any{"clear_start_date": false, "clear_due_date": false},
		want:      map[string]any{},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, tool := range []struct {
				method string
				wrap   func(map[string]any) map[string]any
			}{{
				method: twprojects.MethodTaskUpdate.String(),
				wrap:   func(item map[string]any) map[string]any { return item },
			}, {
				method: twprojects.MethodTaskUpdateBatch.String(),
				wrap: func(item map[string]any) map[string]any {
					return map[string]any{"tasks": []any{item}}
				},
			}} {
				item := map[string]any{"id": float64(12345), "name": "Test Task"}
				maps.Copy(item, tt.arguments)

				mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK,
					[]byte(`{"task":{"id":12345}}`))
				testutil.ExecuteToolRequest(t, mcpServer, tool.method, tool.wrap(item))

				var payload struct {
					Task map[string]any `json:"task"`
				}
				if err := json.Unmarshal(*requestBody, &payload); err != nil {
					t.Fatalf("%s: failed to decode request body %q: %v", tool.method, *requestBody, err)
				}
				for _, key := range []string{"startAt", "dueAt"} {
					want, wantOK := tt.want[key]
					got, gotOK := payload.Task[key]
					if gotOK != wantOK || got != want {
						t.Errorf("%s: %s is %v (present %t), want %v (present %t); body %q",
							tool.method, key, got, gotOK, want, wantOK, *requestBody)
					}
				}
			}
		})
	}
}

func TestTaskUpdateClearDateRejectsADate(t *testing.T) {
	for _, arguments := range []map[string]any{
		{"start_date": "2026-11-12", "clear_start_date": true},
		{"due_date": "2026-11-12", "clear_due_date": true},
	} {
		arguments["id"] = float64(12345)
		mcpServer, requestBody := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{"task":{"id":12345}}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodTaskUpdate.String(), arguments,
			testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
				t.Helper()
				if toolResult, ok := result.(*mcp.CallToolResult); !ok || !toolResult.IsError {
					t.Fatalf("expected an error result for %v, got %#v", arguments, result)
				}
			}))
		if len(*requestBody) > 0 {
			t.Errorf("sent a request for %v: %s", arguments, *requestBody)
		}
	}
}
