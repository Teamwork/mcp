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
	MethodMilestoneCreate toolsets.Method = "twprojects-create_milestone"
	MethodMilestoneUpdate toolsets.Method = "twprojects-update_milestone"
	MethodMilestoneDelete toolsets.Method = "twprojects-delete_milestone"
	MethodMilestoneGet    toolsets.Method = "twprojects-get_milestone"
	MethodMilestoneList   toolsets.Method = "twprojects-list_milestones"
)

var (
	milestoneGetOutputSchema  *jsonschema.Schema
	milestoneListOutputSchema *jsonschema.Schema
)

// milestoneOrdering is the order-by vocabulary of the milestones list endpoint.
var milestoneOrdering = newOrdering("milestones",
	projects.MilestoneOrderByDate,
	projects.MilestoneOrderByDateOnly,
	projects.MilestoneOrderByName,
	projects.MilestoneOrderByProject,
	projects.MilestoneOrderByUser,
	projects.MilestoneOrderByDateCreated,
	projects.MilestoneOrderByDateUpdated,
	projects.MilestoneOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	milestoneGetOutputSchema, err = jsonschema.For[projects.MilestoneGetResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for MilestoneGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(milestoneGetOutputSchema)
	milestoneListOutputSchema, err = jsonschema.For[projects.MilestoneListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for MilestoneListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(milestoneListOutputSchema)
}

// MilestoneCreate creates a milestone in Teamwork.com.
func MilestoneCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodMilestoneCreate),
			Description: "Create milestone in a project.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Milestone",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"name": {
						Type:        "string",
						Description: "The name of the milestone.",
					},
					"project_id": {
						Type:        "integer",
						Description: "The ID of the project to create the milestone in.",
					},
					"description": {
						Description: "A description of the milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"due_date": {
						Type: "string",
						Description: "The due date of the milestone (format: YYYYMMDD). " +
							"Used for related tasks without their own due date.",
					},
					"assignees": helpers.UserGroupsSchemaWithoutJobRoles("Assignees for the milestone.", true),
					"tasklist_ids": {
						Description: "Tasklists to associate with the milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("milestone"),
				}, "milestone", "", false),
				Required: []string{"name", "project_id", "due_date", "assignees"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var milestoneCreateRequest projects.MilestoneCreateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&milestoneCreateRequest.Path.ProjectID, "project_id"),
				helpers.RequiredParam(&milestoneCreateRequest.Name, "name"),
				helpers.OptionalPointerParam(&milestoneCreateRequest.Description, "description"),
				helpers.RequiredLegacyDateParam(&milestoneCreateRequest.DueAt, "due_date"),
				helpers.OptionalNumericListParam(&milestoneCreateRequest.TasklistIDs, "tasklist_ids"),
				helpers.OptionalNumericListParam(&milestoneCreateRequest.TagIDs, "tag_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if _, ok := arguments["assignees"]; !ok {
				return helpers.NewToolResultTextError("missing required parameter: assignees"), nil
			}
			assignees, toolResult := parseMilestoneAssignees(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			if assignees == nil {
				return helpers.NewToolResultTextError("assignees cannot be null"), nil
			}
			milestoneCreateRequest.Assignees = *assignees
			if milestoneCreateRequest.Assignees.IsEmpty() {
				return helpers.NewToolResultTextError("at least one assignee must be provided"), nil
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			milestoneCreateRequest.Private, milestoneCreateRequest.GrantAccessTo = private, privateTo

			milestone, err := projects.MilestoneCreate(ctx, engine, milestoneCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create milestone")
			}
			return helpers.NewToolResultText("Milestone created successfully with ID %d", milestone.ID), nil
		},
	}
}

// MilestoneUpdate updates a milestone in Teamwork.com.
func MilestoneUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodMilestoneUpdate),
			Description: "Update milestone.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Milestone",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the milestone to update.",
					},
					"name": {
						Description: "The name of the milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "A description of the milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"due_date": {
						Description: "The due date of the milestone (format: YYYYMMDD). " +
							"Used for related tasks without their own due date. Cannot be cleared.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"assignees": helpers.UserGroupsSchemaWithoutJobRoles("Assignees for the milestone.", false),
					"tasklist_ids": {
						Description: "Tasklists to associate with the milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("milestone"),
				}, "milestone", "", true),
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var milestoneUpdateRequest projects.MilestoneUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&milestoneUpdateRequest.Path.ID, "id"),
				helpers.OptionalPointerParam(&milestoneUpdateRequest.Name, "name"),
				helpers.OptionalPointerParam(&milestoneUpdateRequest.Description, "description"),
				helpers.RejectBlank("due_date", "a milestone always has a due date; omit it to keep the current one"),
				helpers.OptionalLegacyDatePointerParam(&milestoneUpdateRequest.DueAt, "due_date"),
				helpers.OptionalNumericListParam(&milestoneUpdateRequest.TasklistIDs, "tasklist_ids"),
				helpers.OptionalNumericListParam(&milestoneUpdateRequest.TagIDs, "tag_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if assignees, toolResult := parseMilestoneAssignees(arguments); toolResult != nil {
				return toolResult, nil
			} else if assignees != nil {
				milestoneUpdateRequest.Assignees = assignees
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			milestoneUpdateRequest.Private, milestoneUpdateRequest.GrantAccessTo = private, privateTo

			_, err = projects.MilestoneUpdate(ctx, engine, milestoneUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update milestone")
			}
			return helpers.NewToolResultText("Milestone updated successfully"), nil
		},
	}
}

// MilestoneDelete deletes a milestone in Teamwork.com.
func MilestoneDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodMilestoneDelete),
			Description: "Delete milestone.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Milestone",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the milestone to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var milestoneDeleteRequest projects.MilestoneDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&milestoneDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.MilestoneDelete(ctx, engine, milestoneDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete milestone")
			}
			return helpers.NewToolResultText("Milestone deleted successfully"), nil
		},
	}
}

// MilestoneGet retrieves a milestone in Teamwork.com.
func MilestoneGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodMilestoneGet),
			Description: "Get milestone.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Milestone",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the milestone to get.",
					},
					"fields": helpers.FieldsSchema[projects.Milestone]("milestone"),
				},
				Required: []string{"id"},
			},
			OutputSchema: helpers.WithOptionalFields(milestoneGetOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var milestoneGetRequest projects.MilestoneGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&milestoneGetRequest.Path.ID, "id"),
				helpers.OptionalFieldsParam[projects.Milestone](&milestoneGetRequest.Fields.Milestone, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if len(milestoneGetRequest.Fields.Milestone) > 0 {
				return helpers.NewRawToolResult(ctx, engine, milestoneGetRequest, "failed to get milestone",
					helpers.WebLinkerWithIDPathBuilder("/app/milestones"),
				)
			}

			milestone, err := projects.MilestoneGet(ctx, engine, milestoneGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get milestone")
			}

			encoded, err := json.Marshal(milestone)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded,
							helpers.WebLinkerWithIDPathBuilder("/app/milestones"),
						)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, milestone,
					helpers.WebLinkerWithIDPathBuilder("/app/milestones"),
				),
			}, nil
		},
	}
}

// MilestoneList lists milestones in Teamwork.com.
func MilestoneList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodMilestoneList),
			Description: "List milestones. Scope by project_id or omit for site-wide. Completed milestones are " +
				"included by default; pass show_completed false to see only the outstanding ones. Use due_after " +
				"and due_before to bound the deadline instead of listing everything and filtering afterwards.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Milestones",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"project_id": {
						Description: "The ID of the project from which to retrieve milestones. Omit to list milestones across " +
							"all projects.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"search_term": {
						Description: "A search term to filter milestones by name. " +
							"Each word from the search term is used to match against the milestone name and description. " +
							"The milestone will be selected if each word of the term matches the milestone name or description, not " +
							"requiring that the word matches are in the same field.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"tag_ids":        helpers.TagIDsFilterSchema("milestones"),
					"match_all_tags": helpers.MatchAllTagsSchema(),
					"due_after": helpers.DateFilterSchema(
						"Only include milestones with a deadline on or after this date.",
					),
					"due_before": helpers.DateFilterSchema(
						"Only include milestones with a deadline on or before this date.",
					),
					"show_completed": {
						Description: "If false, only return milestones that are not completed yet. Included by default, " +
							"unlike the task and tasklist lists.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
						Default: []byte(`true`),
					},
					"order_by":   milestoneOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("milestones"),
					"fields":     helpers.FieldsSchema[projects.Milestone]("milestone"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(helpers.WithOptionalFields(milestoneListOutputSchema)),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var milestoneListRequest projects.MilestoneListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			var showCompleted *bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&milestoneListRequest.Path.ProjectID, "project_id"),
				helpers.OptionalParam(&milestoneListRequest.Filters.SearchTerm, "search_term"),
				helpers.OptionalNumericListParam(&milestoneListRequest.Filters.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&milestoneListRequest.Filters.MatchAllTags, "match_all_tags"),
				helpers.OptionalDatePointerParam(&milestoneListRequest.Filters.DueAfter, "due_after"),
				helpers.OptionalDatePointerParam(&milestoneListRequest.Filters.DueBefore, "due_before"),
				helpers.OptionalPointerParam(&showCompleted, "show_completed"),
				milestoneOrdering.param(&milestoneListRequest.Filters.OrderBy, &milestoneListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&milestoneListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&milestoneListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Milestone](&milestoneListRequest.Filters.Fields.Milestones, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			// The endpoint returns milestones in every state, so hiding the completed
			// ones means asking for the incomplete ones by name. Only an explicit false
			// narrows the list: unset leaves the endpoint's own default in place.
			if showCompleted != nil && !*showCompleted {
				milestoneListRequest.Filters.Statuses = []projects.MilestoneStatus{
					projects.MilestoneStatusIncomplete,
				}
			}

			if !verbose && len(milestoneListRequest.Filters.Fields.Milestones) == 0 {
				milestoneListRequest.Filters.Fields.Milestones = []projects.MilestoneField{
					projects.MilestoneFieldID,
					projects.MilestoneFieldName,
				}
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, milestoneListRequest, "failed to count milestones")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, milestoneListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list milestones")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list milestones"), "failed to list milestones")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			linked := helpers.WebLinker(ctx, body, helpers.WebLinkerWithIDPathBuilder("/app/milestones"))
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

// parseMilestoneAssignees parses the assignees parameter and rejects job roles.
// The milestone endpoints have no job-role assignee: a job-role-only list is
// answered with 422 on create, and on update it is accepted, answered 200 and
// leaves the assignees untouched, while one sent alongside a user is dropped
// from both. The schema no longer advertises job_role_ids, but the SDK validates
// only the schema, so a caller that ignores it has to be told here.
func parseMilestoneAssignees(arguments map[string]any) (*projects.LegacyUserGroups, *mcp.CallToolResult) {
	assignees, toolResult := parseLegacyUserGroups(arguments, "assignees", "assignees")
	if toolResult != nil {
		return nil, toolResult
	}
	if assignees != nil && len(assignees.JobRoleIDs) > 0 {
		return nil, helpers.NewToolResultTextError(
			"invalid assignees: milestones cannot be assigned to job roles; " +
				"use user_ids, company_ids and/or team_ids")
	}
	return assignees, nil
}
