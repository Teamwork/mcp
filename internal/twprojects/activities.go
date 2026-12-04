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
	MethodActivityList toolsets.Method = "twprojects-list_activities"
)

var (
	activityListOutputSchema *jsonschema.Schema
)

// activityOrdering is the order-by vocabulary of the activities list endpoint.
var activityOrdering = newOrdering("activities",
	projects.ActivityOrderByDate,
	projects.ActivityOrderByProjectID,
	projects.ActivityOrderByUserID,
	projects.ActivityOrderByActivityTypes,
	projects.ActivityOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	activityListOutputSchema, err = jsonschema.For[projects.ActivityListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for ActivityListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(activityListOutputSchema)
}

// ActivityList lists activities in Teamwork.com.
func ActivityList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodActivityList),
			Description: "List recent activity events. Scope by project_id or omit for site-wide.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Activities",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"project_id": {
						Description: "The ID of the project to retrieve activities from. Omit to list activities across all projects.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"user_ids": {
						Description: "Filter activities by the users who created them.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"exclude_user_ids": {
						Description: "Exclude activities created by these users. Pass the current user's ID to drop their own " +
							"activity from the feed.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"start_date": helpers.DateTimeFilterSchema(
						"Start of the activity window; the boundary itself is included."),
					"end_date": helpers.DateTimeFilterSchema(
						"End of the activity window; the boundary itself is included, and a plain date " +
							"covers that whole day."),
					"log_item_types": {
						Description: "Filter activities by item types.",
						AnyOf: []*jsonschema.Schema{
							{
								Type: "array",
								Items: &jsonschema.Schema{
									Type: "string",
									Enum: []any{
										"message",
										"comment",
										"task",
										"tasklist",
										"taskgroup",
										"milestone",
										"file",
										"form",
										"notebook",
										"timelog",
										"task_comment",
										"notebook_comment",
										"file_comment",
										"link_comment",
										"milestone_comment",
										"project",
										"link",
										"billingInvoice",
										"risk",
										"projectUpdate",
										"reacted",
										"budget",
									},
								},
							},
							{Type: "null"},
						},
					},
					"item_ids": {
						Description: "Filter activities by the IDs of the items they refer to, such as task, milestone or " +
							"message IDs. Item IDs are only unique within an item type, so combine this with log_item_types " +
							"to avoid matching activities of other types that happen to share an ID.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"order_by":   activityOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("activities"),
					"fields":     helpers.FieldsSchema[projects.Activity]("activity"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(helpers.WithOptionalFields(activityListOutputSchema)),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var activityListRequest projects.ActivityListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&activityListRequest.Path.ProjectID, "project_id"),
				helpers.OptionalTimeParam(&activityListRequest.Filters.StartDate, "start_date"),
				helpers.OptionalTimeParam(&activityListRequest.Filters.EndDate, "end_date", helpers.EndOfDay()),
				helpers.OptionalListParam(&activityListRequest.Filters.LogItemTypes, "log_item_types"),
				helpers.OptionalNumericListParam(&activityListRequest.Filters.ItemIDs, "item_ids"),
				helpers.OptionalNumericListParam(&activityListRequest.Filters.UserIDs, "user_ids"),
				helpers.OptionalNumericListParam(&activityListRequest.Filters.ExcludeUserIDs, "exclude_user_ids"),
				activityOrdering.param(&activityListRequest.Filters.OrderBy, &activityListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&activityListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&activityListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Activity](&activityListRequest.Filters.Fields.Activities, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}
			if !verbose && len(activityListRequest.Filters.Fields.Activities) == 0 {
				activityListRequest.Filters.Fields.Activities = []projects.ActivityField{
					projects.ActivityFieldID,
					projects.ActivityFieldDescription,
				}
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, activityListRequest, "failed to count activities")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, activityListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list activities")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list activities"), "failed to list activities")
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
