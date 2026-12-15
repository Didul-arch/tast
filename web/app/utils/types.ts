// Shapes of the Go API's JSON (internal/domain).
export type ID = string
export type DateStr = string // YYYY-MM-DD

export interface User { id: ID; email: string; name: string; theme: Theme; created_at: string }
export type Theme = 'system' | 'light' | 'dark'

/** A sub-project has a top-level parent_id (one level only); it shares the parent's members and statuses. */
export interface Project {
  id: ID; parent_id: ID | null; name: string; status: 'active' | 'paused' | 'done'; description: string | null
  deadline: DateStr | null; created_at: string; updated_at: string; member_count?: number
}
export interface ProjectDetail extends Project { role: Role }
export type Role = 'owner' | 'member'
export interface Member { user_id: ID; name: string; email: string; role: Role; joined_at: string }

/** One step of a top-level project's workflow; position is the board's column order. */
export interface Status { id: ID; project_id: ID; name: string; color: string; position: number; is_done: boolean }
export interface Task {
  id: ID; project_id: ID; created_by: ID; assignee_id: ID | null; assigner_id: ID | null; title: string
  description: string | null; status_id: ID; done: boolean; start_date: DateStr | null; due_date: DateStr | null
  is_today: boolean; blocked_by: ID[]; note_ids: ID[]; file_ids: ID[]; created_at: string; updated_at: string
}
/** An uploaded PDF or image; open it at /api/files/{id}. */
export interface FileDoc { id: ID; project_id: ID; uploader_id: ID | null; name: string; mime: string; size: number; pinned: boolean; created_at: string }
export interface Note {
  id: ID; project_id: ID; author_id: ID; title: string; body: string; body_html?: string
  pinned: boolean; created_at: string; updated_at: string
}
export interface Activity {
  id: number; project_id: ID; project_name: string; actor_id: ID | null; actor_name: string | null
  action: string; detail: Record<string, unknown>; created_at: string
}
export interface TaskRef { id: ID; title: string; due_date: DateStr | null; assignee_id: ID | null }
export interface DashboardCard extends Project {
  total_tasks: number; done_tasks: number; percent: number; next_task: TaskRef | null
  days_left: number | null; last_activity_at: string | null; days_since_activity: number | null
  stalled: boolean; members: Member[]; sub_projects: number
}
export type NotificationKind = 'assigned' | 'deadline_changed' | 'member_joined' | 'removed' | 'note_edited' | 'ready_to_start' | 'file_linked'
export interface Notification {
  id: number; kind: NotificationKind; actor_id: ID | null; actor_name: string | null
  project_id: ID | null; project_path: string | null; task_id: ID | null; note_id: ID | null
  detail: { title?: string; due_date?: DateStr | null; waiting?: string; count?: number }; read: boolean; created_at: string
}
export interface SearchResult { tasks: Task[]; notes: Note[] }
export interface InviteInfo { project_name: string; owner_name: string }
export interface Meta { page: number; limit: number; total_page: number; total_count: number }
/** A personal access token for AI assistants (MCP); `token` is only there right after it is made. */
export interface ApiToken { id: ID; name: string; created_at: string; last_used_at: string | null; expires_at: string; token?: string }
