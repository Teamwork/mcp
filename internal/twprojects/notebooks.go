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
	MethodNotebookCreate toolsets.Method = "twprojects-create_notebook"
	MethodNotebookUpdate toolsets.Method = "twprojects-update_notebook"
	MethodNotebookDelete toolsets.Method = "twprojects-delete_notebook"
	MethodNotebookGet    toolsets.Method = "twprojects-get_notebook"
	MethodNotebookList   toolsets.Method = "twprojects-list_notebooks"
)

var (
	notebookGetOutputSchema  *jsonschema.Schema
	notebookListOutputSchema *jsonschema.Schema
)

// notebookOrdering is the order-by vocabulary of the notebooks list endpoint.
var notebookOrdering = newOrdering("notebooks",
	projects.NotebookOrderByName,
	projects.NotebookOrderByProject,
	projects.NotebookOrderByDateCreated,
	projects.NotebookOrderByDateUpdated,
	projects.NotebookOrderByCategory,
	projects.NotebookOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	notebookGetOutputSchema, err = jsonschema.For[projects.NotebookGetResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for NotebookGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(notebookGetOutputSchema)
	notebookListOutputSchema, err = jsonschema.For[projects.NotebookListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for NotebookListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(notebookListOutputSchema)
}

// NotebookCreate creates a notebook in Teamwork.com.
func NotebookCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodNotebookCreate),
			Description: "Create notebook in a project.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Notebook",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"name": {
						Type:        "string",
						Description: "The name of the notebook.",
					},
					"project_id": {
						Type:        "integer",
						Description: "The ID of the project to create the notebook in.",
					},
					"description": {
						Description: "A description of the notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"contents": {
						Type:        "string",
						Description: "The contents of the notebook.",
					},
					"type": {
						Type:        "string",
						Description: "The type of the notebook.",
						Enum:        []any{"MARKDOWN", "HTML"},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("notebook"),
				}, "notebook", "", false),
				Required: []string{"name", "project_id", "contents", "type"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var notebookCreateRequest projects.NotebookCreateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&notebookCreateRequest.Path.ProjectID, "project_id"),
				helpers.RequiredParam(&notebookCreateRequest.Name, "name"),
				helpers.OptionalPointerParam(&notebookCreateRequest.Description, "description"),
				helpers.RequiredParam(&notebookCreateRequest.Contents, "contents"),
				helpers.RequiredParam(&notebookCreateRequest.Type, "type",
					helpers.RestrictValues(
						projects.NotebookTypeMarkdown,
						projects.NotebookTypeHTML,
					),
				),
				helpers.OptionalNumericListParam(&notebookCreateRequest.TagIDs, "tag_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			private, privateTo, toolResult := parseV3Privacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			notebookCreateRequest.Private, notebookCreateRequest.GrantAccessTo = private, privateTo

			notebookResponse, err := projects.NotebookCreate(ctx, engine, notebookCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create notebook")
			}
			return helpers.NewToolResultText("Notebook created successfully with ID %d", notebookResponse.Notebook.ID), nil
		},
	}
}

// NotebookUpdate updates a notebook in Teamwork.com.
func NotebookUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodNotebookUpdate),
			Description: "Update notebook.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Notebook",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the notebook to update.",
					},
					"name": {
						Description: "The name of the notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "A description of the notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"contents": {
						Description: "The contents of the notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"type": {
						Description: "The type of the notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Enum: []any{"MARKDOWN", "HTML"}},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("notebook"),
				}, "notebook", "", true),
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var notebookUpdateRequest projects.NotebookUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&notebookUpdateRequest.Path.ID, "id"),
				helpers.OptionalPointerParam(&notebookUpdateRequest.Name, "name"),
				helpers.OptionalPointerParam(&notebookUpdateRequest.Description, "description"),
				helpers.OptionalPointerParam(&notebookUpdateRequest.Contents, "contents"),
				helpers.OptionalPointerParam(&notebookUpdateRequest.Type, "type",
					helpers.RestrictValues(
						projects.NotebookTypeMarkdown,
						projects.NotebookTypeHTML,
					),
				),
				helpers.OptionalNumericListParam(&notebookUpdateRequest.TagIDs, "tag_ids"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			private, privateTo, toolResult := parseV3Privacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			notebookUpdateRequest.Private, notebookUpdateRequest.GrantAccessTo = private, privateTo

			_, err = projects.NotebookUpdate(ctx, engine, notebookUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update notebook")
			}
			return helpers.NewToolResultText("Notebook updated successfully"), nil
		},
	}
}

// NotebookDelete deletes a notebook in Teamwork.com.
func NotebookDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodNotebookDelete),
			Description: "Delete notebook.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Notebook",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the notebook to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var notebookDeleteRequest projects.NotebookDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&notebookDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.NotebookDelete(ctx, engine, notebookDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete notebook")
			}
			return helpers.NewToolResultText("Notebook deleted successfully"), nil
		},
	}
}

// NotebookGet retrieves a notebook in Teamwork.com.
func NotebookGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodNotebookGet),
			Description: "Get notebook.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Notebook",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the notebook to get.",
					},
					"fields": helpers.FieldsSchema[projects.Notebook]("notebook"),
				},
				Required: []string{"id"},
			},
			OutputSchema: helpers.WithOptionalFields(notebookGetOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var notebookGetRequest projects.NotebookGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&notebookGetRequest.Path.ID, "id"),
				helpers.OptionalFieldsParam[projects.Notebook](&notebookGetRequest.Fields.Notebook, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if len(notebookGetRequest.Fields.Notebook) > 0 {
				return helpers.NewRawToolResult(ctx, engine, notebookGetRequest, "failed to get notebook",
					helpers.WebLinkerWithIDPathBuilder("/app/notebooks"),
				)
			}

			notebook, err := projects.NotebookGet(ctx, engine, notebookGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get notebook")
			}

			encoded, err := json.Marshal(notebook)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded,
							helpers.WebLinkerWithIDPathBuilder("/app/notebooks"),
						)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, notebook,
					helpers.WebLinkerWithIDPathBuilder("/app/notebooks"),
				),
			}, nil
		},
	}
}

// NotebookList lists notebooks in Teamwork.com.
func NotebookList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodNotebookList),
			Description: "List notebooks.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Notebooks",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"project_ids": {
						Description: "Filter notebooks by project.",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"search_term": {
						Description: "A search term to filter notebooks by name or description. " +
							"The notebook will be selected if each word of the term matches the notebook name or description, not " +
							"requiring that the word matches are in the same field.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"tag_ids":        helpers.TagIDsFilterSchema("notebooks"),
					"match_all_tags": helpers.MatchAllTagsSchema(),
					"include_contents": {
						Description: "If true, include notebook contents in the response.",
						Default:     json.RawMessage(`true`),
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"order_by":   notebookOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("notebooks"),
					"fields":     helpers.FieldsSchema[projects.Notebook]("notebook"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(helpers.WithOptionalFields(notebookListOutputSchema)),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var notebookListRequest projects.NotebookListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericListParam(&notebookListRequest.Filters.ProjectIDs, "project_ids"),
				helpers.OptionalParam(&notebookListRequest.Filters.SearchTerm, "search_term"),
				helpers.OptionalNumericListParam(&notebookListRequest.Filters.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&notebookListRequest.Filters.MatchAllTags, "match_all_tags"),
				helpers.OptionalPointerParam(&notebookListRequest.Filters.IncludeContents, "include_contents"),
				notebookOrdering.param(&notebookListRequest.Filters.OrderBy, &notebookListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&notebookListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&notebookListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Notebook](&notebookListRequest.Filters.Fields.Notebooks, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if !verbose && len(notebookListRequest.Filters.Fields.Notebooks) == 0 {
				notebookListRequest.Filters.Fields.Notebooks = []projects.NotebookField{
					projects.NotebookFieldID,
					projects.NotebookFieldName,
				}
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, notebookListRequest, "failed to count notebooks")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, notebookListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list notebooks")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list notebooks"), "failed to list notebooks")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			linked := helpers.WebLinker(ctx, body, helpers.WebLinkerWithIDPathBuilder("/app/notebooks"))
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
