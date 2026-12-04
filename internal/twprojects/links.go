package twprojects

import (
	"context"
	"encoding/json"
	"errors"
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
	MethodLinkCreate toolsets.Method = "twprojects-create_link"
	MethodLinkUpdate toolsets.Method = "twprojects-update_link"
	MethodLinkDelete toolsets.Method = "twprojects-delete_link"
	MethodLinkGet    toolsets.Method = "twprojects-get_link"
	MethodLinkList   toolsets.Method = "twprojects-list_links"
)

var (
	linkGetOutputSchema  *jsonschema.Schema
	linkListOutputSchema *jsonschema.Schema
)

func init() {
	var err error

	// generate the output schemas only once
	linkGetOutputSchema, err = jsonschema.For[projects.LinkGetResponse](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[projects.LegacyNumber](): {
				Type:        "string",
				Description: "A numeric value that is returned as a string.",
			},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for LinkGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(linkGetOutputSchema)
	linkListOutputSchema, err = jsonschema.For[projects.LinkListResponse](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[projects.LegacyNumber](): {
				Type:        "string",
				Description: "A numeric value that is returned as a string.",
			},
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for LinkListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(linkListOutputSchema)
}

// LinkCreate creates a link in Teamwork.com.
func LinkCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodLinkCreate),
			Description: "Create link.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Link",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"code": {
						Type:        "string",
						Description: "The URL of the link. This is the actual web address that the link points to.",
					},
					"project_id": {
						Type:        "integer",
						Description: "The ID of the project to create the link in.",
					},
					"title": {
						Description: "The title of the link, which provides a brief summary of the purpose of the link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "The description of the link. Longer text that provides detailed information about the link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("link"),
					"notify_current_user": {
						Description: "Whether the current user should be notified about the new link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"notify": helpers.QuietNotifySchema("Who to notify of the new link."),
				}, "link", "", false),
				Required: []string{"project_id", "code"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var linkCreateRequest projects.LinkCreateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&linkCreateRequest.Path.ProjectID, "project_id"),
				helpers.RequiredParam(&linkCreateRequest.Code, "code"),
				helpers.OptionalPointerParam(&linkCreateRequest.Title, "title"),
				helpers.OptionalPointerParam(&linkCreateRequest.Description, "description"),
				helpers.OptionalCustomNumericListParam(&linkCreateRequest.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&linkCreateRequest.NotifyCurrentUser, "notify_current_user"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			notifyChosen, notifiers, toolResult := parseNotify(arguments, false)
			if toolResult != nil {
				return toolResult, nil
			}
			switch notifyChosen {
			case notifyChoiceGroup:
				linkCreateRequest.Notify = projects.NewLinkNotifyGroup(*notifiers)
			case notifyChoiceAll:
				linkCreateRequest.Notify = projects.NewLinkNotifyAll()
			default:
				// leave Notify unset: the API sends no notifications
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			linkCreateRequest.Private, linkCreateRequest.GrantAccessTo = private, privateTo

			link, err := projects.LinkCreate(ctx, engine, linkCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create link")
			}
			return helpers.NewToolResultText("Link created successfully with ID %d", link.ID), nil
		},
	}
}

// LinkUpdate updates a link in Teamwork.com.
func LinkUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodLinkUpdate),
			Description: "Update link.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Link",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the link to update.",
					},
					"code": {
						Description: "The URL of the link. This is the actual web address that the link points to.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"title": {
						Description: "The title of the link, which provides a brief summary of the purpose of the link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"description": {
						Description: "The description of the link. Longer text that provides detailed information about the link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"tag_ids": helpers.TagIDsAssociateSchema("link"),
					"notify_current_user": {
						Description: "Whether the current user should be notified about the new link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"notify": helpers.QuietNotifySchema("Who to notify of the link update."),
				}, "link", "", true),
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var linkUpdateRequest projects.LinkUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&linkUpdateRequest.Path.ID, "id"),
				helpers.OptionalPointerParam(&linkUpdateRequest.Code, "code"),
				helpers.OptionalPointerParam(&linkUpdateRequest.Title, "title"),
				helpers.OptionalPointerParam(&linkUpdateRequest.Description, "description"),
				helpers.OptionalCustomNumericListParam(&linkUpdateRequest.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&linkUpdateRequest.NotifyCurrentUser, "notify_current_user"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			notifyChosen, notifiers, toolResult := parseNotify(arguments, false)
			if toolResult != nil {
				return toolResult, nil
			}
			switch notifyChosen {
			case notifyChoiceGroup:
				linkUpdateRequest.Notify = projects.NewLinkNotifyGroup(*notifiers)
			case notifyChoiceAll:
				linkUpdateRequest.Notify = projects.NewLinkNotifyAll()
			default:
				// leave Notify unset: the API sends no notifications
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			linkUpdateRequest.Private, linkUpdateRequest.GrantAccessTo = private, privateTo
			if err := keepLinkAccessList(ctx, engine, &linkUpdateRequest); errors.Is(err, errEmptyLinkAccessList) {
				return helpers.NewToolResultTextError("the link is private with an empty access list, and this " +
					"update would give it to the site owner's company. Nothing was changed. Pass private with " +
					"private_to to set who can see it, or private false to make it public."), nil
			} else if err != nil {
				return helpers.HandleAPIError(err, "failed to read the link's privacy")
			}

			_, err = projects.LinkUpdate(ctx, engine, linkUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update link")
			}
			return helpers.NewToolResultText("Link updated successfully"), nil
		},
	}
}

// LinkDelete deletes a link in Teamwork.com.
func LinkDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodLinkDelete),
			Description: "Delete link.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Link",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the link to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var linkDeleteRequest projects.LinkDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&linkDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.LinkDelete(ctx, engine, linkDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete link")
			}
			return helpers.NewToolResultText("Link deleted successfully"), nil
		},
	}
}

// LinkGet retrieves a link in Teamwork.com.
func LinkGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodLinkGet),
			Description: "Get link.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Link",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the link to get.",
					},
				},
				Required: []string{"id"},
			},
			OutputSchema: linkGetOutputSchema,
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var linkGetRequest projects.LinkGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&linkGetRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			link, err := projects.LinkGet(ctx, engine, linkGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get link")
			}

			encoded, err := json.Marshal(link)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded,
							helpers.WebLinkerWithIDPathBuilder("/app/links"),
						)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, link,
					helpers.WebLinkerWithIDPathBuilder("/app/links"),
				),
			}, nil
		},
	}
}

// LinkList lists links in Teamwork.com.
func LinkList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodLinkList),
			Description: "List links.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Links",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"search_term": {
						Description: "A search term to filter links by title or description. " +
							"Each word from the search term is used to match against the link title or description. " +
							"The link will be selected if each word of the term matches the link title or description, not " +
							"requiring that the word matches are in the same field.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string"},
							{Type: "null"},
						},
					},
					"project_id": {
						Description: "The ID of the project to filter links by.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"tag_ids":        helpers.TagIDsFilterSchema("links"),
					"match_all_tags": helpers.MatchAllTagsSchema(),
					"page":           helpers.PageSchema(),
					"page_size":      helpers.PageSizeSchema(),
					"verbose":        helpers.VerboseSchema(),
					"fields":         helpers.FieldsSchema[projects.Link]("link"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithOptionalFields(linkListOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var linkListRequest projects.LinkListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			err := helpers.ParamGroup(arguments,
				helpers.OptionalParam(&linkListRequest.Filters.SearchTerm, "search_term"),
				helpers.OptionalNumericParam(&linkListRequest.Filters.ProjectID, "project_id"),
				helpers.OptionalNumericListParam(&linkListRequest.Filters.TagIDs, "tag_ids"),
				helpers.OptionalPointerParam(&linkListRequest.Filters.MatchAllTags, "match_all_tags"),
				helpers.OptionalNumericParam(&linkListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&linkListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalFieldsParam[projects.Link](&linkListRequest.Filters.Fields.Links, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if !verbose && len(linkListRequest.Filters.Fields.Links) == 0 {
				linkListRequest.Filters.Fields.Links = []projects.LinkField{
					projects.LinkFieldID,
					projects.LinkFieldTitle,
				}
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, linkListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list links")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list links"), "failed to list links")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			linked := helpers.WebLinker(ctx, body, helpers.WebLinkerWithIDPathBuilder("/app/links"))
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
