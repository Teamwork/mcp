package twprojects_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teamwork/mcp/v2/internal/testutil"
	"github.com/teamwork/mcp/v2/internal/twprojects"
	"github.com/teamwork/mcp/v2/pkg/toolsets"
)

// privacyResponse answers every write in these tests. It carries the
// identifier key of each create route, so one body serves them all.
var privacyResponse = []byte(`{"task":{"id":123},"notebook":{"id":123},"id":"123","tasklistId":"123",` +
	`"milestoneId":"123","messageId":"123","commentId":"123"}`)

// privacyToolCase is one tool that publishes "private" and "private_to".
type privacyToolCase struct {
	method    toolsets.Method
	arguments map[string]any
	// wrapper is the request body key the entity is sent under.
	wrapper string
	// flag and list are the keys the route reads privacy under.
	flag, list string
	// want is the list as the route encodes {"company_ids": [12]}.
	want any
}

var (
	v3CompanyList = map[string]any{"companyIds": []any{float64(12)}}
	v1CompanyList = "c12"
)

var privacyToolCases = []privacyToolCase{
	{twprojects.MethodTaskCreate, map[string]any{"name": "x", "tasklist_id": 777},
		"task", "private", "grantAccessTo", v3CompanyList},
	{twprojects.MethodTaskUpdate, map[string]any{"id": 777},
		"task", "private", "grantAccessTo", v3CompanyList},
	{twprojects.MethodNotebookCreate, map[string]any{"name": "x", "project_id": 777, "contents": "y", "type": "MARKDOWN"},
		"notebook", "isPrivate", "privacy", v3CompanyList},
	{twprojects.MethodNotebookUpdate, map[string]any{"id": 777},
		"notebook", "isPrivate", "privacy", v3CompanyList},
	{twprojects.MethodTasklistCreate, map[string]any{"name": "x", "project_id": 777},
		"todo-list", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodTasklistUpdate, map[string]any{"id": 777},
		"todo-list", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodMilestoneCreate, map[string]any{
		"name": "x", "project_id": 777, "due_date": "20261201", "assignees": map[string]any{"user_ids": []any{1}},
	}, "milestone", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodMilestoneUpdate, map[string]any{"id": 777},
		"milestone", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodMessageCreate, map[string]any{"title": "x", "project_id": 777, "body": "y"},
		"post", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodMessageUpdate, map[string]any{"id": 777},
		"post", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodLinkCreate, map[string]any{"project_id": 777, "code": "https://example.com"},
		"link", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodLinkUpdate, map[string]any{"id": 777},
		"link", "private", "grant-access-to", v1CompanyList},
	// The comment create route reads the list in camelCase, unlike the update.
	{twprojects.MethodCommentCreate, map[string]any{"object": map[string]any{"type": "tasks", "id": 777}, "body": "x"},
		"comment", "private", "grantAccessTo", v1CompanyList},
	{twprojects.MethodCommentUpdate, map[string]any{"id": 777, "body": "x"},
		"comment", "private", "grant-access-to", v1CompanyList},
	{twprojects.MethodProjectFileAdd, map[string]any{"project_id": 777, "reference": "tf_a"},
		"file", "private", "grant-access-to", v1CompanyList},
}

// privacyMock answers creates with 201 and every other request with 200.
func privacyMock(t *testing.T, routes ...testutil.ProjectsMockRoute) (*mcp.Server, *[]testutil.ProjectsRecordedRequest) {
	t.Helper()
	routes = append(routes, testutil.ProjectsMockRoute{
		Method: http.MethodPost, Status: http.StatusCreated, Body: privacyResponse,
	})
	return mcpServerRecordingMock(t, routes, http.StatusOK, privacyResponse)
}

// lastWrite decodes the entity of the last request that carried a body.
func lastWrite(t *testing.T, recorded []testutil.ProjectsRecordedRequest, wrapper string) map[string]any {
	t.Helper()
	for i := len(recorded) - 1; i >= 0; i-- {
		if recorded[i].Method == http.MethodGet || len(recorded[i].Body) == 0 {
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(recorded[i].Body, &body); err != nil {
			t.Fatalf("failed to decode the request body: %s", err)
		}
		entity, ok := body[wrapper].(map[string]any)
		if !ok {
			t.Fatalf("expected the entity under %q, got %s", wrapper, recorded[i].Body)
		}
		return entity
	}
	t.Fatal("expected a write request, got none")
	return nil
}

func withArguments(base map[string]any, extra map[string]any) map[string]any {
	arguments := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		arguments[k] = v
	}
	for k, v := range extra {
		arguments[k] = v
	}
	return arguments
}

// TestPrivacyReachesTheWire asserts the privacy keys on the request body,
// because the mocks answer the same body whether or not they were sent, and the
// API ignores a key it does not read.
func TestPrivacyReachesTheWire(t *testing.T) {
	for _, tt := range privacyToolCases {
		t.Run(tt.method.String(), func(t *testing.T) {
			t.Run("private to a company", func(t *testing.T) {
				mcpServer, recorded := privacyMock(t)
				testutil.ExecuteToolRequest(t, mcpServer, tt.method.String(), withArguments(tt.arguments, map[string]any{
					"private":    true,
					"private_to": map[string]any{"company_ids": []any{12}},
				}))
				entity := lastWrite(t, *recorded, tt.wrapper)
				if entity[tt.flag] != true {
					t.Errorf("expected %s true, got %v", tt.flag, entity[tt.flag])
				}
				got := entity[tt.list]
				if want, ok := tt.want.(map[string]any); ok {
					list, _ := got.(map[string]any)
					if !reflect.DeepEqual(list["companyIds"], want["companyIds"]) || list["userIds"] != nil {
						t.Errorf("expected %s %v, got %v", tt.list, want, got)
					}
				} else if got != tt.want {
					t.Errorf("expected %s %v, got %v", tt.list, tt.want, got)
				}
			})

			t.Run("public", func(t *testing.T) {
				mcpServer, recorded := privacyMock(t)
				testutil.ExecuteToolRequest(t, mcpServer, tt.method.String(),
					withArguments(tt.arguments, map[string]any{"private": false}))
				entity := lastWrite(t, *recorded, tt.wrapper)
				if entity[tt.flag] != false {
					t.Errorf("expected %s false, got %v", tt.flag, entity[tt.flag])
				}
				if _, ok := entity[tt.list]; ok {
					t.Errorf("expected no %s, got %v", tt.list, entity[tt.list])
				}
			})

			t.Run("omitted", func(t *testing.T) {
				mcpServer, recorded := privacyMock(t)
				testutil.ExecuteToolRequest(t, mcpServer, tt.method.String(), tt.arguments)
				entity := lastWrite(t, *recorded, tt.wrapper)
				for _, key := range []string{tt.flag, tt.list} {
					if _, ok := entity[key]; ok {
						t.Errorf("expected no %s, got %v", key, entity[key])
					}
				}
			})
		})
	}
}

func TestPrivacyRejectsIncompleteInput(t *testing.T) {
	tests := []struct {
		name      string
		arguments map[string]any
		want      string
	}{{
		name:      "private without a list",
		arguments: map[string]any{"private": true},
		want:      "private_to is required",
	}, {
		name:      "list without private",
		arguments: map[string]any{"private_to": map[string]any{"user_ids": []any{1}}},
		want:      "private_to needs private set to true",
	}, {
		name:      "list with private false",
		arguments: map[string]any{"private": false, "private_to": map[string]any{"user_ids": []any{1}}},
		want:      "private_to needs private set to true",
	}}

	for _, method := range []toolsets.Method{twprojects.MethodTaskUpdate, twprojects.MethodCommentCreate} {
		var base map[string]any
		for _, tc := range privacyToolCases {
			if tc.method == method {
				base = tc.arguments
			}
		}
		for _, tt := range tests {
			t.Run(method.String()+"/"+tt.name, func(t *testing.T) {
				mcpServer, recorded := privacyMock(t)
				testutil.ExecuteToolRequest(t, mcpServer, method.String(), withArguments(base, tt.arguments),
					testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
						t.Helper()
						assertErrorResultContains(t, result, tt.want)
					}),
				)
				if len(*recorded) != 0 {
					t.Errorf("expected no request to be sent, got %d", len(*recorded))
				}
			})
		}
	}
}

// notLockdownPrivacy lists tools whose private parameter is not item privacy:
// the file update route only hides a file from client users and takes no
// access list.
var notLockdownPrivacy = map[string]bool{
	twprojects.MethodFileUpdate.String(): true,
}

// TestPrivacyToolsAreCovered fails when a tool publishes the privacy
// parameters without a row in privacyToolCases.
func TestPrivacyToolsAreCovered(t *testing.T) {
	covered := make(map[string]bool)
	for _, tc := range privacyToolCases {
		covered[tc.method.String()] = true
	}

	engine := testutil.ProjectsEngineMock(http.StatusOK, []byte(`{}`))
	group := twprojects.DefaultToolsetGroup(false, true, engine)
	for _, toolset := range group.Toolsets {
		for _, tool := range toolset.GetAvailableTools() {
			schema, ok := tool.Tool.InputSchema.(*jsonschema.Schema)
			if !ok {
				continue
			}
			if notLockdownPrivacy[tool.Tool.Name] {
				continue
			}
			_, hasFlag := schema.Properties["private"]
			_, hasList := schema.Properties["private_to"]
			if hasFlag != hasList {
				t.Errorf("%s publishes only one of private and private_to", tool.Tool.Name)
			}
			if hasFlag && !covered[tool.Tool.Name] {
				t.Errorf("%s publishes private but is not covered by privacyToolCases", tool.Tool.Name)
			}
			delete(covered, tool.Tool.Name)
		}
	}
	for name := range covered {
		t.Errorf("%s is in privacyToolCases but is not registered", name)
	}
}

// TestLinkUpdateKeepsThePrivateList pins the read the link update makes: the
// route resets a private link's list to the owner company whenever the request
// carries none, so an unrelated change would widen who can see it.
func TestLinkUpdateKeepsThePrivateList(t *testing.T) {
	mcpServer, recorded := privacyMock(t,
		testutil.ProjectsMockRoute{
			Match: "/links/777", Method: http.MethodGet, Status: http.StatusOK,
			Body: []byte(`{"link":{"id":"777","private":"1","lockdownId":"33"}}`),
		},
		testutil.ProjectsMockRoute{
			Match: "/lockdowns/33", Method: http.MethodGet, Status: http.StatusOK,
			Body: []byte(`{"lockdown":{"id":33,"grantAccessTo":{"userIds":[16],"companyIds":[],"teamIds":[5]}}}`),
		},
	)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodLinkUpdate.String(), map[string]any{
		"id":    777,
		"title": "renamed",
	})

	entity := lastWrite(t, *recorded, "link")
	if entity["private"] != true || entity["grant-access-to"] != "16,t5" {
		t.Errorf("expected the current list sent back, got private %v and list %v",
			entity["private"], entity["grant-access-to"])
	}
}

// TestLinkUpdateSkipsTheReadForAPublicLink keeps a public link public and
// costs no lockdown read.
func TestLinkUpdateSkipsTheReadForAPublicLink(t *testing.T) {
	mcpServer, recorded := privacyMock(t, testutil.ProjectsMockRoute{
		Match: "/links/777", Method: http.MethodGet, Status: http.StatusOK,
		Body: []byte(`{"link":{"id":"777","private":"0","lockdownId":""}}`),
	})
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodLinkUpdate.String(), map[string]any{
		"id":    777,
		"title": "renamed",
	})

	for _, request := range *recorded {
		if request.Method == http.MethodGet && request.URL.Path != "/links/777.json" {
			t.Errorf("expected no read beyond the link, got %s", request.URL.Path)
		}
	}
	entity := lastWrite(t, *recorded, "link")
	if _, ok := entity["private"]; ok {
		t.Errorf("expected no privacy on the wire, got %v", entity["private"])
	}
}

// TestLinkUpdateRefusesAnEmptyPrivateList sends nothing when the list cannot be
// kept: the route reads an empty list as the owner company.
func TestLinkUpdateRefusesAnEmptyPrivateList(t *testing.T) {
	mcpServer, recorded := privacyMock(t,
		testutil.ProjectsMockRoute{
			Match: "/links/777", Method: http.MethodGet, Status: http.StatusOK,
			Body: []byte(`{"link":{"id":"777","private":"1","lockdownId":"33"}}`),
		},
		testutil.ProjectsMockRoute{
			Match: "/lockdowns/33", Method: http.MethodGet, Status: http.StatusOK,
			Body: []byte(`{"lockdown":{"id":33,"grantAccessTo":{"userIds":[],"companyIds":[],"teamIds":[]}}}`),
		},
	)
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodLinkUpdate.String(), map[string]any{
		"id":    777,
		"title": "renamed",
	}, testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
		t.Helper()
		assertErrorResultContains(t, result, "empty access list")
	}))

	for _, request := range *recorded {
		if request.Method != http.MethodGet {
			t.Errorf("expected no write, got %s %s", request.Method, request.URL.Path)
		}
	}
}

func TestPrivacyGet(t *testing.T) {
	mcpServer, recorded := mcpServerRecordingMock(t, nil, http.StatusOK, []byte(`{
		"lockdown":{"id":33,"grantAccessTo":{"userIds":[16,16],"companyIds":[12],"teamIds":[]}},
		"included":{
			"users":{"16":{"id":16,"firstName":"John","lastName":"Doe","email":"john@example.com"}},
			"companies":{"12":{"id":12,"name":"Example Ltd"}}
		}
	}`))

	var result map[string]any
	testutil.ExecuteToolRequest(t, mcpServer, twprojects.MethodPrivacyGet.String(), map[string]any{"lockdown_id": 33},
		testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, message mcp.Result) {
			t.Helper()
			result = decodeToolJSON(t, message)
		}),
	)

	if len(*recorded) != 1 {
		t.Fatalf("expected one request, got %d", len(*recorded))
	}
	request := (*recorded)[0]
	if request.URL.Path != "/projects/api/v3/lockdowns/33.json" ||
		request.URL.Query().Get("include") != "users,companies,teams" {
		t.Errorf("unexpected request %s", request.URL.String())
	}

	want := map[string]any{
		"lockdownId": float64(33),
		"users":      []any{map[string]any{"id": float64(16), "name": "John Doe"}},
		"companies":  []any{map[string]any{"id": float64(12), "name": "Example Ltd"}},
		"teams":      []any{},
	}
	if !reflect.DeepEqual(result, want) {
		t.Errorf("expected %v, got %v", want, result)
	}
}

// TestTaskPrivacyResultNamesTheLockdown pins the lockdown ID in the result of a
// task made private, so get_privacy needs no get_task first.
func TestTaskPrivacyResultNamesTheLockdown(t *testing.T) {
	private := map[string]any{"private": true, "private_to": map[string]any{"company_ids": []any{12}}}
	tests := []struct {
		name      string
		arguments map[string]any
		body      string
		want      string
	}{{
		name:      "lockdown in the response",
		arguments: private,
		body:      `{"task":{"id":123,"lockdown":{"id":55,"type":"lockdowns"}}}`,
		want:      "lockdown_id 55",
	}, {
		name:      "no lockdown in the response",
		arguments: private,
		body:      `{"task":{"id":123}}`,
		want:      twprojects.MethodTaskGet.String(),
	}, {
		name:      "not made private",
		arguments: map[string]any{},
		body:      `{"task":{"id":123,"lockdown":{"id":55,"type":"lockdowns"}}}`,
	}}

	for _, method := range []toolsets.Method{twprojects.MethodTaskCreate, twprojects.MethodTaskUpdate} {
		var base map[string]any
		for _, tc := range privacyToolCases {
			if tc.method == method {
				base = tc.arguments
			}
		}
		for _, tt := range tests {
			t.Run(method.String()+"/"+tt.name, func(t *testing.T) {
				mcpServer, _ := mcpServerRecordingMock(t, []testutil.ProjectsMockRoute{{
					Method: http.MethodPost, Status: http.StatusCreated, Body: []byte(tt.body),
				}}, http.StatusOK, []byte(tt.body))
				testutil.ExecuteToolRequest(t, mcpServer, method.String(), withArguments(base, tt.arguments),
					testutil.ExecuteToolRequestWithCheckMessage(func(t *testing.T, result mcp.Result) {
						t.Helper()
						text := toolResultText(t, result)
						if tt.want == "" {
							if strings.Contains(text, twprojects.MethodPrivacyGet.String()) {
								t.Errorf("expected no privacy note, got %q", text)
							}
						} else if !strings.Contains(text, tt.want) {
							t.Errorf("expected %q in the result, got %q", tt.want, text)
						}
					}),
				)
			})
		}
	}
}
