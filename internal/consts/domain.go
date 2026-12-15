package consts

// Keep these in sync with the CHECK constraints in migrations/.

// Project statuses.
const (
	ProjectStatusActive = "active"
	ProjectStatusPaused = "paused"
	ProjectStatusDone   = "done"
)

// DefaultStatuses are what every new top-level project starts with; sub-projects share their parent's.
var DefaultStatuses = []struct {
	Name, Color string
	IsDone      bool
}{
	{"To do", "#71717a", false},
	{"Doing", "#4f46e5", false},
	{"In review", "#9333ea", false},
	{"Done", "#15803d", true},
}

// StatusColorPattern is the only colour format a status accepts.
const StatusColorPattern = `^#[0-9a-fA-F]{6}$`

// Notification kinds. Keep in sync with web/app/utils/format.ts.
const (
	NotifyAssigned        = "assigned"         // someone assigned you a task
	NotifyDeadlineChanged = "deadline_changed" // someone moved the deadline of your task
	NotifyMemberJoined    = "member_joined"    // someone joined your project from the invite link
	NotifyRemoved         = "removed"          // you were removed from a project
	NotifyNoteEdited      = "note_edited"      // someone edited a note you wrote
	NotifyReadyToStart    = "ready_to_start"   // the last task yours waited for is done
	NotifyFileLinked      = "file_linked"      // someone linked documents to your task
)

// Membership roles.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// Themes.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Activity actions.
const (
	ActivityProjectCreated = "project.created"
	ActivityProjectUpdated = "project.updated"
	ActivitySubCreated     = "subproject.created"
	ActivityStatusesSaved  = "statuses.updated"
	ActivityMemberJoined   = "member.joined"
	ActivityMemberRemoved  = "member.removed"
	ActivityMemberLeft     = "member.left"
	ActivityInviteReset    = "invite.reset"
	ActivityTaskCreated    = "task.created"
	ActivityTaskUpdated    = "task.updated"
	ActivityTaskCompleted  = "task.completed"
	ActivityTaskDeleted    = "task.deleted"
	ActivityNoteCreated    = "note.created"
	ActivityNoteUpdated    = "note.updated"
	ActivityNoteDeleted    = "note.deleted"
	ActivityFileUploaded   = "file.uploaded"
	ActivityFileDeleted    = "file.deleted"
)

// Activity detail keys.
const (
	DetailTaskID  = "task_id"
	DetailNoteID  = "note_id"
	DetailTitle   = "title"
	DetailChanges = "changes"
	DetailUserID  = "user_id"
	DetailStatus  = "status"
	DetailAssign  = "assignee_id"
	DetailDueDate = "due_date"
	DetailWaiting = "waiting" // deadline_changed on a task the recipient's task waits for
	DetailCount   = "count"
	DetailFileID  = "file_id"
	DetailName    = "name"
)

// Field names used in validation messages and change lists.
const (
	FieldName     = "name"
	FieldStatus   = "status"
	FieldDesc     = "description"
	FieldParent   = "parent_id"
	FieldColor    = "color"
	FieldStatuses = "statuses"
	FieldDeadline = "deadline"
	FieldTitle    = "title"
	FieldBody     = "body"
	FieldDueDate  = "due_date"
	FieldStart    = "start_date"
	FieldBlocked  = "blocked_by"
	FieldDocs     = "documents"
	FieldFile     = "file"
	FieldIsToday  = "is_today"
	FieldAssignee = "assignee_id"
	FieldProject  = "project_id"
	FieldTheme    = "theme"
	FieldQuery    = "q"
	FieldDate     = "date"
)

// Limits and rules.
const (
	ProjectNameMaxLen = 200
	DescMaxLen        = 2000
	TaskDescMaxLen    = 20000 // Markdown, images included as links
	StatusNameMaxLen  = 40
	MaxStatuses       = 12
	NotificationsMax  = 100
	TaskTitleMaxLen   = 500
	NoteTitleMaxLen   = 200
	NoteBodyMaxBytes  = 512 << 10 // 512 KiB
	MaxBlockers       = 20
	MaxTaskDocs       = 30
	FileMaxBytes      = 20 << 20 // 20 MiB, per file
	FileNameMaxLen    = 200
	UserNameMaxLen    = 100
	TokenNameMaxLen   = 60
	SearchQueryMaxLen = 100
	SearchLimit       = 50
	RecentActivityMax = 40
	EmailMaxLen       = 254
	StalledAfterDays  = 7
	PercentScale      = 100
)

// Dates.
const (
	DateLayout = "2006-01-02"
	HoursInDay = 24
)

// Obsidian vault import and export.
const (
	VaultNoteExt        = ".md"
	VaultMaxUploadBytes = 20 << 20 // 20 MiB
	VaultMaxFiles       = 2000
	VaultUntitled       = "Untitled"
	VaultZipExt         = ".zip"
	VaultDefaultName    = "Imported vault"
	ImportTargetNew     = "new" // a new project named after the vault; otherwise a project ID
	VaultExportFilename = "tast-vault.zip"
	JSONExportFilename  = "tast-export.json"
	WikilinkHrefPrefix  = "/search?q="
)
