package twprojects

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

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
	MethodCommentCreate      toolsets.Method = "twprojects-create_comment"
	MethodCommentCreateBatch toolsets.Method = "twprojects-create_comments"
	MethodCommentUpdate      toolsets.Method = "twprojects-update_comment"
	MethodCommentDelete      toolsets.Method = "twprojects-delete_comment"
	MethodCommentGet         toolsets.Method = "twprojects-get_comment"
	MethodCommentList        toolsets.Method = "twprojects-list_comments"
)

var (
	commentGetOutputSchema  *jsonschema.Schema
	commentListOutputSchema *jsonschema.Schema
)

// commentListFields is the attribute set list_comments asks for when the caller
// names none: every attribute the SDK models except htmlBody.
//
// htmlBody is the same content as body a second time, and the larger of the
// two — measured across one real account it came to 130% of the body payload —
// so a list response carried the text twice for no extra meaning. Selecting the
// rest server-side rather than stripping htmlBody from the response means we do
// not pay to transfer it either. get_comment still returns it, and a caller that
// wants it back in a list can name it in `fields`.
//
// Derived from the entity struct rather than restated as constants so an SDK
// upgrade that adds an attribute picks it up here instead of quietly excluding
// it.
var commentListFields = slices.DeleteFunc(
	helpers.SparseFieldNames[projects.CommentField, projects.Comment](),
	func(field projects.CommentField) bool {
		return field == projects.CommentFieldHTMLBody
	},
)

// commentOrdering is the order-by vocabulary of the comments list endpoint.
var commentOrdering = newOrdering("comments",
	projects.CommentOrderByAll,
	projects.CommentOrderByDate,
	projects.CommentOrderByProject,
	projects.CommentOrderByUser,
	projects.CommentOrderByType,
	projects.CommentOrderByID,
)

func init() {
	var err error

	// generate the output schemas only once
	commentGetOutputSchema, err = jsonschema.For[projects.CommentGetResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for CommentGetResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(commentGetOutputSchema)
	commentListOutputSchema, err = jsonschema.For[projects.CommentListResponse](&jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Sprintf("failed to generate JSON schema for CommentListResponse: %v", err))
	}
	helpers.WithMetaWebLinkSchema(commentListOutputSchema)
}

// CommentCreate creates a comment in Teamwork.com.
func CommentCreate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodCommentCreate),
			Description: "Create comment on a task, milestone, notebook, file, or link. To create several, use " +
				"twprojects-create_comments.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Comment",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"object": {
						Type: "object",
						Properties: map[string]*jsonschema.Schema{
							"type": {
								Type:        "string",
								Description: "The type of object to create the comment for.",
								Enum: []any{
									"tasks",
									"milestones",
									"files",
									"notebooks",
									"links",
								},
							},
							"id": {
								Type:        "integer",
								Description: "The ID of the object to create the comment for.",
							},
						},
						Required:    []string{"type", "id"},
						Description: "The object to create the comment for. It can be a tasks, milestones, files or notebooks.",
					},
					"body": {
						Type:        "string",
						Description: "The content of the comment. The content can be added as text or HTML.",
					},
					"content_type": {
						Description: "The content type of the comment. It can be either 'TEXT' or 'HTML'.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Enum: []any{"TEXT", "HTML"}},
							{Type: "null"},
						},
					},
					"notify_current_user": {
						Description: "Whether the current user should be notified about the new comment.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"notify":              helpers.NotifySchema("Who to notify of the new comment.", true),
					"attachment_refs":     attachmentRefsSchema("comment"),
					"attachment_file_ids": legacyAttachmentFileIDsSchema("comment"),
				}, "comment", "on a private item", false),
				Required: []string{"object", "body"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			commentCreateRequest, toolResult := parseCommentCreateArguments(arguments)
			if toolResult != nil {
				return toolResult, nil
			}

			comment, err := projects.CommentCreate(ctx, engine, commentCreateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create comment")
			}
			return helpers.NewToolResultText("Comment created successfully with ID %d", comment.ID), nil
		},
	}
}

// parseCommentCreateArguments binds the create_comment parameters, shared with
// create_comments.
func parseCommentCreateArguments(arguments map[string]any) (projects.CommentCreateRequest, *mcp.CallToolResult) {
	var commentCreateRequest projects.CommentCreateRequest

	err := helpers.ParamGroup(arguments,
		helpers.RequiredParam(&commentCreateRequest.Body, "body"),
		helpers.OptionalPointerParam(&commentCreateRequest.ContentType, "content_type"),
		helpers.OptionalPointerParam(&commentCreateRequest.NotifyCurrentUser, "notify_current_user"),
	)
	if err != nil {
		return commentCreateRequest, helpers.NewToolResultTextError("invalid parameters: %s", err.Error())
	}

	refs, toolResult := parseAttachmentRefs(arguments)
	if toolResult != nil {
		return commentCreateRequest, toolResult
	}
	commentCreateRequest.PendingFileAttachments = refs

	fileIDs, toolResult := parseAttachmentFileIDs(arguments)
	if toolResult != nil {
		return commentCreateRequest, toolResult
	}
	commentCreateRequest.FileIDs = fileIDs

	notifyChosen, notifiers, toolResult := parseNotify(arguments, true)
	if toolResult != nil {
		return commentCreateRequest, toolResult
	}
	switch notifyChosen {
	case notifyChoiceAll:
		commentCreateRequest.Notify = projects.NewCommentNotifyAll()
	case notifyChoiceGroup:
		commentCreateRequest.Notify = projects.NewCommentNotifyGroup(*notifiers)
	case notifyChoiceNone:
		// leave Notify unset: the API sends no notifications
	default:
		commentCreateRequest.Notify = projects.NewCommentNotifyFollowers()
	}

	private, privateTo, toolResult := parseLegacyPrivacy(arguments)
	if toolResult != nil {
		return commentCreateRequest, toolResult
	}
	commentCreateRequest.Private, commentCreateRequest.GrantAccessTo = private, privateTo

	var objectType string
	var objectID int64
	object, ok := arguments["object"]
	if !ok {
		return commentCreateRequest, helpers.NewToolResultTextError("missing required parameter: object")
	}
	objectMap, ok := object.(map[string]any)
	if !ok {
		return commentCreateRequest, helpers.NewToolResultTextError("invalid object: expected an object, got %T", object)
	} else if objectMap == nil {
		return commentCreateRequest, helpers.NewToolResultTextError("object cannot be nil")
	}
	err = helpers.ParamGroup(objectMap,
		helpers.RequiredParam(&objectType, "type"),
		helpers.RequiredNumericParam(&objectID, "id"),
	)
	if err != nil {
		return commentCreateRequest, helpers.NewToolResultTextError("invalid object: %s", err.Error())
	}

	switch strings.ToLower(objectType) {
	case "tasks":
		commentCreateRequest.Path.TaskID = objectID
	case "milestones":
		commentCreateRequest.Path.MilestoneID = objectID
	case "files":
		commentCreateRequest.Path.FileVersionID = objectID
	case "notebooks":
		commentCreateRequest.Path.NotebookID = objectID
	case "links":
		commentCreateRequest.Path.LinkID = objectID
	default:
		return commentCreateRequest, helpers.NewToolResultTextError("invalid object type: %s", objectType)
	}
	return commentCreateRequest, nil
}

// commentObjectLabel names the record a comment is created on.
func commentObjectLabel(path projects.CommentCreateRequestPath) string {
	switch {
	case path.TaskID > 0:
		return fmt.Sprintf("task %d", path.TaskID)
	case path.MilestoneID > 0:
		return fmt.Sprintf("milestone %d", path.MilestoneID)
	case path.FileVersionID > 0:
		return fmt.Sprintf("file %d", path.FileVersionID)
	case path.NotebookID > 0:
		return fmt.Sprintf("notebook %d", path.NotebookID)
	default:
		return fmt.Sprintf("link %d", path.LinkID)
	}
}

// CommentCreateBatch creates many comments in one call. The API has no bulk
// comment create, so it fans out one create per comment.
func CommentCreateBatch(engine *twapi.Engine) toolsets.ToolWrapper {
	// Attachments are rare in bulk and not worth their schema's tokens.
	dropped := []string{"attachment_refs", "attachment_file_ids"}
	itemSchema := batchItemSchema(CommentCreate(engine).Tool.InputSchema, dropped...)
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodCommentCreateBatch),
			Description: "Create many comments in one call, each on its own task, milestone, notebook, file or " +
				"link. Use instead of calling twprojects-create_comment in a loop. Each comment emails every " +
				"follower of its record unless its item sets notify to false. Items are validated first and " +
				"nothing is created if one is invalid; after that each item succeeds or fails on its own, and the " +
				"result lists the new comment ID of each item and the error of each failure.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Comments",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"comments": {
						Type:        "array",
						Items:       itemSchema,
						MinItems:    new(1),
						MaxItems:    new(batchMaxItems),
						Description: "The comments to create, each with the parameters of twprojects-create_comment.",
					},
				},
				Required: []string{"comments"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			items, toolResult := batchItems(arguments, "comments", batchMaxItems)
			if toolResult != nil {
				return toolResult, nil
			}

			requests := make([]projects.CommentCreateRequest, len(items))
			labels := make([]string, len(items))
			var invalid []string
			for i, item := range items {
				toolResult := rejectDroppedParams(item, dropped...)
				var req projects.CommentCreateRequest
				if toolResult == nil {
					req, toolResult = parseCommentCreateArguments(item)
				}
				if toolResult != nil {
					invalid = append(invalid, fmt.Sprintf("item %d: %s", i+1, toolResultText(toolResult)))
					continue
				}
				requests[i] = req
				labels[i] = fmt.Sprintf("item %d on %s", i+1, commentObjectLabel(req.Path))
			}
			if len(invalid) > 0 {
				return batchInvalidItems(invalid), nil
			}

			ids := make([]string, len(requests))
			errs := runBatch(ctx, len(requests), batchConcurrency, func(ctx context.Context, i int) error {
				response, err := projects.CommentCreate(ctx, engine, requests[i])
				if err != nil {
					return err
				}
				ids[i] = fmt.Sprintf("comment %d", response.ID)
				return nil
			})
			return batchReport("Created", "comments",
				"check with "+string(MethodCommentList)+" before sending them again", labels, ids, errs), nil
		},
	}
}

// CommentUpdate updates a comment in Teamwork.com.
func CommentUpdate(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodCommentUpdate),
			Description: "Update comment.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Update Comment",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: withPrivacySchemas(map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the comment to update.",
					},
					"body": {
						Type:        "string",
						Description: "The content of the comment. The content can be added as text or HTML.",
					},
					"content_type": {
						Description: "The content type of the comment. It can be either 'TEXT' or 'HTML'.",
						AnyOf: []*jsonschema.Schema{
							{Type: "string", Enum: []any{"TEXT", "HTML"}},
							{Type: "null"},
						},
					},
					"notify_current_user": {
						Description: "Whether the current user should be notified about the comment change.",
						AnyOf: []*jsonschema.Schema{
							{Type: "boolean"},
							{Type: "null"},
						},
					},
					"notify":              helpers.NotifySchema("Who to notify of the comment change.", true),
					"attachment_refs":     attachmentRefsSchema("comment"),
					"attachment_file_ids": legacyAttachmentFileIDsSchema("comment"),
				}, "comment", "on a private item", true),
				Required: []string{"id", "body"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var commentUpdateRequest projects.CommentUpdateRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&commentUpdateRequest.Path.ID, "id"),
				helpers.RequiredParam(&commentUpdateRequest.Body, "body"),
				helpers.OptionalPointerParam(&commentUpdateRequest.ContentType, "content_type"),
				helpers.OptionalPointerParam(&commentUpdateRequest.NotifyCurrentUser, "notify_current_user"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			refs, toolResult := parseAttachmentRefs(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			commentUpdateRequest.PendingFileAttachments = refs

			fileIDs, toolResult := parseAttachmentFileIDs(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			commentUpdateRequest.FileIDs = fileIDs

			notifyChosen, notifiers, toolResult := parseNotify(arguments, true)
			if toolResult != nil {
				return toolResult, nil
			}
			switch notifyChosen {
			case notifyChoiceAll:
				commentUpdateRequest.Notify = projects.NewCommentNotifyAll()
			case notifyChoiceGroup:
				commentUpdateRequest.Notify = projects.NewCommentNotifyGroup(*notifiers)
			case notifyChoiceNone:
				// leave Notify unset: the API sends no notifications
			default:
				commentUpdateRequest.Notify = projects.NewCommentNotifyFollowers()
			}

			private, privateTo, toolResult := parseLegacyPrivacy(arguments)
			if toolResult != nil {
				return toolResult, nil
			}
			commentUpdateRequest.Private, commentUpdateRequest.GrantAccessTo = private, privateTo

			_, err = projects.CommentUpdate(ctx, engine, commentUpdateRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to update comment")
			}
			return helpers.NewToolResultText("Comment updated successfully"), nil
		},
	}
}

// CommentDelete deletes a comment in Teamwork.com.
func CommentDelete(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodCommentDelete),
			Description: "Delete comment.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete Comment",
				DestructiveHint: new(true),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the comment to delete.",
					},
				},
				Required: []string{"id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var commentDeleteRequest projects.CommentDeleteRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&commentDeleteRequest.Path.ID, "id"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			_, err = projects.CommentDelete(ctx, engine, commentDeleteRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to delete comment")
			}
			return helpers.NewToolResultText("Comment deleted successfully"), nil
		},
	}
}

// CommentGet retrieves a comment in Teamwork.com.
func CommentGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name:        string(MethodCommentGet),
			Description: "Get comment.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Comment",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"id": {
						Type:        "integer",
						Description: "The ID of the comment to get.",
					},
					"fields": helpers.FieldsSchema[projects.Comment]("comment"),
				},
				Required: []string{"id"},
			},
			OutputSchema: helpers.WithOptionalFields(commentGetOutputSchema),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var commentGetRequest projects.CommentGetRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&commentGetRequest.Path.ID, "id"),
				helpers.OptionalFieldsParam[projects.Comment](&commentGetRequest.Fields.Comment, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if len(commentGetRequest.Fields.Comment) > 0 {
				return helpers.NewRawToolResult(ctx, engine, commentGetRequest, "failed to get comment",
					commentPathBuilder,
				)
			}

			comment, err := projects.CommentGet(ctx, engine, commentGetRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get comment")
			}

			encoded, err := json.Marshal(comment)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{
						Text: string(helpers.WebLinker(ctx, encoded, commentPathBuilder)),
					},
				},
				StructuredContent: helpers.StructuredWebLinker(ctx, comment, commentPathBuilder),
			}, nil
		},
	}
}

// CommentList lists comments in Teamwork.com.
func CommentList(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodCommentList),
			Description: "List comments. Scope by one of task_id, milestone_id, notebook_id, link_id, or file_version_id; " +
				"omit all for site-wide. Comment bodies are truncated at " + strconv.Itoa(contentTruncationLimit) +
				" characters and marked where they are cut; use " + string(MethodCommentGet) + " for the full text.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Comments",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"task_id": {
						Description: "The ID of the task to retrieve comments for. Provide this to scope comments to a task.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"milestone_id": {
						Description: "The ID of the milestone to retrieve comments for. Provide this to scope comments to a milestone.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"notebook_id": {
						Description: "The ID of the notebook to retrieve comments for. Provide this to scope comments to a notebook.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"link_id": {
						Description: "The ID of the link to retrieve comments for. Provide this to scope comments to a link.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"user_ids": {
						Description: "A list of user IDs to filter comments by",
						AnyOf: []*jsonschema.Schema{
							{Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
							{Type: "null"},
						},
					},
					"file_version_id": {
						Description: "The ID of the file version to retrieve comments for. Each file can have multiple versions, " +
							"and comments can be associated with specific versions.",
						AnyOf: []*jsonschema.Schema{
							{Type: "integer"},
							{Type: "null"},
						},
					},
					"search_term": helpers.SearchTermSchema("comments", "name"),
					"updated_after": updatedAfterSchema(
						"Only include comments edited strictly after this moment; the boundary itself does " +
							"not match. Defaults to the last 3 months.",
					),
					"order_by":   commentOrdering.orderBySchema(),
					"order_mode": orderModeSchema(),
					"page":       helpers.PageSchema(),
					"page_size":  helpers.PageSizeSchema(),
					"verbose":    helpers.VerboseSchema(),
					"count_only": helpers.CountOnlySchema("comments"),
					"fields":     helpers.FieldsSchema[projects.Comment]("comment"),
				},
				Required: []string{},
			},
			OutputSchema: helpers.WithCountOnlySchema(helpers.WithOptionalFields(commentListOutputSchema)),
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var commentListRequest projects.CommentListRequest

			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			verbose := true
			var countOnly bool
			err := helpers.ParamGroup(arguments,
				helpers.OptionalNumericParam(&commentListRequest.Path.TaskID, "task_id"),
				helpers.OptionalNumericParam(&commentListRequest.Path.MilestoneID, "milestone_id"),
				helpers.OptionalNumericParam(&commentListRequest.Path.NotebookID, "notebook_id"),
				helpers.OptionalNumericParam(&commentListRequest.Path.LinkID, "link_id"),
				helpers.OptionalNumericParam(&commentListRequest.Path.FileVersionID, "file_version_id"),
				helpers.OptionalNumericListParam(&commentListRequest.Filters.UserIDs, "user_ids"),
				helpers.OptionalParam(&commentListRequest.Filters.SearchTerm, "search_term"),
				helpers.OptionalTimeParam(&commentListRequest.Filters.UpdatedAfter, "updated_after",
					helpers.NotBefore(updatedAfterEpoch)),
				commentOrdering.param(&commentListRequest.Filters.OrderBy, &commentListRequest.Filters.OrderMode),
				helpers.OptionalNumericParam(&commentListRequest.Filters.Page, "page"),
				helpers.OptionalNumericParam(&commentListRequest.Filters.PageSize, "page_size"),
				helpers.OptionalParam(&verbose, "verbose"),
				helpers.OptionalParam(&countOnly, "count_only"),
				helpers.OptionalFieldsParam[projects.Comment](&commentListRequest.Filters.Fields.Comments, "fields"),
			)
			if err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			if commentListRequest.Filters.UpdatedAfter.IsZero() {
				// default to last 3 months to improve performance
				commentListRequest.Filters.UpdatedAfter = time.Now().AddDate(0, -3, 0)
			}

			switch {
			case len(commentListRequest.Filters.Fields.Comments) > 0:
				// an explicit selection wins over both defaults below
			case !verbose:
				commentListRequest.Filters.Fields.Comments = []projects.CommentField{
					projects.CommentFieldID,
				}
			default:
				commentListRequest.Filters.Fields.Comments = commentListFields
			}

			if countOnly {
				return helpers.NewCountToolResult(ctx, engine, commentListRequest, "failed to count comments")
			}

			resp, err := twapi.ExecuteRaw(ctx, engine, commentListRequest)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to list comments")
			}
			defer func() {
				_ = resp.Body.Close()
			}()
			if resp.StatusCode != http.StatusOK {
				return helpers.HandleAPIError(twapi.NewHTTPError(resp, "failed to list comments"), "failed to list comments")
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, fmt.Errorf("failed to read response body: %w", err)
			}

			linked := helpers.WebLinker(ctx, truncateCommentBodies(body), commentPathBuilder)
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

// truncateCommentBodies caps every comment body in a raw list_comments
// response, even when the caller named body in `fields`. Anything unexpected
// leaves the payload untouched: returning the response whole beats failing a
// read the API already answered.
func truncateCommentBodies(data []byte) []byte {
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return data
	}
	comments, ok := decoded["comments"].([]any)
	if !ok {
		return data
	}

	var truncated bool
	for _, item := range comments {
		comment, ok := item.(map[string]any)
		if !ok {
			continue
		}
		body, ok := comment["body"].(string)
		if !ok {
			continue
		}
		short, ok := truncateContent(body, MethodCommentGet, comment["id"])
		if !ok {
			continue
		}
		comment["body"] = short
		truncated = true
	}
	if !truncated {
		return data
	}

	encoded, err := json.Marshal(decoded)
	if err != nil {
		return data
	}
	return encoded
}

func commentPathBuilder(object map[string]any) string {
	id := object["id"]
	var relatedObjectType, relatedObjectID any
	if relatedObject, ok := object["object"]; ok {
		if relatedMap, ok := relatedObject.(map[string]any); ok {
			relatedObjectType = relatedMap["type"]
			relatedObjectID = relatedMap["id"]
		}
	}
	if id == nil || relatedObjectType == nil {
		return ""
	}
	if id == reflect.Zero(reflect.TypeOf(id)).Interface() {
		return ""
	}
	if numeric, ok := id.(float64); ok && math.Trunc(numeric) == numeric {
		id = int64(numeric)
	}
	if relatedObjectType == reflect.Zero(reflect.TypeOf(relatedObjectType)).Interface() {
		return ""
	}
	if relatedObjectID == reflect.Zero(reflect.TypeOf(relatedObjectID)).Interface() {
		return ""
	}
	if numeric, ok := relatedObjectID.(float64); ok && math.Trunc(numeric) == numeric {
		relatedObjectID = int64(numeric)
	}
	return fmt.Sprintf("/#%v/%v?c=%v", relatedObjectType, relatedObjectID, id)
}
