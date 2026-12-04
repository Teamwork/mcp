package twprojects

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/mcp/v2/pkg/helpers"
	"github.com/teamwork/mcp/v2/pkg/toolsets"
	"github.com/teamwork/twapi-go-sdk"
	"github.com/teamwork/twapi-go-sdk/projects"
)

// List of methods available in the Teamwork.com MCP service.
//
// The naming convention for methods follows a pattern described here:
// https://github.com/github/github-mcp-server/issues/333
const (
	MethodTasklistCreate      toolsets.Method = "twprojects-create_tasklist"
	MethodTasklistCreateBatch toolsets.Method = "twprojects-create_tasklists"
	MethodTasklistUpdate      toolsets.Method = "twprojects-update_tasklist"
	MethodTasklistDelete      toolsets.Method = "twprojects-delete_tasklist"
	MethodTasklistGet         toolsets.Method = "twprojects-get_tasklist"
	MethodTasklistList        toolsets.Method = "twprojects-list_tasklists"
)

var (
	tasklistGetOutputSchema  *jsonschema.Schema
	tasklistListOutputSchema *jsonschema.Schema
)

// tasklistOrdering is the order-by vocabulary of the task lists list endpoint.
var tasklistOrdering = newOrdering("task lists",
	projects.TasklistOrderByDisplayOrder,
	projects.TasklistOrderByName,
	projects.TasklistOrderByStatus,
	projects.TasklistOrderByCreatedAt,
	projects.TasklistOrderByUpdatedAt,
	projects.TasklistOrderByProject,
	projects.TasklistOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	tasklistGetOutputSchema, err = jsonschema.For[projects.TasklistGetResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TasklistGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(tasklistGetOutputSchema)
	tasklistListOutputSchema, err = jsonschema.For[projects.TasklistListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TasklistListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(tasklistListOutputSchema)
}

// TasklistCreate creates a tasklist in Teamwork.com.
func TasklistCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTasklistCreate),
			Description: "Create tasklist in a project. To create several, use twprojects-create_tasklists.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Tasklist",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"name": {
						Type:        "string",
						Description: "The name of the tasklist.",
					},
					"project_id": {
						Type:        "integer",
						Description: "The ID of the project to create the tasklist in.",
					},
					"description": {
						Description: "The description of the tasklist.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"milestone_id": {
						Description: "The ID of the milestone to associate with the tasklist.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
				}, "tasklist", "", false),
				Required: []string{"name", "project_id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			tasklistCreateRequest, toolResult := parseTasklistCreateArguments(arguments)
			if toolResult != nil {
				return toolResult, nil
			}

			tasklist, err := projects.TasklistCreate(ctx, engine, tasklistCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create tasklist")
			}
			return helpers.NewToolResultText("Tasklist created successfully with ID %d", tasklist.ID), nil
		},
	}
}

// parseTasklistCreateArguments binds the create_tasklist parameters, shared
// with create_tasklists.
func parseTasklistCreateArguments(arguments map[string]any) (projects.TasklistCreateRequest, *mcp.CallToolResult) {
	var tasklistCreateRequest projects.TasklistCreateRequest
	err := helpers.ParamGroup(arguments,
		helpers.RequiredParam(&tasklistCreateRequest.Name, "name"),
		helpers.RequiredNumericParam(&tasklistCreateRequest.Path.ProjectID, "project_id"),
		helpers.OptionalPointerParam(&tasklistCreateRequest.Description, "description"),
		helpers.OptionalNumericPointerParam(&tasklistCreateRequest.MilestoneID, "milestone_id"),
	)
	if err != nil {
		return tasklistCreateRequest, helpers.NewToolResultTextError("invalid parameters: %s", err.Error())
	}
	private, privateTo, toolResult := parseLegacyPrivacy(arguments)
	if toolResult != nil {
		return tasklistCreateRequest, toolResult
	}
	tasklistCreateRequest.Private, tasklistCreateRequest.GrantAccessTo = private, privateTo

	return tasklistCreateRequest, nil
}

// tasklistCreateBatchMaxPerProject bounds the tasklists of one project in a
// create_tasklists call: they are created one after another, so a longer run
// would outlive the tool call.
const tasklistCreateBatchMaxPerProject = 25

// TasklistCreateBatch creates many tasklists in one call. The API has no bulk
// tasklist create, so it fans out one create per tasklist.
func TasklistCreateBatch(engine *twapi.Engine) toolsets.ToolWrapper {
	itemSchema := batchItemSchema(TasklistCreate(engine).Tool.InputSchema)
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodTasklistCreateBatch),
			Description: fmt.Sprintf("Create many tasklists in one call, in one project or across several. "+
				"Use instead of calling twprojects-create_tasklist in a loop. Tasklists of one project are "+
				"created in the order listed, at most %d per project per call. Items are validated first and "+
				"nothing is created if one is invalid; after that each item succeeds or fails on its own, and "+
				"the result lists the new tasklist ID of each item, for twprojects-create_tasks, and the error "+
				"of each failure.", tasklistCreateBatchMaxPerProject),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Tasklists",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"tasklists": {
						Type:        "array",
						Items:       itemSchema,
						MinItems:    new(1),
						MaxItems:    new(batchMaxItems),
						Description: "The tasklists to create, each with the parameters of twprojects-create_tasklist.",
					},
				},
				Required: []string{"tasklists"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			items, toolResult := batchItems(arguments, "tasklists", batchMaxItems)
			if toolResult != nil {
				return toolResult, nil
			}

			requests := make([]projects.TasklistCreateRequest, len(items))
			projectIDs := make([]int64, len(items))
			labels := make([]string, len(items))
			var invalid []string
			for i, item := range items {
				req, toolResult := parseTasklistCreateArguments(item)
				labels[i] = fmt.Sprintf("item %d %q", i+1, req.Name)
				if toolResult != nil {
					invalid = append(invalid, fmt.Sprintf("item %d: %s", i+1, toolResultText(toolResult)))
					continue
				}
				requests[i] = req
				projectIDs[i] = req.Path.ProjectID
			}
			perProject := make(map[int64]int)
			for _, projectID := range projectIDs {
				perProject[projectID]++
			}
			for _, projectID := range projectIDs {
				if count := perProject[projectID]; projectID > 0 && count > tasklistCreateBatchMaxPerProject {
					invalid = append(invalid, fmt.Sprintf("project %d has %d tasklists, at most %d per call; "+
						"split them across several calls", projectID, count, tasklistCreateBatchMaxPerProject))
					perProject[projectID] = 0 // report each project once
				}
			}
			if len(invalid) > 0 {
				return batchInvalidItems(invalid), nil
			}

			ids := make([]string, len(requests))
			errs := runBatchInOrder(ctx, projectIDs, batchConcurrency, func(ctx context.Context, i int) error {
				response, err := projects.TasklistCreate(ctx, engine, requests[i])
				if err != nil {
					return err
				}
				ids[i] = fmt.Sprintf("tasklist %d", response.ID)
				return nil
			})
			return batchReport("Created", "tasklists",
				"check with "+string(MethodTasklistList)+" before sending them again", labels, ids, errs), nil
		},
	}
}

// TasklistUpdate updates a tasklist in Teamwork.com.
func TasklistUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTasklistUpdate),
			Description: "Update tasklist.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Tasklist",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the tasklist to update.",
					},
					"name": {
						Description: "The name of the tasklist.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "The description of the tasklist.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"milestone_id": {
						Description: "The ID of the milestone to associate with the tasklist.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
				}, "tasklist", "", true),
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var tasklistUpdateRequest projects.TasklistUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&tasklistUpdateRequest.Path.ID, "id"),
				helpers.OptionalPointerParam(&tasklistUpdateRequest.Name, "name"),
				helpers.OptionalPointerParam(&tasklistUpdateRequest.Description, "description"),
				helpers.OptionalNumericPointerParam(&tasklistUpdateRequest.MilestoneID, "milestone_id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			tasklistUpdateRequest.Private, tasklistUpdateRequest.GrantAccessTo = private, privateTo

			_, err = projects.TasklistUpdate(ctx, engine, tasklistUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update tasklist")
			}
			return helpers.NewToolResultText("Tasklist updated successfully"), nil
		},
	}
}

// TasklistDelete deletes a tasklist in Teamwork.com.
func TasklistDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTasklistDelete),
			Description: "Delete tasklist.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Tasklist",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the tasklist to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var tasklistDeleteRequest projects.TasklistDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&tasklistDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.TasklistDelete(ctx, engine, tasklistDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete tasklist")
			}
			return helpers.NewToolResultText("Tasklist deleted successfully"), nil
		},
	}
}

// TasklistGet retrieves a tasklist in Teamwork.com.
func TasklistGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTasklistGet),
			Description: "Get tasklist.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Tasklist",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the tasklist to get.",
					},
					"fields": helpers.FieldsSchema[projects.Tasklist]("tasklist"),
				},
				Required: []string{"id"},
			},
			OutputSchema: helpers.WithOptionalFields(tasklistGetOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var tasklistGetRequest projects.TasklistGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&tasklistGetRequest.Path.ID, "id"),
				helpers.OptionalFieldsParam[projects.Tasklist](&tasklistGetRequest.Fields.Tasklist, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if len(tasklistGetRequest.Fields.Tasklist) > 0 {
				return helpers.NewRawToolResult(ctx, engine, tasklistGetRequest, "failed to get tasklist",
					helpers.WebLinkerWithIDPathBuilder("/app/tasklists"),
				)
			}

			tasklist, err := projects.TasklistGet(ctx, engine, tasklistGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get tasklist")
			}

			encoded, err := json.Marshal(tasklist)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded,
							helpers.WebLinkerWithIDPathBuilder("/app/tasklists"),
						)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, tasklist,
					helpers.WebLinkerWithIDPathBuilder("/app/tasklists"),
				),
			}, nil
		},
	}
}

// TasklistList lists tasklists in Teamwork.com.
func TasklistList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTasklistList),
			Description: "List tasklists. Scope by project_id or omit for site-wide.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Tasklists",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"project_id": {
						Description: "The ID of the project from which to retrieve tasklists. Omit to list tasklists across all " +
							"projects.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"search_term": helpers.SearchTermSchema("tasklists", "name"),
					"show_completed": {
						Description: "If true, include completed tasklists; excluded by default.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
						Default: []byte(`false`),
					},
					"order_by":   tasklistOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("tasklists"),
					"fields":     helpers.FieldsSchema[projects.Tasklist]("tasklist"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(
				helpers.WithOptionalFields(withSuggestionsSchema(tasklistListOutputSchema)),
			),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var tasklistListRequest projects.TasklistListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&tasklistListRequest.Path.ProjectID, "project_id"),
				helpers.OptionalParam(&tasklistListRequest.Filters.SearchTerm, "search_term"),
				helpers.OptionalPointerParam(&tasklistListRequest.Filters.ShowCompleted, "show_completed"),
				tasklistOrdering.param(&tasklistListRequest.Filters.OrderBy, &tasklistListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&tasklistListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&tasklistListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Tasklist](&tasklistListRequest.Filters.Fields.Tasklists, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if !verbose && len(tasklistListRequest.Filters.Fields.Tasklists) == 0 {
				tasklistListRequest.Filters.Fields.Tasklists = []projects.TasklistField{
					projects.TasklistFieldID,
					projects.TasklistFieldName,
				}
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, tasklistListRequest, "failed to count tasklists")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, tasklistListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list tasklists")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list tasklists"), "failed to list tasklists")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			linked := helpers.WebLinker(ctx, body, helpers.WebLinkerWithIDPathBuilder("/app/tasklists"))
			linked, err = withNearMissSuggestions(ctx, engine, linked, "tasklists", tasklistListRequest.Filters.SearchTerm)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to add near-miss suggestions")
			}

			result := &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: string(linked)},
				},
			}
			var structured any
			if err := json.Unmarshal(linked, &structured); err != nil {
				return nil, fmt.Errorf("failed to decode response: %w", err)
			}
			result.StructuredContent = structured
			return result, nil
		},
	}
}
