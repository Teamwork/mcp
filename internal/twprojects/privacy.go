package twprojects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/teamwork/twapi-go-sdk"
	"github.com/teamwork/twapi-go-sdk/projects"

	"github.com/teamwork/mcp/v2/pkg/helpers"
	"github.com/teamwork/mcp/v2/pkg/toolsets"
)

// MethodPrivacyGet reads who can see a private item.
const MethodPrivacyGet toolsets.Method = "twprojects-get_privacy"

// withPrivacySchemas adds the "private" and "private_to" parameters to a tool's
// properties, the same on every tool so a caller learns them once. inherits
// says when the item takes its parent's privacy instead, or is empty.
func withPrivacySchemas(
	properties map[string]*jsonschema.Schema,
	item, inherits string,
	update bool,
) map[string]*jsonschema.Schema {
	description := fmt.Sprintf("true makes the %s visible only to private_to, which is then required.", item)
	if update {
		description += " false makes it visible to everyone on the project. Omit both to leave it as it is."
	}
	if inherits != "" {
		description += fmt.Sprintf(" A %s %s takes its parent's privacy, and this is ignored.", item, inherits)
	}
	properties["private"] = &jsonschema.Schema{
		Description: description,
		AnyOf:       []*jsonschema.Schema{{Type: "boolean"}, {Type: "null"}},
	}
	properties["private_to"] = helpers.UserGroupsSchemaWithoutJobRoles(fmt.Sprintf("Who can see the %s when "+
		"private is true; replaces the current list, and you are always added. Users must be on the project. "+
		"To keep it to your company, pass your company ID from %s.", item, MethodUserGetMe), false)
	return properties
}

// withTaskPrivacySchemas adds the privacy parameters to a task tool. The task
// routes replace an invalid list with the owner company and still succeed.
func withTaskPrivacySchemas(properties map[string]*jsonschema.Schema, update bool) map[string]*jsonschema.Schema {
	properties = withPrivacySchemas(properties, "task", "in a private tasklist, or a subtask of a private task,", update)
	properties["private_to"].Description += fmt.Sprintf(" If any entry is invalid, the whole list becomes the "+
		"site owner's company and the call still succeeds, so check the result with %s, using the lockdown ID "+
		"the result names.", MethodPrivacyGet)
	return properties
}

// parsePrivacy binds "private" and checks it against "private_to": the API
// ignores a list sent without the flag, so each one is useless alone.
func parsePrivacy(arguments map[string]any) (*bool, bool, *mcp.CallToolResult) {
	var private *bool
	if err := helpers.ParamGroup(arguments, helpers.OptionalPointerParam(&private, "private")); err != nil {
		return nil, false, helpers.NewToolResultTextError("invalid parameters: %s", err.Error())
	}
	privateTo, hasList := arguments["private_to"]
	hasList = hasList && privateTo != nil

	switch {
	case private != nil && *private && !hasList:
		return nil, false, helpers.NewToolResultTextError("private_to is required when private is true: name "+
			"the users, companies or teams that can see it. To keep it to your company, pass your company ID "+
			"from %s.", MethodUserGetMe)
	case hasList && (private == nil || !*private):
		return nil, false, helpers.NewToolResultTextError("private_to needs private set to true")
	}
	return private, hasList, nil
}

// parseV3Privacy binds the privacy parameters for a v3 route.
func parseV3Privacy(arguments map[string]any) (*bool, *projects.UserGroups, *mcp.CallToolResult) {
	private, hasList, toolResult := parsePrivacy(arguments)
	if toolResult != nil || !hasList {
		return private, nil, toolResult
	}
	privateTo, toolResult := parseUserGroups(arguments, "private_to", "private_to")
	if toolResult != nil {
		return nil, nil, toolResult
	}
	if len(privateTo.JobRoleIDs) > 0 {
		return nil, nil, helpers.NewToolResultTextError("invalid private_to: job roles cannot be given access")
	}
	return private, privateTo, nil
}

// parseLegacyPrivacy binds the privacy parameters for a v1 route.
func parseLegacyPrivacy(arguments map[string]any) (*bool, *projects.LegacyUserGroups, *mcp.CallToolResult) {
	private, hasList, toolResult := parsePrivacy(arguments)
	if toolResult != nil || !hasList {
		return private, nil, toolResult
	}
	privateTo, toolResult := parseLegacyUserGroups(arguments, "private_to", "private_to")
	if toolResult != nil {
		return nil, nil, toolResult
	}
	if len(privateTo.JobRoleIDs) > 0 {
		return nil, nil, helpers.NewToolResultTextError("invalid private_to: job roles cannot be given access")
	}
	return private, privateTo, nil
}

// errEmptyLinkAccessList is a private link whose access list is empty.
var errEmptyLinkAccessList = errors.New("empty link access list")

// keepLinkAccessList fills in the current access list of a private link. The
// update route resets a private link's list to the owner company whenever the
// request carries none, so an unrelated change would widen who can see it.
func keepLinkAccessList(ctx context.Context, engine *twapi.Engine, req *projects.LinkUpdateRequest) error {
	if req.Private != nil {
		return nil
	}
	link, err := projects.LinkGet(ctx, engine, projects.NewLinkGetRequest(req.Path.ID))
	if err != nil {
		return err
	}
	if link.Link.Private == 0 || link.Link.LockdownID == 0 {
		return nil
	}
	lockdown, err := projects.LockdownGet(ctx, engine, projects.NewLockdownGetRequest(int64(link.Link.LockdownID)))
	if err != nil {
		return err
	}
	list := lockdown.Lockdown.GrantAccessTo
	if len(list.UserIDs) == 0 && len(list.CompanyIDs) == 0 && len(list.TeamIDs) == 0 {
		// The route reads an empty list as the owner company, so it cannot be kept.
		return errEmptyLinkAccessList
	}
	req.Private = new(true)
	req.GrantAccessTo = &projects.LegacyUserGroups{
		UserIDs:    list.UserIDs,
		CompanyIDs: list.CompanyIDs,
		TeamIDs:    list.TeamIDs,
	}
	return nil
}

// privacyEntry names one user, company or team on an access list.
type privacyEntry struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// privacyResult is who can see the items of a lockdown.
type privacyResult struct {
	LockdownID int64          `json:"lockdownId"`
	Users      []privacyEntry `json:"users"`
	Companies  []privacyEntry `json:"companies"`
	Teams      []privacyEntry `json:"teams"`
}

// PrivacyGet reads who can see a private item.
func PrivacyGet(engine *twapi.Engine) toolsets.ToolWrapper {
	return toolsets.ToolWrapper{
		Tool: &mcp.Tool{
			Name: string(MethodPrivacyGet),
			Description: "Get who can see a private item: the users, companies and teams on its access list. " +
				"Owner-company administrators see every item. A private task, tasklist, milestone, message, " +
				"comment, link, notebook or file reports the lockdown ID to pass here (lockdown, lockdownId or " +
				"lockdownID); a public one has none.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Privacy",
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				OpenWorldHint:   new(false),
			},
			InputSchema: &jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"lockdown_id": {
						Type:        "integer",
						Description: "The lockdown ID of the private item.",
					},
				},
				Required: []string{"lockdown_id"},
			},
		},
		Handler: func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var arguments map[string]any
			if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
				return helpers.NewToolResultTextError("failed to decode request: %s", err.Error()), nil
			}
			var lockdownID int64
			if err := helpers.ParamGroup(arguments,
				helpers.RequiredNumericParam(&lockdownID, "lockdown_id"),
			); err != nil {
				return helpers.NewToolResultTextError("invalid parameters: %s", err.Error()), nil
			}

			req := projects.NewLockdownGetRequest(lockdownID)
			req.Include = []projects.LockdownRequestSideload{
				projects.LockdownRequestSideloadUsers,
				projects.LockdownRequestSideloadCompanies,
				projects.LockdownRequestSideloadTeams,
			}
			resp, err := projects.LockdownGet(ctx, engine, req)
			if err != nil {
				return helpers.HandleAPIError(err, "failed to get privacy")
			}

			list := resp.Lockdown.GrantAccessTo
			return helpers.NewToolResultJSON(privacyResult{
				LockdownID: resp.Lockdown.ID,
				Users: privacyEntries(list.UserIDs, resp.Included.Users, func(u projects.User) string {
					return strings.TrimSpace(u.FirstName + " " + u.LastName)
				}),
				Companies: privacyEntries(list.CompanyIDs, resp.Included.Companies, func(c projects.Company) string {
					return c.Name
				}),
				Teams: privacyEntries(list.TeamIDs, resp.Included.Teams, func(t projects.Team) string {
					return t.Name
				}),
			})
		},
	}
}

// privacyEntries names each ID from its sideload, keeping the list's order.
func privacyEntries[T any](ids []int64, included map[string]T, name func(T) string) []privacyEntry {
	entries := make([]privacyEntry, 0, len(ids))
	for _, id := range slices.Compact(slices.Sorted(slices.Values(ids))) {
		entry := privacyEntry{ID: id}
		if record, ok := included[fmt.Sprint(id)]; ok {
			entry.Name = name(record)
		}
		entries = append(entries, entry)
	}
	return entries
}
