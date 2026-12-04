package twprojects

import (
	"github.com/teamwork/mcp/v2/pkg/toolsets"
	twapi "github.com/teamwork/twapi-go-sdk"
)

const (
	projectsDescription = "Project, category, template, member, custom field, " +
		"and custom item (user-defined entity types like Contracts, Leads, Deals) " +
		"management in Teamwork.com."
	tasksDescription    = "Task, tasklist, and workflow management in Teamwork.com."
	peopleDescription   = "Users, companies, teams, skills, and job roles in Teamwork.com."
	planningDescription = "Resource scheduling in Teamwork.com: allocations, which commit a person's time to a " +
		"project, and the workload view of the time their assigned tasks are estimated to take. The two are " +
		"separate planes of planning and are not summed."
	timeDescription = "Time tracking via timelogs, timers, calendars with time blocking, " +
		"and budget reporting in Teamwork.com."
	contentDescription = "Comments, notebooks, milestones, tags, and activity feeds in Teamwork.com."
)

// Sub-toolset keys for twprojects. These are the valid values for the
// -toolsets flag when selecting Teamwork Projects functionality.
const (
	// ToolsetProjects covers project, category, template, and member management.
	ToolsetProjects toolsets.Method = "twprojects-projects"
	// ToolsetTasks covers task and tasklist management.
	ToolsetTasks toolsets.Method = "twprojects-tasks"
	// ToolsetPeople covers users, companies, teams, skills, and job roles.
	ToolsetPeople toolsets.Method = "twprojects-people"
	// ToolsetPlanning covers resource-scheduler allocations and workload.
	ToolsetPlanning toolsets.Method = "twprojects-planning"
	// ToolsetTime covers timelogs, timers, and calendars.
	ToolsetTime toolsets.Method = "twprojects-time"
	// ToolsetContent covers comments, notebooks, milestones, tags, activities, and budgets.
	ToolsetContent toolsets.Method = "twprojects-content"
)

func init() {
	toolsets.RegisterMethod(ToolsetProjects)
	toolsets.RegisterMethod(ToolsetTasks)
	toolsets.RegisterMethod(ToolsetPeople)
	toolsets.RegisterMethod(ToolsetPlanning)
	toolsets.RegisterMethod(ToolsetTime)
	toolsets.RegisterMethod(ToolsetContent)
}

// DefaultToolsetGroup creates a default ToolsetGroup for Teamwork Projects.
func DefaultToolsetGroup(readOnly, allowDelete bool, engine *twapi.Engine) *toolsets.ToolsetGroup {
	group := toolsets.NewToolsetGroup(readOnly).SetNamespace("twprojects", "projects")

	// --- projects sub-toolset ---
	projectsWriteTools := []toolsets.ToolWrapper{
		FileCreate(engine),
		UploadURLCreate(engine),
		ProjectFileAdd(engine),
		FileVersionAdd(engine),
		FileUpdate(engine),
		ProjectCategoryCreate(engine),
		ProjectCategoryUpdate(engine),
		ProjectClone(engine),
		ProjectCreate(engine),
		ProjectMemberAdd(engine),
		ProjectMemberAddBatch(engine),
		ProjectTemplateCreate(engine),
		ProjectUpdate(engine),
		ProjectUpdateBatch(engine),
		CustomFieldCreate(engine),
		CustomFieldUpdate(engine),
		CustomFieldValueCreate(engine),
		CustomFieldValueCreateBatch(engine),
		CustomFieldValueUpdate(engine),
		CustomFieldValueUpdateBatch(engine),
		CustomItemCreate(engine),
		CustomItemUpdate(engine),
		CustomItemFieldCreate(engine),
		CustomItemFieldUpdate(engine),
		CustomItemRecordCreate(engine),
		CustomItemRecordCreateBatch(engine),
		CustomItemRecordUpdate(engine),
	}
	if allowDelete {
		projectsWriteTools = append(projectsWriteTools,
			ProjectCategoryDelete(engine),
			ProjectDelete(engine),
			CustomFieldDelete(engine),
			CustomFieldValueDelete(engine),
			CustomItemDelete(engine),
			CustomItemFieldDelete(engine),
			CustomItemRecordDelete(engine),
			CustomItemRecordBulkDelete(engine),
		)
	}
	projectsToolset := toolsets.NewToolset(ToolsetProjects, projectsDescription).
		AddWriteTools(projectsWriteTools...).
		AddReadTools(
			ProjectCount(engine),
			ProjectCategoryGet(engine),
			ProjectCategoryList(engine),
			ProjectGet(engine),
			ProjectList(engine),
			ProjectStatusUpdateList(engine),
			ProjectTemplateList(engine),
			CustomFieldGet(engine),
			CustomFieldList(engine),
			CustomFieldValueGet(engine),
			CustomFieldValueList(engine),
			CustomItemGet(engine),
			CustomItemList(engine),
			CustomItemFieldGet(engine),
			CustomItemFieldList(engine),
			CustomItemRecordGet(engine),
			CustomItemRecordList(engine),
		)
	group.AddToolset(projectsToolset)

	// --- tasks sub-toolset ---
	tasksWriteTools := []toolsets.ToolWrapper{
		TaskComplete(engine),
		TaskCompleteBatch(engine),
		TaskCreate(engine),
		TaskCreateBatch(engine),
		TaskMove(engine),
		TasklistCreate(engine),
		TasklistCreateBatch(engine),
		TasklistUpdate(engine),
		TaskUncomplete(engine),
		TaskUncompleteBatch(engine),
		TaskUpdate(engine),
		TaskUpdateBatch(engine),
		WorkflowCreate(engine),
		WorkflowUpdate(engine),
		WorkflowProjectLink(engine),
		WorkflowStageCreate(engine),
		WorkflowStageUpdate(engine),
		WorkflowStageTaskMove(engine),
	}
	if allowDelete {
		tasksWriteTools = append(tasksWriteTools,
			TaskDelete(engine),
			TasklistDelete(engine),
			WorkflowDelete(engine),
			WorkflowStageDelete(engine),
		)
	}
	tasksToolset := toolsets.NewToolset(ToolsetTasks, tasksDescription).
		AddWriteTools(tasksWriteTools...).
		AddReadTools(
			TaskCount(engine),
			TaskGet(engine),
			TaskList(engine),
			TasklistGet(engine),
			TasklistList(engine),
			WorkflowGet(engine),
			WorkflowList(engine),
			WorkflowStageGet(engine),
			WorkflowStageList(engine),
		)
	tasksToolset.AddPrompts(TaskSkillsAndRolesPrompt(engine))
	group.AddToolset(tasksToolset)

	// --- people sub-toolset ---
	peopleWriteTools := []toolsets.ToolWrapper{
		CompanyCreate(engine),
		CompanyCreateBatch(engine),
		CompanyUpdate(engine),
		JobRoleCreate(engine),
		JobRoleUpdate(engine),
		JobRoleSetUser(engine),
		JobRoleClearUser(engine),
		SkillCreate(engine),
		SkillUpdate(engine),
		TeamCreate(engine),
		TeamUpdate(engine),
		UserCreate(engine),
		UserCreateBatch(engine),
		UserUpdate(engine),
	}
	if allowDelete {
		peopleWriteTools = append(peopleWriteTools,
			CompanyDelete(engine),
			JobRoleDelete(engine),
			SkillDelete(engine),
			TeamDelete(engine),
			UserDelete(engine),
		)
	}
	peopleToolset := toolsets.NewToolset(ToolsetPeople, peopleDescription).
		AddWriteTools(peopleWriteTools...).
		AddReadTools(
			CompanyGet(engine),
			CompanyList(engine),
			IndustryList(engine),
			JobRoleGet(engine),
			JobRoleList(engine),
			SkillGet(engine),
			SkillList(engine),
			TeamGet(engine),
			TeamList(engine),
			UserGet(engine),
			UserGetMe(engine),
			UserList(engine),
		)
	group.AddToolset(peopleToolset)

	// --- planning sub-toolset ---
	//
	// UsersWorkload lives here rather than in people: it and the allocation tools
	// are the two planes of resource planning, and reading one without the other
	// is how "how loaded is this person" gets answered from half the picture.
	planningWriteTools := []toolsets.ToolWrapper{
		AllocationCreate(engine),
		AllocationCreateBatch(engine),
		AllocationUpdate(engine),
		AllocationUpdateBatch(engine),
		AllocationTaskLink(engine),
		AllocationTaskUnlink(engine),
		// Restore is not gated with delete. It undoes a deletion rather than
		// performing one, and it acts on anything soft-deleted by any client, not
		// just what delete_allocation removed — so a deployment without deletes
		// still has plenty for it to recover. Gating it would also leave
		// list_allocations able to find deleted allocations, being a read tool,
		// with no way to act on them.
		AllocationRestore(engine),
		TaskSplitSet(engine),
	}
	if allowDelete {
		planningWriteTools = append(planningWriteTools,
			AllocationDelete(engine),
		)
	}
	planningToolset := toolsets.NewToolset(ToolsetPlanning, planningDescription).
		AddWriteTools(planningWriteTools...).
		AddReadTools(
			AllocationGet(engine),
			AllocationList(engine),
			UsersWorkload(engine),
			TaskSplitGet(engine),
		)
	group.AddToolset(planningToolset)

	// --- time sub-toolset ---
	timeWriteTools := []toolsets.ToolWrapper{
		TimelogCreate(engine),
		TimelogCreateBatch(engine),
		TimelogUpdate(engine),
		TimelogUpdateBatch(engine),
		TimelogBulkMove(engine),
		TimelogBillableBulkUpdate(engine),
		TimerComplete(engine),
		TimerCreate(engine),
		TimerPause(engine),
		TimerResume(engine),
		TimerUpdate(engine),
	}
	if allowDelete {
		timeWriteTools = append(timeWriteTools,
			TimelogDelete(engine),
			TimerDelete(engine),
		)
	}
	timeToolset := toolsets.NewToolset(ToolsetTime, timeDescription).
		AddWriteTools(timeWriteTools...).
		AddReadTools(
			TimelogCount(engine),
			CalendarEventList(engine),
			CalendarList(engine),
			ProjectBudgetList(engine),
			TasklistBudgetList(engine),
			TimelogGet(engine),
			TimelogList(engine),
			TimerGet(engine),
			TimerList(engine),
			SummarizeTimelogs(engine),
		)
	if !readOnly {
		timeToolset.AddResources(TimelogCreateAppResource())
	}
	group.AddToolset(timeToolset)

	// --- content sub-toolset ---
	contentWriteTools := []toolsets.ToolWrapper{
		CommentCreate(engine),
		CommentCreateBatch(engine),
		CommentUpdate(engine),
		NotebookCreate(engine),
		NotebookUpdate(engine),
		MilestoneCreate(engine),
		MilestoneUpdate(engine),
		TagCreate(engine),
		TagUpdate(engine),
		MessageCreate(engine),
		MessageUpdate(engine),
		MessageReplyCreate(engine),
		MessageReplyUpdate(engine),
		LinkCreate(engine),
		LinkUpdate(engine),
	}
	if allowDelete {
		contentWriteTools = append(contentWriteTools,
			CommentDelete(engine),
			MilestoneDelete(engine),
			NotebookDelete(engine),
			TagDelete(engine),
			MessageDelete(engine),
			MessageReplyDelete(engine),
			LinkDelete(engine),
		)
	}
	contentToolset := toolsets.NewToolset(ToolsetContent, contentDescription).
		AddWriteTools(contentWriteTools...).
		AddReadTools(
			MilestoneCount(engine),
			ActivityList(engine),
			CommentGet(engine),
			CommentList(engine),
			FileDownload(engine),
			FileGet(engine),
			FileList(engine),
			MilestoneGet(engine),
			MilestoneList(engine),
			NotebookGet(engine),
			NotebookList(engine),
			TagGet(engine),
			TagList(engine),
			MessageGet(engine),
			MessageList(engine),
			MessageReplyGet(engine),
			MessageReplyList(engine),
			LinkGet(engine),
			LinkList(engine),
			PrivacyGet(engine),
			Search(engine),
		)
	group.AddToolset(contentToolset)

	return group
}
