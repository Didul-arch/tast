import type { ID, Project, Status, Task } from '~/utils/types'

/** Data the shell needs on every screen: every project you can open (top-level and sub-projects),
 *  the Today count and the unread Inbox count. */
export function useWorkspace() {
  const projects = useState<Project[]>('projects', () => [])
  const todayCount = useState('today-count', () => 0)
  const inboxCount = useState('inbox-count', () => 0)

  async function refresh() {
    const [p, today, unread] = await Promise.all([
      api<Project[]>('/api/projects'),
      api<Task[]>('/api/today', { query: { date: todayStr() } }),
      api<{ unread: number }>('/api/notifications/unread'),
    ])
    projects.value = p
    todayCount.value = today.length
    inboxCount.value = unread.unread
  }

  const byId = (id: ID | null | undefined) => projects.value.find((p) => p.id === id)
  const tops = computed(() => projects.value.filter((p) => !p.parent_id))
  const childrenOf = (id: ID) => projects.value.filter((p) => p.parent_id === id)
  const rootOf = (id: ID | null | undefined): ID | undefined => { const p = byId(id); return p ? (p.parent_id ?? p.id) : undefined }
  // Colours follow top-level order; a sub-project wears its parent's colour.
  const order = computed<ID[]>(() => tops.value.map((p) => p.id))
  const colorOf = (id: ID | null | undefined) => projectColor(rootOf(id) ?? id, order.value)
  const nameOf = (id: ID | null | undefined) => byId(id)?.name ?? ''
  /** "Group assignment / Report" for a sub-project, else the name. */
  const pathOf = (id: ID | null | undefined) => {
    const p = byId(id)
    if (!p) return ''
    return p.parent_id ? `${nameOf(p.parent_id)} / ${p.name}` : p.name
  }
  const sidebarProjects = computed(() => tops.value.filter((p) => p.status !== 'done'))
  /** Projects a task or note can go in, parents followed by their sub-projects. */
  const pickable = computed(() => sidebarProjects.value.flatMap((p) => [p, ...childrenOf(p.id).filter((c) => c.status !== 'done')]))

  return { projects, sidebarProjects, pickable, todayCount, inboxCount, refresh, byId, childrenOf, rootOf, colorOf, nameOf, pathOf }
}

/** Statuses per top-level project, fetched once and shared (sub-projects use their parent's). */
export function useStatuses() {
  const cache = useState<Record<ID, Status[]>>('statuses', () => ({}))
  async function get(rootId: ID, force = false) {
    if (force || !cache.value[rootId]) cache.value[rootId] = await api<Status[]>(`/api/projects/${rootId}/statuses`)
    return cache.value[rootId]!
  }
  return { cache, get }
}

/** The project quick add last put something in, so the next capture lands there too (D11). */
export function useLastProject() {
  const last = useState<ID>('last-project', () => (import.meta.client ? localStorage.getItem('tast:last-project') ?? '' : ''))
  const remember = (id: ID) => { last.value = id; if (import.meta.client) localStorage.setItem('tast:last-project', id) }
  return { last, remember }
}

/** Members per project, fetched once and cached for names and avatar colours. */
export function useMembers() {
  const cache = useState<Record<ID, import('~/utils/types').Member[]>>('members', () => ({}))
  async function get(projectId: ID, force = false) {
    if (force || !cache.value[projectId]) {
      cache.value[projectId] = await api(`/api/projects/${projectId}/members`)
    }
    return cache.value[projectId]!
  }
  return { cache, get }
}

/** Calls fn every few seconds while the tab is visible, so others' changes show up (decision D8). */
export function usePolling(fn: () => unknown, ms = 10_000) {
  let timer: ReturnType<typeof setInterval> | undefined
  const tick = () => { if (document.visibilityState === 'visible') fn() }
  onMounted(() => {
    timer = setInterval(tick, ms)
    document.addEventListener('visibilitychange', tick)
  })
  onBeforeUnmount(() => {
    clearInterval(timer)
    document.removeEventListener('visibilitychange', tick)
  })
}

/** Quick add (N, the + New button, the phone's + button). */
export type QuickKind = 'task' | 'note' | 'project'

export function useQuickAdd() {
  const open = useState('quick-add-open', () => false)
  const kind = useState<QuickKind>('quick-add-kind', () => 'task')
  return { open, kind, show: (k: QuickKind = 'task') => { kind.value = k; open.value = true } }
}

// The file viewer: one overlay in the layout, opened from any list of files (← → step through it).
export type ViewDoc = { id: ID; name: string; kind: 'PDF' | 'IMG' | 'MD' }
export function useDocViewer() {
  const list = useState<ViewDoc[]>('doc-viewer-list', () => [])
  const at = useState('doc-viewer-at', () => -1)
  return {
    list, at,
    view: (docs: ViewDoc[], id: ID) => { list.value = docs.filter((d) => d.kind !== 'MD'); at.value = list.value.findIndex((d) => d.id === id) },
    close: () => { at.value = -1 },
  }
}
