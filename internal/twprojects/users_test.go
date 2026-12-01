package twprojects_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/teamwork/mcp/internal/testutil"
	"github.com/teamwork/mcp/internal/twprojects"
	pkgtestutil "github.com/teamwork/mcp/pkg/testutil"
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
