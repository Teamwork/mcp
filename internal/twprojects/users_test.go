package twprojects_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/mcp/v2/internal/testutil"
	"github.com/teamwork/mcp/v2/internal/twprojects"
	"github.com/teamwork/mcp/v2/pkg/helpers"
	pkgtestutil "github.com/teamwork/mcp/v2/pkg/testutil"
	"github.com/teamwork/mcp/v2/pkg/twctx"
)

func TestUserCreate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusCreated, []byte(`{"id":"123"}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserCreate.String(), map[string]any{
		"name":       "Example",
		"first_name": "First",
		"last_name":  "Last",
		"title":      "Mr.",
		"email":      "example@test.com",
		"admin":      true,
		"type":       "account",
		"company_id": float64(456),
	})
}

func TestUserUpdate(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserUpdate.String(), map[string]any{
		"id":         float64(123),
		"name":       "Example",
		"first_name": "First",
		"last_name":  "Last",
		"title":      "Mr.",
		"email":      "example@test.com",
		"admin":      true,
		"type":       "account",
		"company_id": float64(456),
	})
}

// TestUserUpdateSendInviteReachesTheWire pins send_invite on the request body,
// since the mock answers the same body either way.
func TestUserUpdateSendInviteReachesTheWire(t *testing.T) {
	tests := []struct {
		name       string
		sendInvite any
		want       string
	}{
		{name: "omitted", want: ""},
		{name: "true", sendInvite: true, want: "true"},
		{name: "false", sendInvite: false, want: "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, body := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
			args := map[string]any{"id": float64(123), "type": "collaborator"}
			if tt.sendInvite != nil {
				args["send_invite"] = tt.sendInvite
			}
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserUpdate.String(), args)

			var payload struct {
				Person map[string]json.RawMessage `json:"person"`
			}
			if err := json.Unmarshal(*body, &payload); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if got := string(payload.Person["sendInvite"]); got != tt.want {
				t.Errorf("sendInvite = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestUserTypeIsPublished pins the type vocabulary on every user write tool:
// the description is what tells a model that a contact is never invited.
func TestUserTypeIsPublished(t *testing.T) {
	engine := pkgtestutil.EngineMock(http.StatusOK, []byte(`{}`))
	batch := twprojects.UserCreateBatch(engine).Tool.InputSchema.(*jsonschema.Schema)
	schemas := map[string]*jsonschema.Schema{
		"create_user":  twprojects.UserCreate(engine).Tool.InputSchema.(*jsonschema.Schema),
		"create_users": batch.Properties["users"].Items,
		"update_user":  twprojects.UserUpdate(engine).Tool.InputSchema.(*jsonschema.Schema),
	}
	want := []any{"account", "collaborator", "contact"}
	for name, schema := range schemas {
		property := schema.Properties["type"]
		if property == nil {
			t.Errorf("%s: no type parameter", name)
			continue
		}
		if !reflect.DeepEqual(property.Enum, want) {
			t.Errorf("%s: type enum = %v, want %v", name, property.Enum, want)
		}
		if !strings.Contains(property.Description, "never sent an invitation") {
			t.Errorf("%s: type description does not say contacts are never invited", name)
		}
	}
}

// TestUserWriteNullsAreDropped pins that a null type or send_invite passes
// validation and reaches the wire as if omitted, though neither schema has a
// null branch.
func TestUserWriteNullsAreDropped(t *testing.T) {
	t.Run("create_user", func(t *testing.T) {
		mcpServer, body := mcpServerMockWithRequestBody(t, http.StatusCreated, []byte(`{"id":"123"}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserCreate.String(), map[string]any{
			"first_name": "John", "last_name": "Doe", "email": "john@example.com", "type": nil,
		})
		person := decodeUserWriteBody(t, *body)
		if _, ok := person["user-type"]; ok {
			t.Errorf("expected user-type to be omitted, got body %s", *body)
		}
	})

	t.Run("update_user", func(t *testing.T) {
		mcpServer, body := mcpServerMockWithRequestBody(t, http.StatusOK, []byte(`{}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserUpdate.String(), map[string]any{
			"id": float64(123), "first_name": "John", "type": nil, "send_invite": nil,
		})
		person := decodeUserWriteBody(t, *body)
		for _, key := range []string{"user-type", "sendInvite"} {
			if _, ok := person[key]; ok {
				t.Errorf("expected %s to be omitted, got body %s", key, *body)
			}
		}
	})

	t.Run("create_users", func(t *testing.T) {
		mcpServer, recorded := mcpServerRecordingMock(t, nil, http.StatusCreated, []byte(`{"people":[{"id":101}]}`))
		testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserCreateBatch.String(), map[string]any{
			"send_invite": nil,
			"users": []any{
				map[string]any{"first_name": "John", "last_name": "Doe", "email": "john@example.com", "type": nil},
			},
		}, expectBatchResult(false, "Created 1 of 1 users"))
		person := singleUserBulkCreateRequest(t, *recorded).People[0]
		if _, ok := person["userType"]; ok {
			t.Errorf("expected userType to be omitted, got %v", person)
		}
		// A null send_invite falls back to the default, never to an invite.
		if person["sendInvite"] != false {
			t.Errorf("expected sendInvite false, got %v", person["sendInvite"])
		}
	})
}

func decodeUserWriteBody(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var payload struct {
		Person map[string]json.RawMessage `json:"person"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to decode request body %q: %v", body, err)
	}
	return payload.Person
}

func TestUserDelete(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserDelete.String(), map[string]any{
		"id": float64(123),
	})
}

func TestUserGet(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserGet.String(), map[string]any{
		"id": float64(123),
	})
}

func TestUserGetMe(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserGetMe.String(), map[string]any{})
}

func TestUserList(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserList.String(), map[string]any{
		"search_term": "test",
		"type":        "account",
		"page":        float64(1),
		"page_size":   float64(10),
	})
}

func TestUserListByProject(t *testing.T) {
	mcpServer := mcpServerMock(t, http.StatusOK, []byte(`{}`))
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserList.String(), map[string]any{
		"project_id":  float64(123),
		"search_term": "test",
		"type":        "account",
		"page":        float64(1),
		"page_size":   float64(10),
	})
}

// The mocks answer the same body whatever is sent, so the notes are asserted
// on the request body.
func TestUserNotesReachTheWire(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		status   int
		response string
		args     map[string]any
		read     func(body []byte) (map[string]any, error)
		want     map[string]any
		absent   []string
	}{{
		name:     "create",
		method:   twprojects.MethodUserCreate.String(),
		status:   http.StatusCreated,
		response: `{"id":"12345"}`,
		args: map[string]any{
			"first_name":    "John",
			"last_name":     "Doe",
			"email":         "john@example.com",
			"profile":       "Prefers email.",
			"private_notes": "Key account.",
		},
		read: personBody,
		want: map[string]any{"profile": "Prefers email.", "privateNotes": "Key account."},
	}, {
		name:     "create many",
		method:   twprojects.MethodUserCreateBatch.String(),
		status:   http.StatusCreated,
		response: `{"people":[{"id":12345}]}`,
		args: map[string]any{
			"users": []any{map[string]any{
				"first_name":    "John",
				"last_name":     "Doe",
				"email":         "john@example.com",
				"profile":       "Prefers email.",
				"private_notes": "Key account.",
			}},
		},
		read: func(body []byte) (map[string]any, error) {
			var decoded struct {
				People []map[string]any `json:"people"`
			}
			if err := json.Unmarshal(body, &decoded); err != nil || len(decoded.People) == 0 {
				return nil, err
			}
			return decoded.People[0], nil
		},
		want: map[string]any{"profile": "Prefers email.", "privateNotes": "Key account."},
	}, {
		// An empty string clears the notes, so it must reach the endpoint.
		name:     "update clears",
		method:   twprojects.MethodUserUpdate.String(),
		status:   http.StatusOK,
		response: `{}`,
		args:     map[string]any{"id": float64(777), "profile": "", "private_notes": "Key account."},
		read:     personBody,
		want:     map[string]any{"profile": "", "privateNotes": "Key account."},
	}, {
		name:     "update without notes",
		method:   twprojects.MethodUserUpdate.String(),
		status:   http.StatusOK,
		response: `{}`,
		args:     map[string]any{"id": float64(777), "title": "Developer"},
		read:     personBody,
		absent:   []string{"profile", "privateNotes"},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, body := testutil.ProjectsMCPServerMockWithRequestBody(t, tt.status, []byte(tt.response))
			testutil.ExecuteToolRequest(t, mcpServer, tt.method, tt.args)

			person, err := tt.read(*body)
			if err != nil || person == nil {
				t.Fatalf("failed to decode the request body %s: %v", *body, err)
			}
			for key, want := range tt.want {
				if got, ok := person[key]; !ok || got != want {
					t.Errorf("expected %s %q, got %v (present: %t)", key, want, got, ok)
				}
			}
			for _, key := range tt.absent {
				if got, ok := person[key]; ok {
					t.Errorf("expected %s to be omitted, got %v", key, got)
				}
			}
		})
	}
}

func personBody(body []byte) (map[string]any, error) {
	var decoded struct {
		Person map[string]any `json:"person"`
	}
	err := json.Unmarshal(body, &decoded)
	return decoded.Person, err
}

// The notes are only returned with fullProfile, and the mocks answer the same
// body either way, so the flag is asserted on the query string.
func TestUserGetAsksForTheNotes(t *testing.T) {
	tests := []struct {
		name       string
		args       map[string]any
		restricted bool
		want       string
	}{{
		name: "typed",
		args: map[string]any{"id": float64(777)},
		want: "true",
	}, {
		name: "fields",
		args: map[string]any{"id": float64(777), "fields": []any{"profileText", "privateNotesText"}},
		want: "true",
	}, {
		// A restricted installation gets no notes about a person, so they are
		// not even read.
		name:       "restricted",
		args:       map[string]any{"id": float64(777)},
		restricted: true,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, requestURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK,
				[]byte(`{"person":{"id":777}}`))
			if tt.restricted {
				mcpServer.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
					return func(ctx context.Context, m string, req mcp.Request) (mcp.Result, error) {
						return next(twctx.WithRestrictedData(ctx, true), m, req)
					}
				})
			}
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserGet.String(), tt.args)

			if got := requestURL.Query().Get("fullProfile"); got != tt.want {
				t.Errorf("expected fullProfile %q, got %q: %s", tt.want, got, requestURL)
			}
		})
	}
}

// list_users publishes the notes in its fields enum, so naming them must ask
// for them, or they would come back missing with no error.
func TestUserListNotesFieldsAskForTheNotes(t *testing.T) {
	tests := []struct {
		name       string
		fields     []any
		restricted bool
		want       bool
	}{{
		name:   "profile",
		fields: []any{"profileText"},
		want:   true,
	}, {
		name:   "private notes",
		fields: []any{"firstName", "privateNotesText"},
		want:   true,
	}, {
		name:   "no notes",
		fields: []any{"firstName"},
	}, {
		name: "no selection",
	}, {
		name:       "restricted",
		fields:     []any{"profileText"},
		restricted: true,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mcpServer, requestURL := testutil.ProjectsMCPServerMockWithRequestURL(t, http.StatusOK,
				[]byte(`{"people":[]}`))
			if tt.restricted {
				mcpServer.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
					return func(ctx context.Context, m string, req mcp.Request) (mcp.Result, error) {
						return next(twctx.WithRestrictedData(ctx, true), m, req)
					}
				})
			}
			args := map[string]any{}
			if tt.fields != nil {
				args["fields"] = tt.fields
			}
			testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodUserList.String(), args)

			if got := requestURL.Query().Has("fullProfile"); got != tt.want {
				t.Errorf("expected fullProfile sent %t, got %t: %s", tt.want, got, requestURL)
			}
		})
	}
}

// A restricted installation gets no notes about a person, whichever tool
// returns them.
func TestUserNotesWithheldWhenRestricted(t *testing.T) {
	result := &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{
			Text: `{"person":{"id":777,"profileText":"Prefers email.","privateNotesText":"Key account."}}`,
		}},
	}
	if err := helpers.RestrictToolResult(result); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if text := result.Content[0].(*mcp.TextContent).Text; text != `{"person":{"id":777}}` {
		t.Errorf("expected the notes to be withheld, got %s", text)
	}
}
