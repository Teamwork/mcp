package twprojects

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"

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
	MethodTeamCreate toolsets.Method = "twprojects-create_team"
	MethodTeamUpdate toolsets.Method = "twprojects-update_team"
	MethodTeamDelete toolsets.Method = "twprojects-delete_team"
	MethodTeamGet    toolsets.Method = "twprojects-get_team"
	MethodTeamList   toolsets.Method = "twprojects-list_teams"
)

var (
	teamGetOutputSchema  *jsonschema.Schema
	teamListOutputSchema *jsonschema.Schema
)

// teamOrdering is the order-by vocabulary of the teams list endpoint.
var teamOrdering = newOrdering("teams",
	projects.TeamOrderByName,
	projects.TeamOrderByPicker,
	projects.TeamOrderByDateAdded,
)

func init() {
	var err error

	// generate the output schemas only once
	teamGetOutputSchema, err = jsonschema.For[projects.TeamGetResponse](helpers.WithDateTypeSchema(&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[projects.LegacyNumber](): {
				Type:        "string",
				Description: "A numeric value that is returned as a string.",
			},
		},
	}))
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TeamGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(teamGetOutputSchema)
	teamListOutputSchema, err = jsonschema.For[projects.TeamListResponse](helpers.WithDateTypeSchema(&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[projects.LegacyNumber](): {
				Type:        "string",
				Description: "A numeric value that is returned as a string.",
			},
		},
	}))
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for TeamListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(teamListOutputSchema)
}

// TeamCreate creates a team in Teamwork.com.
func TeamCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTeamCreate),
			Description: "Create team.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Team",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"name": {
						Type:        "string",
						Description: "The name of the team.",
					},
					"handle": {
						Description: "The handle of the team. It is a unique identifier for the team. It must not have spaces " +
							"or special characters.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "The description of the team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"parent_team_id": {
						Description: "The ID of the parent team. This is used to create a hierarchy of teams.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"company_id": {
						Description: "The ID of the company. This is used to create a team scoped for a specific company.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "The ID of the project. This is used to create a team scoped for a specific project.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"user_ids": {
						Description: "Users to add to the team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
				},
				Required: []string{"name"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var teamCreateRequest projects.TeamCreateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredParam(&teamCreateRequest.Name, "name"),
				helpers.OptionalPointerParam(&teamCreateRequest.Handle, "handle"),
				helpers.OptionalPointerParam(&teamCreateRequest.Description, "description"),
				helpers.OptionalNumericPointerParam(&teamCreateRequest.ParentTeamID, "parent_team_id"),
				helpers.OptionalNumericPointerParam(&teamCreateRequest.CompanyID, "company_id"),
				helpers.OptionalNumericPointerParam(&teamCreateRequest.ProjectID, "project_id"),
				helpers.OptionalCustomNumericListParam(&teamCreateRequest.UserIDs, "user_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			team, err := projects.TeamCreate(ctx, engine, teamCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create team")
			}
			return helpers.NewToolResultText("Team created successfully with ID %d", team.ID), nil
		},
	}
}

// TeamUpdate updates a team in Teamwork.com.
func TeamUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTeamUpdate),
			Description: "Update team.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Team",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the team to update.",
					},
					"name": {
						Description: "The name of the team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"handle": {
						Description: "The handle of the team. It is a unique identifier for the team. It must not have spaces " +
							"or special characters.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "The description of the team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"parent_team_id": {
						Description: "The ID of the parent team, which places this team in a hierarchy. " +
							"Pass 0 to move the team back to the top level.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"company_id": {
						Description: "The ID of the company. This is used to create a team scoped for a specific company.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "The ID of the project. This is used to create a team scoped for a specific project.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"user_ids": {
						Description: "Users to add to the team.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var teamUpdateRequest projects.TeamUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&teamUpdateRequest.Path.ID, "id"),
				helpers.OptionalPointerParam(&teamUpdateRequest.Name, "name"),
				helpers.OptionalPointerParam(&teamUpdateRequest.Handle, "handle"),
				helpers.OptionalPointerParam(&teamUpdateRequest.Description, "description"),
				helpers.OptionalNumericPointerParam(&teamUpdateRequest.ParentTeamID, "parent_team_id"),
				helpers.OptionalNumericPointerParam(&teamUpdateRequest.CompanyID, "company_id"),
				helpers.OptionalNumericPointerParam(&teamUpdateRequest.ProjectID, "project_id"),
				helpers.OptionalCustomNumericListParam(&teamUpdateRequest.UserIDs, "user_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.TeamUpdate(ctx, engine, teamUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update team")
			}
			return helpers.NewToolResultText("Team updated successfully"), nil
		},
	}
}

// TeamDelete deletes a team in Teamwork.com.
func TeamDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTeamDelete),
			Description: "Delete team.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Team",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the team to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var teamDeleteRequest projects.TeamDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&teamDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.TeamDelete(ctx, engine, teamDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete team")
			}
			return helpers.NewToolResultText("Team deleted successfully"), nil
		},
	}
}

// TeamGet retrieves a team in Teamwork.com.
func TeamGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTeamGet),
			Description: "Get team.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Team",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the team to get.",
					},
				},
				Required: []string{"id"},
			},
			OutputSchema: teamGetOutputSchema,
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var teamGetRequest projects.TeamGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&teamGetRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			team, err := projects.TeamGet(ctx, engine, teamGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get team")
			}

			encoded, err := json.Marshal(team)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded,
							helpers.WebLinkerWithIDPathBuilder("/app/teams"),
						)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, team,
					helpers.WebLinkerWithIDPathBuilder("/app/teams"),
				),
			}, nil
		},
	}
}

// TeamList lists teams in Teamwork.com.
func TeamList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodTeamList),
			Description: "List teams. Scope by company_id or project_id, or omit for site-wide.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Teams",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"company_id": {
						Description: "The ID of the company from which to retrieve teams. Omit to list teams across all companies.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "The ID of the project from which to retrieve teams. Omit to list teams across all projects.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"search_term": helpers.SearchTermSchema("teams", "name or handle"),
					"order_by":    teamOrdering.orderBySchema(),
					"order_mode":  orderModeSchema(),
					"page":        helpers.PageSchema(),
					"page_size":   helpers.PageSizeSchema(),
					"verbose":     helpers.VerboseSchema(),
					"fields":      helpers.FieldsSchema[projects.Team]("team"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithOptionalFields(teamListOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var teamListRequest projects.TeamListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&teamListRequest.Path.CompanyID, "company_id"),
				helpers.OptionalNumericParam(&teamListRequest.Path.ProjectID, "project_id"),
				helpers.OptionalParam(&teamListRequest.Filters.SearchTerm, "search_term"),
				teamOrdering.param(&teamListRequest.Filters.OrderBy, &teamListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&teamListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&teamListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalFieldsParam[projects.Team](&teamListRequest.Filters.Fields.Teams, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			// when no scoping ID is provided, include all team types for a complete global listing
			if teamListRequest.Path.CompanyID == 0 && teamListRequest.Path.ProjectID == 0 {
				teamListRequest.Filters.IncludeCompanyTeams = true
				teamListRequest.Filters.IncludeProjectTeams = true
				teamListRequest.Filters.IncludeSubteams = true
			}

			if !verbose && len(teamListRequest.Filters.Fields.Teams) == 0 {
				teamListRequest.Filters.Fields.Teams = []projects.TeamField{
					projects.TeamFieldID,
					projects.TeamFieldName,
				}
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, teamListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list teams")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list teams"), "failed to list teams")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			// The v1 route sends deletedDate: "" for every live team. This tool streams
			// the raw body, so OptionalDateTime.MarshalJSON never gets to turn the unset
			// value into null, and the published schema types the field as an RFC3339
			// date-time — which the empty string is not.
			body = helpers.NullifyEmptyDates(body, string(projects.TeamFieldDeletedAt))

			linked := helpers.WebLinker(ctx, body, helpers.WebLinkerWithIDPathBuilder("/app/teams"))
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
