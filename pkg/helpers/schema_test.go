package helpers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/teamwork/mcp/v2/pkg/helpers"
)

func TestPaginationSchemas(t *testing.T) {
	t.Parallel()

	page := helpers.PageSchema()
	if page.Description == "" {
		t.Error("PageSchema description must not be empty")
	}
	if len(page.AnyOf) != 2 || page.AnyOf[0].Type != "integer" || page.AnyOf[1].Type != "null" {
		t.Errorf("PageSchema AnyOf = %+v, want integer/null", page.AnyOf)
	}

	size := helpers.PageSizeSchema()
	if size.Description == "" {
		t.Error("PageSizeSchema description must not be empty")
	}
	if len(size.AnyOf) != 2 || size.AnyOf[0].Type != "integer" || size.AnyOf[1].Type != "null" {
		t.Errorf("PageSizeSchema AnyOf = %+v, want integer/null", size.AnyOf)
	}

	offset := helpers.PageOffsetSchema()
	if !strings.Contains(offset.Description, "index") {
		t.Errorf("PageOffsetSchema description = %q, want it to mention an index", offset.Description)
	}
}

func TestOrderingSchemas(t *testing.T) {
	t.Parallel()

	by := helpers.OrderBySchema()
	if by.AnyOf[0].Type != "string" {
		t.Errorf("OrderBySchema first AnyOf type = %q, want string", by.AnyOf[0].Type)
	}

	dir := helpers.OrderDirectionSchema()
	if !strings.Contains(dir.Description, "asc") || !strings.Contains(dir.Description, "desc") {
		t.Errorf("OrderDirectionSchema description = %q, want asc/desc", dir.Description)
	}
}

func TestSearchTermSchema(t *testing.T) {
	t.Parallel()

	got := helpers.SearchTermSchema("companies", "name")
	want := "A search term to filter companies by name."
	if got.Description != want {
		t.Errorf("SearchTermSchema description = %q, want %q", got.Description, want)
	}
	if got.AnyOf[0].Type != "string" {
		t.Errorf("SearchTermSchema first AnyOf type = %q, want string", got.AnyOf[0].Type)
	}
}

func TestTagIDsSchemas(t *testing.T) {
	t.Parallel()

	filter := helpers.TagIDsFilterSchema("projects")
	if filter.Description != "A list of tag IDs to filter projects by tags." {
		t.Errorf("TagIDsFilterSchema description = %q", filter.Description)
	}
	if filter.AnyOf[0].Type != "array" || filter.AnyOf[0].Items.Type != "integer" {
		t.Errorf("TagIDsFilterSchema items shape unexpected: %+v", filter.AnyOf[0])
	}

	assoc := helpers.TagIDsAssociateSchema("project")
	if assoc.Description != "A list of tag IDs to associate with the project." {
		t.Errorf("TagIDsAssociateSchema description = %q", assoc.Description)
	}
}

func TestVerboseSchema(t *testing.T) {
	t.Parallel()

	got := helpers.VerboseSchema()
	if !strings.Contains(got.Description, "id + name only") {
		t.Errorf("VerboseSchema description = %q, want it to mention 'id + name only'", got.Description)
	}
	if got.AnyOf[0].Type != "boolean" {
		t.Errorf("VerboseSchema first AnyOf type = %q, want boolean", got.AnyOf[0].Type)
	}
	if string(got.Default) != "true" {
		t.Errorf("VerboseSchema Default = %q, want true", string(got.Default))
	}
}

func TestMatchAllTagsSchema(t *testing.T) {
	t.Parallel()

	got := helpers.MatchAllTagsSchema()
	if !strings.Contains(got.Description, "match all tags") ||
		!strings.Contains(got.Description, "match any") {
		t.Errorf("MatchAllTagsSchema description missing expected phrases: %q", got.Description)
	}
	if got.AnyOf[0].Type != "boolean" {
		t.Errorf("MatchAllTagsSchema first AnyOf type = %q, want boolean", got.AnyOf[0].Type)
	}
	if string(got.Default) != "false" {
		t.Errorf("MatchAllTagsSchema Default = %q, want false", string(got.Default))
	}
}

func TestUserGroupsSchema(t *testing.T) {
	t.Parallel()

	t.Run("required", func(t *testing.T) {
		got := helpers.UserGroupsSchema("Assignees for the task.", true)
		if got.Type != "object" {
			t.Errorf("required UserGroupsSchema type = %q, want object", got.Type)
		}
		if got.Description != "Assignees for the task." {
			t.Errorf("required UserGroupsSchema description = %q", got.Description)
		}
		if got.MinProperties == nil || *got.MinProperties != 1 {
			t.Errorf("required UserGroupsSchema MinProperties = %v, want 1", got.MinProperties)
		}
		if got.MaxProperties == nil || *got.MaxProperties != 4 {
			t.Errorf("required UserGroupsSchema MaxProperties = %v, want 4", got.MaxProperties)
		}
		for _, key := range []string{"user_ids", "company_ids", "team_ids", "job_role_ids"} {
			prop, ok := got.Properties[key]
			if !ok {
				t.Errorf("required UserGroupsSchema missing %q", key)
				continue
			}
			if prop.Type != "array" {
				t.Errorf("required UserGroupsSchema %q type = %q, want array", key, prop.Type)
			}
			if prop.Items == nil || prop.Items.Type != "integer" {
				t.Errorf("required UserGroupsSchema %q items = %+v, want integer", key, prop.Items)
			}
			if prop.MinItems == nil || *prop.MinItems != 1 {
				t.Errorf("required UserGroupsSchema %q MinItems = %v, want 1", key, prop.MinItems)
			}
		}
		if len(got.AnyOf) != 4 {
			t.Fatalf("required UserGroupsSchema AnyOf len = %d, want 4", len(got.AnyOf))
		}
	})

	t.Run("optional", func(t *testing.T) {
		got := helpers.UserGroupsSchema("Followers of task changes.", false)
		if got.Type != "" {
			t.Errorf("optional UserGroupsSchema outer type = %q, want empty", got.Type)
		}
		if got.Description != "Followers of task changes." {
			t.Errorf("optional UserGroupsSchema description = %q", got.Description)
		}
		if len(got.AnyOf) != 2 {
			t.Fatalf("optional UserGroupsSchema AnyOf len = %d, want 2", len(got.AnyOf))
		}
		if got.AnyOf[0].Type != "object" {
			t.Errorf("optional UserGroupsSchema AnyOf[0].Type = %q, want object", got.AnyOf[0].Type)
		}
		if got.AnyOf[1].Type != "null" {
			t.Errorf("optional UserGroupsSchema AnyOf[1].Type = %q, want null", got.AnyOf[1].Type)
		}
	})
}

func TestUserGroupsSchemaWithoutJobRoles(t *testing.T) {
	t.Parallel()

	t.Run("required", func(t *testing.T) {
		got := helpers.UserGroupsSchemaWithoutJobRoles("Assignees for the milestone.", true)
		if got.Type != "object" {
			t.Errorf("required schema type = %q, want object", got.Type)
		}
		if _, ok := got.Properties["job_role_ids"]; ok {
			t.Error("required schema advertises job_role_ids, which the endpoint refuses")
		}
		for _, key := range []string{"user_ids", "company_ids", "team_ids"} {
			prop, ok := got.Properties[key]
			if !ok {
				t.Errorf("required schema missing %q", key)
				continue
			}
			if prop.Items == nil || prop.Items.Type != "integer" {
				t.Errorf("required schema %q items = %+v, want integer", key, prop.Items)
			}
		}
		// MaxProperties has to come down with the dropped property, or three
		// groups plus a stray job_role_ids still passes validation.
		if got.MaxProperties == nil || *got.MaxProperties != 3 {
			t.Errorf("required schema MaxProperties = %v, want 3", got.MaxProperties)
		}
		if len(got.AnyOf) != 3 {
			t.Fatalf("required schema AnyOf len = %d, want 3", len(got.AnyOf))
		}
		for _, branch := range got.AnyOf {
			if len(branch.Required) == 1 && branch.Required[0] == "job_role_ids" {
				t.Error("required schema AnyOf still offers a job_role_ids-only branch")
			}
		}
	})

	t.Run("optional", func(t *testing.T) {
		got := helpers.UserGroupsSchemaWithoutJobRoles("Assignees for the milestone.", false)
		if len(got.AnyOf) != 2 {
			t.Fatalf("optional schema AnyOf len = %d, want 2", len(got.AnyOf))
		}
		if _, ok := got.AnyOf[0].Properties["job_role_ids"]; ok {
			t.Error("optional schema advertises job_role_ids, which the endpoint refuses")
		}
		if got.AnyOf[1].Type != "null" {
			t.Errorf("optional schema AnyOf[1].Type = %q, want null", got.AnyOf[1].Type)
		}
	})

	// The two helpers must not drift into sharing state: the job-role variant is
	// still the one every other assignee parameter uses.
	t.Run("job roles still offered by UserGroupsSchema", func(t *testing.T) {
		got := helpers.UserGroupsSchema("Assignees for the task.", true)
		if _, ok := got.Properties["job_role_ids"]; !ok {
			t.Error("UserGroupsSchema dropped job_role_ids, which tasks accept")
		}
		if got.MaxProperties == nil || *got.MaxProperties != 4 {
			t.Errorf("UserGroupsSchema MaxProperties = %v, want 4", got.MaxProperties)
		}
	})
}

func TestNotifySchema(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		withFollowers bool
		wantDefault   string
		wantRecipient string
	}{
		{
			name:          "project members",
			wantDefault:   `"all"`,
			wantRecipient: "all project members",
		},
		{
			name:          "followers",
			withFollowers: true,
			wantDefault:   "true",
			wantRecipient: "every follower of the related entity",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.NotifySchema("Who to notify.", tt.withFollowers)
			if !strings.HasPrefix(got.Description, "Who to notify. ") {
				t.Errorf("NotifySchema description = %q, want the caller's text first", got.Description)
			}
			if string(got.Default) != tt.wantDefault {
				t.Errorf("NotifySchema Default = %q, want %s", string(got.Default), tt.wantDefault)
			}
			// Advertising the shapes is not enough. A supplied value replaces the
			// default recipients, so a model that fills the parameter in to notify
			// one person drops every follower it was never asked to drop - and the
			// response says nothing about it. The description has to say so, and
			// has to name the default it would be replacing.
			wantPhrases := []string{
				"Omit it unless",
				tt.wantRecipient,
				"replaces that set rather than adding to it",
			}
			for _, want := range wantPhrases {
				if !strings.Contains(got.Description, want) {
					t.Errorf("NotifySchema description missing %q: %q", want, got.Description)
				}
			}
			// Every shape parseNotify coerces has to be advertised here, or SDK
			// validation rejects it before the handler can coerce anything.
			var types []string
			for _, branch := range got.AnyOf {
				types = append(types, branch.Type)
			}
			for _, want := range []string{"string", "boolean", "array", "object", "null"} {
				if !slices.Contains(types, want) {
					t.Errorf("NotifySchema AnyOf missing a %s branch, got %v", want, types)
				}
			}
		})
	}
}

func TestQuietNotifySchema(t *testing.T) {
	t.Parallel()

	got := helpers.QuietNotifySchema("Who to notify.")
	if string(got.Default) != "false" {
		t.Errorf("QuietNotifySchema Default = %s, want false", string(got.Default))
	}
	if !strings.Contains(got.Description, "Omit it to notify nobody") {
		t.Errorf("QuietNotifySchema description does not state the default: %q", got.Description)
	}
	if strings.Contains(got.Description, "the default notifies") {
		t.Errorf("QuietNotifySchema description claims a default audience: %q", got.Description)
	}
}

func TestDateTimeFilterSchema(t *testing.T) {
	t.Parallel()

	got := helpers.DateTimeFilterSchema("Filter tasks created after.")
	if !strings.HasPrefix(got.Description, "Filter tasks created after. ") {
		t.Errorf("DateTimeFilterSchema description = %q, want the caller's text first", got.Description)
	}
	// The plain-date form has to be advertised, not just accepted: a schema that
	// mentions only RFC 3339 is what makes a model spend its first call on a
	// value the binder rejects.
	if !strings.Contains(got.Description, "YYYY-MM-DD") {
		t.Errorf("DateTimeFilterSchema description should document the plain-date form, got %q", got.Description)
	}
	if len(got.Examples) == 0 {
		t.Error("DateTimeFilterSchema should carry examples of both accepted forms")
	}
	if len(got.AnyOf) != 3 {
		t.Fatalf("DateTimeFilterSchema AnyOf len = %d, want 3", len(got.AnyOf))
	}
	if got.AnyOf[0].Type != "string" || got.AnyOf[0].Format != "date-time" {
		t.Errorf("DateTimeFilterSchema AnyOf[0] = %+v, want string/date-time", got.AnyOf[0])
	}
	if got.AnyOf[1].Type != "string" || got.AnyOf[1].Format != "date" {
		t.Errorf("DateTimeFilterSchema AnyOf[1] = %+v, want string/date", got.AnyOf[1])
	}
	if got.AnyOf[2].Type != "null" {
		t.Errorf("DateTimeFilterSchema AnyOf[2].Type = %q, want null", got.AnyOf[2].Type)
	}
}

func TestDateFilterSchema(t *testing.T) {
	t.Parallel()

	got := helpers.DateFilterSchema("Start of the workload period.")
	if got.Description != "Start of the workload period." {
		t.Errorf("DateFilterSchema description = %q", got.Description)
	}
	if len(got.AnyOf) != 2 {
		t.Fatalf("DateFilterSchema AnyOf len = %d, want 2", len(got.AnyOf))
	}
	if got.AnyOf[0].Type != "string" || got.AnyOf[0].Format != "date" {
		t.Errorf("DateFilterSchema AnyOf[0] = %+v, want string/date", got.AnyOf[0])
	}
	if got.AnyOf[1].Type != "null" {
		t.Errorf("DateFilterSchema AnyOf[1].Type = %q, want null", got.AnyOf[1].Type)
	}
}
