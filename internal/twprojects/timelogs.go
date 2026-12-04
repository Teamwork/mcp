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
	MethodTimelogCreate toolsets.Method = "twprojects-create_timelog"
	MethodTimelogUpdate toolsets.Method = "twprojects-update_timelog"
	MethodTimelogDelete toolsets.Method = "twprojects-delete_timelog"
	MethodTimelogGet    toolsets.Method = "twprojects-get_timelog"
	MethodTimelogList   toolsets.Method = "twprojects-list_timelogs"
)

var (
	timelogGetOutputSchema  *jsonschema.Schema
	timelogListOutputSchema *jsonschema.Schema
)

// timelogOrdering is the order-by vocabulary of the timelogs list endpoint.
var timelogOrdering = newOrdering("timelogs",
	projects.TimelogOrderByCompany,
	projects.TimelogOrderByDate,
	projects.TimelogOrderByDateUpdated,
	projects.TimelogOrderByProject,
	projects.TimelogOrderByTask,
	projects.TimelogOrderByTasklist,
	projects.TimelogOrderByUser,
	projects.TimelogOrderByDescription,
	projects.TimelogOrderByBilled,
	projects.TimelogOrderByBillable,
	projects.TimelogOrderByTimeSpent,
	projects.TimelogOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	timelogGetOutputSchema, err = jsonschema.For[projects.TimelogGetResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TimelogGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(timelogGetOutputSchema)
	timelogListOutputSchema, err = jsonschema.For[projects.TimelogListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TimelogListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(timelogListOutputSchema)
}

// TimelogCreate creates a timelog in Teamwork.com.
func TimelogCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Meta: mcp.Meta{
				"ui": map[string]any{
					"resourceUri": timelogCreateAppURI,
				},
				"ui/resourceUri":        timelogCreateAppURI, // legacy support
				"openai/outputTemplate": timelogCreateAppURI,
			},
			Name:        string(MethodTimelogCreate),
			Description: "Create timelog entry against a project or task.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Timelog",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"description": {
						Description: "A description of the timelog.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"date": {
						Type:        "string",
						Format:      "date",
						Description: "The date of the timelog.",
					},
					"time": {
						Type:        "string",
						Pattern:     `^(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d$`,
						Description: "The time of the timelog in the format HH:MM:SS.",
					},
					"is_utc": {
						Description: "If true, the time is in UTC.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
						Default: []byte("false"),
					},
					"hours": {
						Type:        "integer",
						Description: "The number of hours spent on the timelog. Must be a positive integer.",
					},
					"minutes": {
						Type: "integer",
						Description: "Minutes spent on the timelog. Must be a positive integer less than 60; " +
							"otherwise increment hours instead.",
					},
					"billable": {
						Description: "If true, the timelog is billable.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "Project the timelog is logged against. Provide exactly one of project_id or task_id. " +
							"A project whose timelogRequiresTask is true (see twprojects-get_project) rejects this; " +
							"pass task_id instead.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"task_id": {
						Description: "Task the timelog is logged against. Provide exactly one of project_id or task_id.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"user_id": {
						Description: "User the timelog is logged for. Defaults to the authenticated user.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("timelog"),
				},
				Required: []string{"date", "time", "hours", "minutes"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var timelogCreateRequest projects.TimelogCreateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&timelogCreateRequest.Path.ProjectID, "project_id"),
				helpers.OptionalNumericParam(&timelogCreateRequest.Path.TaskID, "task_id"),
				helpers.OptionalPointerParam(&timelogCreateRequest.Description, "description"),
				helpers.RequiredDateParam(&timelogCreateRequest.Date, "date"),
				helpers.RequiredTimeOnlyParam(&timelogCreateRequest.Time, "time"),
				helpers.OptionalParam(&timelogCreateRequest.IsUTC, "is_utc"),
				helpers.RequiredNumericParam(&timelogCreateRequest.Hours, "hours"),
				helpers.RequiredNumericParam(&timelogCreateRequest.Minutes, "minutes"),
				helpers.OptionalPointerParam(&timelogCreateRequest.Billable, "billable"),
				helpers.OptionalNumericPointerParam(&timelogCreateRequest.UserID, "user_id"),
				helpers.OptionalNumericListParam(&timelogCreateRequest.TagIDs, "tag_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			timelogResponse, err := projects.TimelogCreate(ctx, engine, timelogCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create timelog")
			}
			// The endpoint applies the project's billable default when none is sent,
			// so report the stored value rather than what was asked.
			billable := "not billable"
			if timelogResponse.Timelog.Billable {
				billable = "billable"
			}
			result := helpers.NewToolResultText("Timelog created successfully with ID %d (%s)",
				timelogResponse.Timelog.ID, billable)
			result.StructuredContent = map[string]any{
				"timelog": map[string]any{
					"id":       timelogResponse.Timelog.ID,
					"billable": timelogResponse.Timelog.Billable,
				},
			}
			return result, nil
		},
		// The app sees results without their tool name; this marks the create's.
		ResultMeta: mcp.Meta{timelogCreateResultMetaKey: string(MethodTimelogCreate)},
	}
}

// TimelogUpdate updates a timelog in Teamwork.com.
func TimelogUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodTimelogUpdate),
			Description: "Update timelog. It can also be moved to another project or task. " +
				"To update several, use twprojects-update_timelogs.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Timelog",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the timelog to update.",
					},
					"description": {
						Description: "A description of the timelog.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"date": helpers.DateFilterSchema("The date of the timelog."),
					"time": {
						Description: "The time of the timelog in the format HH:MM:SS.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Pattern: `^(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d$`},
							{Type: "null"},
						},
					},
					"is_utc": {
						Description: "If true, the time is in UTC.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
						Default: []byte("false"),
					},
					"hours": {
						Description: "The number of hours spent on the timelog. Must be a positive integer.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"minutes": {
						Description: "Minutes spent on the timelog. Must be a positive integer less than 60; " +
							"otherwise increment hours instead.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"billable": {
						Description: "If true, the timelog is billable.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "Move the timelog to this project. The API takes the project from the task " +
							"whenever the timelog is logged against one, so pass clear_task alongside it to move a " +
							"timelog off its task.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"task_id": {
						Description: "Move the timelog to this task, and with it to the task's own project.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"clear_task": {
						Description: "Set to true to detach the timelog from its task, leaving it logged against " +
							"the project. Cannot be combined with task_id. Rejected when the project's " +
							"timelogRequiresTask is true.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"user_id": {
						Description: "User the timelog is logged for. Defaults to the authenticated user.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("timelog"),
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			timelogUpdateRequest, toolResult := parseTimelogUpdateArguments(arguments)
			if toolResult != nil {
				return toolResult, nil
			}

			_, err := projects.TimelogUpdate(ctx, engine, timelogUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update timelog")
			}
			return helpers.NewToolResultText("Timelog updated successfully"), nil
		},
	}
}

// parseTimelogUpdateArguments binds the update_timelog parameters, shared with
// update_timelogs.
func parseTimelogUpdateArguments(arguments map[string]any) (projects.TimelogUpdateRequest, *mcp.CallToolResult) {
	var timelogUpdateRequest projects.TimelogUpdateRequest
	var taskID *int64
	var clearTask *bool
	err := helpers.ParamGroup(arguments,
		helpers.RequiredNumericParam(&timelogUpdateRequest.Path.ID, "id"),
		helpers.OptionalNumericPointerParam(&timelogUpdateRequest.ProjectID, "project_id"),
		helpers.OptionalNumericPointerParam(&taskID, "task_id"),
		helpers.OptionalPointerParam(&clearTask, "clear_task"),
		helpers.OptionalPointerParam(&timelogUpdateRequest.Description, "description"),
		helpers.RejectBlank("date", "a timelog always has a date; omit it to keep the current one"),
		helpers.RejectBlank("time", "a timelog always has a time; omit it to keep the current one"),
		helpers.OptionalDatePointerParam(&timelogUpdateRequest.Date, "date"),
		helpers.OptionalTimeOnlyPointerParam(&timelogUpdateRequest.Time, "time"),
		helpers.OptionalPointerParam(&timelogUpdateRequest.IsUTC, "is_utc"),
		helpers.OptionalNumericPointerParam(&timelogUpdateRequest.Hours, "hours"),
		helpers.OptionalNumericPointerParam(&timelogUpdateRequest.Minutes, "minutes"),
		helpers.OptionalPointerParam(&timelogUpdateRequest.Billable, "billable"),
		helpers.OptionalNumericPointerParam(&timelogUpdateRequest.UserID, "user_id"),
		helpers.OptionalNumericListParam(&timelogUpdateRequest.TagIDs, "tag_ids"),
	)
	if err != nil {
		return timelogUpdateRequest, helpers.NewToolResultTextError("invalid parameters: %s", err.Error())
	}

	switch {
	case clearTask != nil && *clearTask && taskID != nil:
		return timelogUpdateRequest, helpers.NewToolResultTextError("clear_task cannot be combined with task_id")
	case clearTask != nil && *clearTask:
		timelogUpdateRequest.TaskID = twapi.NullInt64()
	case taskID != nil:
		timelogUpdateRequest.TaskID = twapi.NewNullableInt64(*taskID)
	}
	return timelogUpdateRequest, nil
}

// TimelogDelete deletes a timelog in Teamwork.com.
func TimelogDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTimelogDelete),
			Description: "Delete timelog.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Timelog",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the timelog to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var timelogDeleteRequest projects.TimelogDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&timelogDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.TimelogDelete(ctx, engine, timelogDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete timelog")
			}
			return helpers.NewToolResultText("Timelog deleted successfully"), nil
		},
	}
}

// TimelogGet retrieves a timelog in Teamwork.com.
func TimelogGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTimelogGet),
			Description: "Get timelog.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Timelog",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the timelog to get.",
					},
					"fields": helpers.FieldsSchema[projects.Timelog]("timelog"),
				},
				Required: []string{"id"},
			},
			OutputSchema: helpers.WithOptionalFields(timelogGetOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var timelogGetRequest projects.TimelogGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&timelogGetRequest.Path.ID, "id"),
				helpers.OptionalFieldsParam[projects.Timelog](&timelogGetRequest.Fields.Timelog, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if len(timelogGetRequest.Fields.Timelog) > 0 {
				return helpers.NewRawToolResult(ctx, engine, timelogGetRequest, "failed to get timelog", nil)
			}

			timelog, err := projects.TimelogGet(ctx, engine, timelogGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get timelog")
			}
			return helpers.NewToolResultJSON(timelog)
		},
	}
}

// TimelogList lists timelogs in Teamwork.com.
func TimelogList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTimelogList),
			Description: "List timelogs. Scope by project_id or task_id, or omit for site-wide.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Timelogs",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"project_id": {
						Description: "The ID of the project from which to retrieve timelogs. Omit to list timelogs across all " +
							"projects.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"task_id": {
						Description: "The ID of the task from which to retrieve timelogs. Omit to list timelogs across all tasks.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"tag_ids":        helpers.TagIDsFilterSchema("timelogs"),
					"match_all_tags": helpers.MatchAllTagsSchema(),
					"start_date": helpers.DateTimeFilterSchema(
						"Start of the timelog window; the boundary itself is included."),
					"end_date": helpers.DateTimeFilterSchema(
						"End of the timelog window; the boundary itself is included, and a plain date " +
							"covers that whole day."),
					"assigned_user_ids": {
						Description: "Filter timelogs by assigned user.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"assigned_company_ids": {
						Description: "Filter timelogs by assigned company.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"assigned_team_ids": {
						Description: "Filter timelogs by assigned team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"ticketIds": {
						Description: "Filter timelogs by associated desk ticket.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"billable_type": {
						Description: "Restrict the results to billable or non-billable timelogs. Omit, or pass all, " +
							"to include both. For billable hours rather than the entries themselves, " +
							"twprojects-summarize_timelogs reports them without paging.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Enum: []any{
								string(projects.TimelogBillableTypeAll),
								string(projects.TimelogBillableTypeBillable),
								string(projects.TimelogBillableTypeNonBillable),
							}},
							{Type: "null"},
						},
					},
					"invoiced_type": {
						Description: "Restrict the results to timelogs that have or have not been added to an " +
							"invoice. Omit, or pass all, to include both. Invoiced is not the same as billed: " +
							"noninvoiced answers \"what is still to be invoiced\" only for billable time, so pass " +
							"billable_type alongside it.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Enum: []any{
								string(projects.TimelogInvoicedTypeAll),
								string(projects.TimelogInvoicedTypeInvoiced),
								string(projects.TimelogInvoicedTypeNonInvoiced),
							}},
							{Type: "null"},
						},
					},
					"order_by":   timelogOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("timelogs"),
					"fields":     helpers.FieldsSchema[projects.Timelog]("timelog"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(helpers.WithOptionalFields(timelogListOutputSchema)),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var timelogListRequest projects.TimelogListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&timelogListRequest.Path.ProjectID, "project_id"),
				helpers.OptionalNumericParam(&timelogListRequest.Path.TaskID, "task_id"),
				helpers.OptionalNumericListParam(&timelogListRequest.Filters.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&timelogListRequest.Filters.MatchAllTags, "match_all_tags"),
				helpers.OptionalTimePointerParam(&timelogListRequest.Filters.StartDate, "start_date"),
				helpers.OptionalTimePointerParam(&timelogListRequest.Filters.EndDate, "end_date", helpers.EndOfDay()),
				helpers.OptionalNumericListParam(&timelogListRequest.Filters.AssignedToUserIDs, "assigned_user_ids"),
				helpers.OptionalNumericListParam(&timelogListRequest.Filters.AssignedToCompanyIDs, "assigned_company_ids"),
				helpers.OptionalNumericListParam(&timelogListRequest.Filters.AssignedToTeamIDs, "assigned_team_ids"),
				helpers.OptionalNumericListParam(&timelogListRequest.Filters.DeskTicketIDs, "ticketIds"),
				helpers.OptionalParam(&timelogListRequest.Filters.BillableType, "billable_type",
					helpers.RestrictValues(
						projects.TimelogBillableTypeAll,
						projects.TimelogBillableTypeBillable,
						projects.TimelogBillableTypeNonBillable,
					)),
				helpers.OptionalParam(&timelogListRequest.Filters.InvoicedType, "invoiced_type",
					helpers.RestrictValues(
						projects.TimelogInvoicedTypeAll,
						projects.TimelogInvoicedTypeInvoiced,
						projects.TimelogInvoicedTypeNonInvoiced,
					)),
				timelogOrdering.param(&timelogListRequest.Filters.OrderBy, &timelogListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&timelogListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&timelogListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Timelog](&timelogListRequest.Filters.Fields.Timelogs, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if !verbose && len(timelogListRequest.Filters.Fields.Timelogs) == 0 {
				timelogListRequest.Filters.Fields.Timelogs = []projects.TimelogField{
					projects.TimelogFieldID,
					projects.TimelogFieldDescription,
				}
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, timelogListRequest, "failed to count timelogs")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, timelogListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list timelogs")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list timelogs"), "failed to list timelogs")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			result := &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: string(body)},
				},
			}
			var structured any
			if err := json.Unmarshal(body, &structured); err != nil {
				return nil, fmt.Errorf("failed to decode response: %w", err)
			}
			result.StructuredContent = structured
			return result, nil
		},
	}
}
