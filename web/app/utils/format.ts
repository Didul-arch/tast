import type { Activity, DateStr, ID, Notification } from './types'

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const MONTHS_LONG = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const DAY_MS = 86_400_000

/** Today in the user's time zone, as YYYY-MM-DD. The API needs it because only the browser knows the zone. */
export function todayStr(now = new Date()): DateStr {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`
}

function parseDay(d: DateStr): Date {
  const [y, m, day] = d.split('-').map(Number)
  return new Date(y!, m! - 1, day)
}

/** Whole days from today until d (negative when d is past). */
export function daysFrom(d: DateStr, today = todayStr()): number {
  return Math.round((parseDay(d).getTime() - parseDay(today).getTime()) / DAY_MS)
}

/** "30 Jan" */
export function shortDate(d: DateStr): string {
  const x = parseDay(d)
  return `${x.getDate()} ${MONTHS[x.getMonth()]}`
}

/** "3 Dec 2026" */
export function longDate(d: DateStr): string {
  const x = parseDay(d)
  return `${x.getDate()} ${MONTHS[x.getMonth()]} ${x.getFullYear()}`
}

/** "Sunday, 13 December" */
export function dayHeading(d: DateStr): string {
  const x = parseDay(d)
  return `${WEEKDAYS[x.getDay()]}, ${x.getDate()} ${MONTHS_LONG[x.getMonth()]}`
}

/** Due label for lists: "Today", "Tomorrow", "Friday" (this week), "15 Dec". */
export function dueLabel(d: DateStr | null): string {
  if (!d) return 'No date'
  const n = daysFrom(d)
  if (n === 0) return 'Today'
  if (n === 1) return 'Tomorrow'
  if (n < 0 && n > -7) return WEEKDAYS[parseDay(d).getDay()]!
  return shortDate(d)
}

export function isOverdue(d: DateStr | null, done = false): boolean {
  return !!d && !done && daysFrom(d) < 0
}

/** "today", "yesterday", "9 days ago" */
export function ago(iso: string, now = new Date()): string {
  const n = Math.max(0, Math.round((startOfDay(now) - startOfDay(new Date(iso))) / DAY_MS))
  if (n === 0) return 'today'
  if (n === 1) return 'yesterday'
  return `${n} days ago`
}
function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
}

/** "Added today", "Added 3 days ago" */
export function addedLabel(iso: string): string {
  return `Added ${ago(iso)}`
}

/** "DE" for Deedol, "RA" for Rina Ayu: first+last initials, or the first two letters of one word. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return '?'
  if (words.length === 1) return words[0]!.slice(0, 2).toUpperCase()
  return (words[0]![0]! + words[words.length - 1]![0]!).toUpperCase()
}

export function plural(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`
}

/** One readable line for an activity entry: 'You finished "Write related work"'. */
export function activityText(a: Activity & { count?: number }, meId: ID | undefined): string {
  if (a.count && a.count > 1 && a.action === 'task.created') {
    return `${a.actor_id && a.actor_id === meId ? 'You' : (a.actor_name ?? 'Someone')} added ${a.count} tasks`
  }
  const who = a.actor_id && a.actor_id === meId ? 'You' : (a.actor_name ?? 'Someone')
  const title = typeof a.detail.title === 'string' ? `"${a.detail.title}"` : ''
  const changes = Array.isArray(a.detail.changes) ? (a.detail.changes as string[]) : []
  switch (a.action) {
    case 'task.completed': return `${who} finished ${title}`
    case 'task.created': return `${who} added ${title}`
    case 'task.deleted': return `${who} deleted ${title}`
    case 'task.updated':
      if (changes.includes('assignee_id') && a.detail.assignee_id && a.detail.assignee_id === a.actor_id) return `${who} took ${title}`
      if (changes.includes('status')) return `${who} moved ${title} to ${typeof a.detail.status === 'string' && a.detail.status ? a.detail.status : 'a new status'}`
      if (changes.includes('assignee_id')) return `${who} reassigned ${title}`
      if (changes.includes('blocked_by')) return `${who} changed what ${title} waits for`
      if (changes.includes('documents')) return `${who} linked documents to ${title}`
      if (changes.includes('start_date') || changes.includes('due_date')) return `${who} changed the dates of ${title}`
      return `${who} edited ${title}`
    case 'note.created': return `${who} added the note ${title}`
    case 'note.updated': return `${who} edited the note ${title}`
    case 'note.deleted': return `${who} deleted the note ${title}`
    case 'file.uploaded': return `${who} uploaded ${typeof a.detail.name === 'string' ? `"${a.detail.name}"` : 'a file'}`
    case 'file.deleted': return `${who} deleted the file ${typeof a.detail.name === 'string' ? `"${a.detail.name}"` : ''}`
    case 'member.joined': return `${who} joined from the invite link`
    case 'member.left': return `${who} left the project`
    case 'member.removed': return `${who} removed a member`
    case 'invite.reset': return `${who} reset the invite link`
    case 'project.created': return `${who} created the project`
    case 'subproject.created': return `${who} created the sub-project ${title}`
    case 'statuses.updated': return `${who} changed the statuses`
    case 'project.updated': return `${who} updated the project`
    default: return `${who} made a change`
  }
}

/** Folds runs of "added a task" by one person in one project into a single entry. */
export function groupActivity(items: Activity[]): (Activity & { count: number })[] {
  const out: (Activity & { count: number })[] = []
  for (const a of items) {
    const last = out[out.length - 1]
    if (last && a.action === 'task.created' && last.action === a.action && last.actor_id === a.actor_id && last.project_id === a.project_id) last.count++
    else out.push({ ...a, count: 1 })
  }
  return out
}

/** What one Inbox line says, and its tag. Kinds match internal/consts (Notify*). */
export function notificationText(n: Notification): { text: string; tag: string; tone: 'warn' | 'accent' | 'plain' | 'ok' } {
  const who = n.actor_name ?? 'Someone'
  const title = n.detail.title ? `"${n.detail.title}"` : 'a task'
  const due = n.detail.due_date ? ` Due ${dueLabel(n.detail.due_date).toLowerCase() === 'today' ? 'today' : shortDate(n.detail.due_date)}.` : ''
  switch (n.kind) {
    case 'assigned': return { text: `${who} assigned you ${title}.${due}`, tag: 'Assigned to you', tone: 'accent' }
    case 'deadline_changed': {
      const what = n.detail.waiting ? `${title}, which "${n.detail.waiting}" waits for,` : title
      return {
        text: n.detail.due_date ? `${who} moved the deadline of ${what} to ${shortDate(n.detail.due_date)}.` : `${who} removed the deadline of ${what}.`,
        tag: 'Deadline changed', tone: 'warn',
      }
    }
    case 'ready_to_start': return { text: `${title} is ready to start: everything it waited for is done.${due}`, tag: 'Ready to start', tone: 'ok' }
    case 'file_linked': return { text: `${who} linked ${plural(n.detail.count ?? 1, 'document')} to ${title}.`, tag: 'File linked', tone: 'plain' }
    case 'member_joined': return { text: `${who} joined ${n.project_path ?? 'your project'} from the invite link.`, tag: 'Project access', tone: 'plain' }
    case 'removed': return { text: `${who} removed you from ${n.project_path ?? 'a project'}.`, tag: 'Project access', tone: 'plain' }
    case 'note_edited': return { text: `${who} edited your note ${title}.`, tag: 'Note edited', tone: 'plain' }
    default: return { text: `${who} made a change.`, tag: 'Update', tone: 'plain' }
  }
}

/** "240 KB", "1.2 MB" */
export function fileSize(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

/** The badge on a document: PDF, IMG or MD (a note). */
export function docKind(mime?: string): 'PDF' | 'IMG' | 'MD' {
  if (!mime) return 'MD'
  return mime === 'application/pdf' ? 'PDF' : 'IMG'
}

/** The day n days after d (n may be negative). */
export function addDays(d: DateStr, n: number): DateStr {
  const x = parseDay(d)
  x.setDate(x.getDate() + n)
  return todayStr(x)
}

/** Whole days from a to b. */
export function daysBetween(a: DateStr, b: DateStr): number {
  return Math.round((parseDay(b).getTime() - parseDay(a).getTime()) / 86_400_000)
}

/** A task's last day: its deadline, else its start date. */
export const endOf = (t: { start_date: DateStr | null; due_date: DateStr | null }) => t.due_date ?? t.start_date
