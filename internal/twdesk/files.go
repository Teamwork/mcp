package twdesk

import (
	"context"
	"encoding/base64"
	"net/http"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	deskmodels "github.com/teamwork/desksdkgo/models"
	"github.com/teamwork/mcp/v2/pkg/helpers"
	"github.com/teamwork/mcp/v2/pkg/toolsets"
)

// List of methods available in the Teamwork.com MCP service.
//
// The naming convention for methods follows a pattern described here:
// https://github.com/github/github-mcp-server/issues/333
const (
	MethodFileCreate toolsets.Method = "twdesk-create_file"
)

// FileCreate creates a file in Teamwork Desk
func FileCreate(httpClient *http.Client) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodFileCreate),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create Desk File",
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			Description: "Upload file. Attach the returned ID to tickets or messages.",
			InputSchema: &jsonschema.Schema{
				Type:                 "object",
				AdditionalProperties: falseSchema(),
				Properties: map[string]*jsonschema.Schema{
					"name": {
						Type:        "string",
						Description: "The name of the file.",
					},
					"mimeType": {
						Type:        "string",
						Description: "The MIME type of the file.",
					},
					"disposition": {
						Description: "The disposition of the file.",
						AnyOf: []*jsonschema.Schema{
							{
								Type: "string",
								Enum: []any{
									string(deskmodels.DispositionAttachment),
									string(deskmodels.DispositionAttachmentInline),
								},
							},
							{Type: "null"},
						},
					},
					"data": {
						Type:        "string",
						Description: "The content of the file as a base64-encoded string.",
					},
				},
				Required: []string{"name", "mimeType", "data", "disposition"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			client := ClientFromContext(ctx, httpClient)
			arguments, err := helpers.NewToolArguments(request)
			if err != nil {
				return helpers.NewToolResultTextError("%v", err), nil
			}

			filename := arguments.GetString("name", "")
			mimeType := arguments.GetString("mimeType", "application/octet-stream")
			disposition := deskmodels.Disposition(arguments.GetString("disposition", string(deskmodels.DispositionAttachment)))
			fileType := deskmodels.FileTypeAttachment
			file, err := client.Files.Create(ctx, &deskmodels.FileResponse{
				File: deskmodels.File{
					Filename:    &filename,
					MIMEType:    &mimeType,
					Disposition: &disposition,
					Type:        &fileType,
				},
			})
			if err != nil {
				return helpers.HandleAPIError(err, "failed to create file")
			}

			dataStr := arguments.GetString("data", "")
			if dataStr == "" {
				return helpers.NewToolResultTextError("file data (base64 encoded) is required"), nil
			}

			// Not an API failure: the caller supplied malformed base64, so report it
			// as a tool result it can correct rather than as a transport error.
			fileData, err := base64.StdEncoding.DecodeString(dataStr)
			if err != nil {
				return helpers.NewToolResultTextError("failed to decode base64 data: %s", err.Error()), nil
			}

			err = client.Files.Upload(ctx, file, fileData)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to upload file")
			}
			return helpers.NewToolResultText("File created successfully with ID %d", file.File.ID), nil
		},
	}
}
