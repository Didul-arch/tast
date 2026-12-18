<script setup lang="ts">
import type { Activity, FileDoc, ID, Member, Note, ProjectDetail, Status, Task } from '~/utils/types'

// The project page, also used for each sub-project. A top-level project with sub-projects lists its
// tasks grouped by sub-project; otherwise by status. List or board, with status and person filters.
const route = useRoute()
const id = computed(() => route.params.id as string)
const { me } = useSession()
const { byId, childrenOf, refresh: refreshShell } = useWorkspace()
const { cache } = useMembers()
const { get: getStatuses, cache: statusCache } = useStatuses()

const { data: project, refresh: refreshProject, error } = await useAsyncData(`project-${id.value}`, () => api<ProjectDetail>(`/api/projects/${id.value}`))
const rootId = computed<ID>(() => project.value?.parent_id ?? id.value)
const isSub = computed(() => !!project.value?.parent_id)
const parent = computed(() => (project.value?.parent_id ? byId(project.value.parent_id) : undefined))

const { data: tasks, refresh: refreshTasks } = await useAsyncData(`tasks-${id.value}`, () => api<Task[]>(`/api/projects/${id.value}/tasks`), { default: () => [] })
const { data: notes, refresh: refreshNotes } = await useAsyncData(`notes-${id.value}`, () => api<Note[]>(`/api/projects/${id.value}/notes`), { default: () => [] })
const { data: files, refresh: refreshFiles } = await useAsyncData(`files-${id.value}`, () => api<FileDoc[]>(`/api/projects/${id.value}/files`), { default: () => [] })
const { data: members, refresh: refreshMembers } = await useAsyncData(`members-${id.value}`, () => api<Member[]>(`/api/projects/${id.value}/members`), { default: () => [] })
const { data: activity, refresh: refreshActivity } = await useAsyncData(`activity-${id.value}`, () => api<Activity[]>(`/api/projects/${id.value}/activity`, { query: { limit: 10 } }), { default: () => [] })
watch(members, (m) => { cache.value[rootId.value] = m }, { immediate: true })
const statuses = computed<Status[]>(() => statusCache.value[rootId.value] ?? [])
watch(rootId, (r) => getStatuses(r), { immediate: true })
const statusOf = (t: Task) => statuses.value.find((s) => s.id === t.status_id)
// Titles of the blockers a task still waits for (blockers can sit in another sub-project).
const waitingOn = (t: Task) => t.blocked_by.map((b) => tasks.value.find((x) => x.id === b)).filter((b) => b && !b.done).map((b) => b!.title)

// Owners can delete a project or sub-project; its tasks, notes and files go with it.
async function removeProject() {
  const p = project.value!
  const what = isSub.value ? `the sub-project "${p.name}"` : `"${p.name}" and all its sub-projects`
  if (!confirm(`Delete ${what}? Its tasks, notes and files are deleted too. This can't be undone.`)) return
  await api(`/api/projects/${p.id}`, { method: 'DELETE' })
  await refreshShell()
  await navigateTo(parent.value ? `/projects/${parent.value.id}` : '/')
}

const refreshAll = () => Promise.all([refreshProject(), refreshTasks(), refreshNotes(), refreshFiles(), refreshMembers(), refreshActivity()])
usePolling(refreshAll)

// ---------- Progress (sub-projects' tasks included) ----------
const doneCount = computed(() => tasks.value.filter((t) => t.done).length)
const percent = computed(() => (tasks.value.length ? Math.floor((doneCount.value * 100) / tasks.value.length) : 0))
const idleDays = computed(() => (activity.value[0] ? Math.floor((Date.now() - new Date(activity.value[0].created_at).getTime()) / 86_400_000) : 0))
const stalled = computed(() => idleDays.value >= 7)

// ---------- Filters ----------
const view = ref<'list' | 'board' | 'gantt'>('list')
const statusFilter = ref<ID>('')
const person = ref<string>('anyone')
const byPerson = computed(() => tasks.value.filter((t) => {
  switch (person.value) {
    case 'anyone': return true
    case 'me': return t.assignee_id === me.value?.id
    case 'byme': return t.assigner_id === me.value?.id
    case 'unassigned': return !t.assignee_id
    default: return t.assignee_id === person.value
  }
}))
const visible = computed(() => byPerson.value.filter((t) => !statusFilter.value || t.status_id === statusFilter.value))
const chips = computed(() => [
  { id: '', name: 'All', color: '', count: byPerson.value.length },
  ...statuses.value.map((s) => ({ id: s.id, name: s.name, color: s.color, count: byPerson.value.filter((t) => t.status_id === s.id).length })),
])

// ---------- List groups ----------
const children = computed(() => (isSub.value ? [] : childrenOf(id.value)))
const showDone = ref<Record<string, boolean>>({})
type Group = { key: string; title: string; to?: string; all: Task[]; items: Task[]; color?: string; hidden: number }
const groups = computed<Group[]>(() => {
  const mk = (key: string, title: string, all: Task[], extra: Partial<Group> = {}): Group => {
    const shown = visible.value.filter((t) => all.includes(t))
    const items = showDone.value[key] || statusFilter.value ? shown : shown.filter((t) => !t.done)
    return { key, title, all, items, hidden: shown.length - items.length, ...extra }
  }
  if (children.value.length) {
    const out = children.value.map((c) => mk(c.id, c.name, tasks.value.filter((t) => t.project_id === c.id), { to: `/projects/${c.id}` }))
    const main = tasks.value.filter((t) => t.project_id === id.value)
    if (main.length) out.push(mk('main', 'Not in a sub-project', main))
    return out
  }
  // No sub-projects: one group per status; done ones stay folded until asked for.
  return statuses.value.map((s) => {
    const all = tasks.value.filter((t) => t.status_id === s.id)
    const shown = visible.value.filter((t) => t.status_id === s.id)
    const folded = s.is_done && !showDone.value[s.id] && !statusFilter.value
    return { key: s.id, title: s.name, color: s.color, all, items: folded ? [] : shown, hidden: folded ? shown.length : 0 }
  }).filter((g) => !statusFilter.value || g.key === statusFilter.value)
})
const groupedBySub = computed(() => children.value.length > 0)

// ---------- Actions ----------
const share = ref(false)
const editStatuses = ref(false)
const taskModal = ref<{ task?: Task; statusId?: ID; after?: Task } | null>(null)
const tab = ref<'tasks' | 'notes' | 'activity'>('tasks')

async function after() { await Promise.all([refreshTasks(), refreshActivity(), refreshShell()]) }
async function toggle(t: Task) {
  await api(`/api/tasks/${t.id}`, { method: 'PATCH', body: { done: !t.done } })
  await after()
}
async function setDates(t: Task, start: string | null, due: string | null) {
  t.start_date = start // show the new bar right away
  t.due_date = due
  try {
    await api(`/api/tasks/${t.id}`, { method: 'PATCH', body: { start_date: start, due_date: due } })
  } finally { await after() }
}
async function moveTo(t: Task, statusId: ID) {
  t.status_id = statusId // show it in the new column right away
  await api(`/api/tasks/${t.id}`, { method: 'PATCH', body: { status_id: statusId } })
  await after()
}

const newSub = ref<string | null>(null)
async function addSub() {
  const name = newSub.value?.trim()
  if (!name) { newSub.value = null; return }
  const p = await api<{ id: ID }>('/api/projects', { method: 'POST', body: { name, parent_id: id.value } })
  newSub.value = null
  await Promise.all([refreshShell(), refreshActivity()])
  await navigateTo(`/projects/${p.id}`)
}

const editingDesc = ref(false)
const desc = ref('')
function startDesc() { desc.value = project.value?.description ?? ''; editingDesc.value = true }
async function saveDesc() {
  editingDesc.value = false
  if ((project.value?.description ?? '') === desc.value.trim()) return
  await api(`/api/projects/${id.value}`, { method: 'PATCH', body: { description: desc.value.trim() || null } })
  await refreshProject()
}
const subSummary = (all: Task[]) => {
  const d = all.filter((t) => t.done).length
  return { done: d, total: all.length, pct: all.length ? Math.floor((d * 100) / all.length) : 0 }
}
</script>

<template>
  <div v-if="error" class="card empty">This project doesn't exist, or you're not a member of it. <NuxtLink to="/" class="link">Back to the dashboard</NuxtLink></div>
  <div v-else-if="project" class="project">
    <!-- Phone header -->
    <div class="mtop mobile-only">
      <NuxtLink :to="parent ? `/projects/${parent.id}` : '/'" class="back" aria-label="Back"><Icon name="chevronLeft" :size="22" /></NuxtLink>
      <button class="btn btn-soft mshare" type="button" @click="share = true">Share</button>
    </div>

    <nav class="crumbs desktop-only">
      <NuxtLink to="/">Dashboard</NuxtLink> /
      <template v-if="parent"><NuxtLink :to="`/projects/${parent.id}`">{{ parent.name }}</NuxtLink> / </template>{{ project.name }}
    </nav>
    <header class="row phead">
      <h1 class="h1 grow truncate">{{ project.name }}</h1>
      <AvatarStack class="desktop-only" :members="members" size="lg" />
      <button class="btn btn-lg share desktop-only" type="button" @click="share = true"><Icon name="userPlus" :size="17" />Share</button>
      <button v-if="project.role === 'owner'" class="btn btn-lg pdel" type="button" :title="isSub ? 'Delete sub-project' : 'Delete project'"
        :aria-label="isSub ? 'Delete sub-project' : 'Delete project'" @click="removeProject"><Icon name="trash" :size="17" /></button>
    </header>

    <textarea v-if="editingDesc" v-model="desc" class="input descedit" rows="2" maxlength="2000" placeholder="What is this project for?" autofocus @blur="saveDesc" @keydown.enter.exact.prevent="saveDesc" />
    <p v-else class="desc" :class="{ blank: !project.description }" title="Click to edit" @click="startDesc">
      <template v-if="project.description">{{ project.description }}<template v-if="parent"> Part of {{ parent.name }}.</template></template>
      <template v-else>{{ parent ? `Part of ${parent.name}. Add a description` : 'Add a description' }}</template>
    </p>

    <div class="pline">
      <ProgressBar class="pbar" :percent="percent" :label="`${percent}%`" />
      <span class="desktop-only">{{ doneCount }} of {{ tasks.length }} tasks done<template v-if="children.length">, sub-projects included</template></span>
      <span v-if="project.deadline" class="desktop-only">Due {{ shortDate(project.deadline) }}</span>
      <span v-if="stalled" class="chip warn desktop-only">No activity for {{ idleDays }} days</span>
      <span class="mobile-only mcount">{{ percent }}%, {{ doneCount }} of {{ tasks.length }}</span>
    </div>

    <!-- Phone: sub-project summaries -->
    <div v-if="children.length" class="msubs mobile-only">
      <NuxtLink v-for="g in groups.filter((g) => g.to)" :key="g.key" :to="g.to!" class="msub">
        <b>{{ g.title }}</b><span>{{ subSummary(g.all).done }} of {{ subSummary(g.all).total }}, {{ subSummary(g.all).pct }}%</span>
      </NuxtLink>
    </div>

    <div class="segmented mtabs mobile-only">
      <button v-for="t in (['tasks', 'notes', 'activity'] as const)" :key="t" type="button" :class="{ on: tab === t }" @click="tab = t">
        {{ t[0]!.toUpperCase() + t.slice(1) }}
      </button>
    </div>

    <!-- Toolbar -->
    <div class="toolbar" :class="{ 'm-hidden': tab !== 'tasks' }">
      <div class="segmented views desktop-only">
        <button type="button" :class="{ on: view === 'list' }" @click="view = 'list'"><Icon name="list" :size="16" />List</button>
        <button type="button" :class="{ on: view === 'board' }" @click="view = 'board'"><Icon name="board" :size="16" />Board</button>
        <button type="button" :class="{ on: view === 'gantt' }" @click="view = 'gantt'"><Icon name="gantt" :size="16" />Gantt</button>
      </div>
      <div class="chips-row" role="tablist" aria-label="Status filter">
        <button v-for="c in chips" :key="c.id" type="button" class="fchip" :class="{ on: statusFilter === c.id }" @click="statusFilter = c.id">
          <span v-if="c.color" class="dot dot-sm" :style="{ background: c.color }" />{{ c.name }} <span class="n">{{ c.count }}</span>
        </button>
      </div>
      <div class="tools">
        <select v-model="person" class="select person" aria-label="Filter by person">
          <option value="anyone">Anyone</option>
          <option value="me">Assigned to me</option>
          <option value="byme">Assigned by me</option>
          <option v-for="m in members.filter((m) => m.user_id !== me?.id)" :key="m.user_id" :value="m.user_id">{{ m.name }}</option>
          <option value="unassigned">Unassigned</option>
        </select>
        <button class="btn btn-lg desktop-only" type="button" @click="editStatuses = true"><Icon name="sliders" :size="16" />Statuses</button>
        <button class="btn btn-primary btn-lg desktop-only" type="button" @click="taskModal = {}"><Icon name="plus" :size="17" />New task</button>
      </div>
    </div>

    <BoardView v-if="view === 'board'" class="desktop-only boardwrap" :tasks="visible" :statuses="statuses.filter((s) => !statusFilter || s.id === statusFilter)"
      :members="members" :show-project="children.length > 0" @open="(t) => navigateTo(`/tasks/${t.id}`)" @add="(s) => (taskModal = { statusId: s })" @move="moveTo" />
    <GanttView v-if="view === 'gantt'" class="desktop-only boardwrap" :tasks="visible" :all-tasks="tasks" :statuses="statuses" :members="members"
      :project="project" :children="children" @open="(t) => navigateTo(`/tasks/${t.id}`)" @dates="setDates" />

    <div class="cols" :class="{ boardmode: view !== 'list' }">
      <section class="left" :class="{ 'm-hidden': tab !== 'tasks', 'd-hidden': view !== 'list' }">
        <template v-for="g in groups" :key="g.key">
          <div class="ghead">
            <template v-if="groupedBySub">
              <h2 class="gtitle">{{ g.title }}</h2>
              <ProgressBar class="gbar" :percent="subSummary(g.all).pct" />
              <span class="gcount">{{ subSummary(g.all).done }} of {{ subSummary(g.all).total }} done</span>
            </template>
            <template v-else>
              <span class="dot dot-sm" :style="{ background: g.color }" /><h2 class="gtitle small">{{ g.title }}</h2><span class="gcount">{{ g.all.filter((t) => visible.includes(t)).length }}</span>
            </template>
            <span class="grow" />
            <button v-if="groupedBySub && (g.hidden || showDone[g.key])" type="button" class="gbtn" @click="showDone[g.key] = !showDone[g.key]">
              {{ showDone[g.key] ? 'Hide done' : `Show ${g.hidden} done` }}
            </button>
            <NuxtLink v-if="g.to" :to="g.to" class="link gopen">Open <Icon name="chevronRight" :size="14" /></NuxtLink>
          </div>
          <div v-if="g.items.length" class="list">
            <TaskRow v-for="t in g.items" :key="t.id" :task="t" variant="project" :members="members" :status="statusOf(t)" :hide-status="!groupedBySub" :waiting-on="waitingOn(t)"
              @toggle="toggle" @open="navigateTo(`/tasks/${t.id}`)" @next="taskModal = { after: t }" />
          </div>
          <button v-else-if="!groupedBySub && g.hidden" type="button" class="btn hiddenbtn" @click="showDone[g.key] = true">Show {{ plural(g.hidden, 'hidden task') }}</button>
          <p v-else-if="!g.hidden" class="nofilter">{{ g.all.length ? 'No tasks here for this filter.' : 'No tasks yet.' }}</p>
        </template>

        <template v-if="!isSub">
          <form v-if="newSub !== null" class="row subform" @submit.prevent="addSub">
            <input v-model="newSub" class="input" placeholder="Sub-project name, like Report" autofocus @keydown.esc="newSub = null">
            <button class="btn btn-primary" type="submit">Add</button>
            <button class="btn" type="button" @click="newSub = null">Cancel</button>
          </form>
          <button v-else type="button" class="btn dashed" @click="newSub = ''">
            <Icon name="plus" :size="16" />{{ children.length ? 'New sub-project' : 'Split into sub-projects' }}
          </button>
        </template>
      </section>

      <aside class="right">
        <DocumentsPanel :class="{ 'm-hidden': tab !== 'notes' }" :project-id="id" :notes="notes" :files="files" :tasks="tasks" :members="members"
          @changed="refreshNotes(); refreshFiles(); refreshActivity()" />
        <section class="act" :class="{ 'm-hidden': tab !== 'activity' }">
          <h2 class="side-label desktop-only">Activity</h2>
          <ActivityList :items="activity" :members-of="() => members" />
        </section>
      </aside>
    </div>

    <button class="fab mobile-only" type="button" aria-label="New task" @click="taskModal = {}"><Icon name="plus" :size="24" /></button>

    <ShareModal v-if="share" :project="{ ...project, id: rootId, name: parent?.name ?? project.name }" :members="members" @close="share = false" @changed="refreshAll(); refreshShell()" />
    <StatusesModal v-if="editStatuses" :root-id="rootId" @close="editStatuses = false" @saved="refreshAll()" />
    <TaskModal v-if="taskModal" :task="taskModal.task" :project-id="id" :status-id="taskModal.statusId" :after="taskModal.after" @close="taskModal = null" @saved="after(); refreshFiles()" />
  </div>
</template>

<style scoped>
.crumbs { margin-bottom: 18px; }
.phead { gap: 14px; min-height: 46px; }
.share { margin-left: 4px; height: 46px; padding: 0 17px; font-size: 15px; }
.desc { margin-top: 12px; max-width: 760px; font-size: 16px; line-height: 25px; color: var(--text-2); cursor: text; }
.desc.blank { color: var(--faint); }
.descedit { margin-top: 12px; max-width: 760px; height: auto; padding: 8px 12px; font-size: 16px; line-height: 24px; resize: vertical; }
.pline { margin-top: 14px; display: flex; flex-wrap: wrap; align-items: center; gap: 8px 20px; font-size: 15px; color: var(--muted); }
.pbar { width: 270px; flex: none; gap: 11px; }
.pbar :deep(.pct) { font-size: 15px; font-weight: 600; color: var(--text); min-width: 34px; }
.pline .chip { font-size: 13px; height: 22px; }

.toolbar { margin-top: 26px; display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.views button { display: inline-flex; align-items: center; gap: 7px; }
.chips-row { display: flex; gap: 8px; flex-wrap: wrap; }
.fchip { display: inline-flex; align-items: center; gap: 6px; height: 38px; padding: 0 13px; border-radius: 999px; border: 1px solid var(--border); background: var(--surface); font-size: 14px; color: var(--text-2); white-space: nowrap; }
.fchip .n { color: var(--faint); }
.fchip.on { background: var(--text); border-color: var(--text); color: var(--bg); font-weight: 500; }
.fchip.on .n { color: inherit; opacity: 0.7; }
.tools { margin-left: auto; display: flex; gap: 10px; align-items: center; }
.person { height: 46px; min-width: 176px; border-radius: 10px; font-size: 15px; }
.tools .btn-lg { height: 46px; }

.boardwrap { margin-top: 22px; }
.cols { margin-top: 26px; display: grid; grid-template-columns: minmax(0, 1fr) 292px; gap: 26px; align-items: start; }
.cols.boardmode { margin-top: 30px; }
.d-hidden { display: none; }
.ghead { display: flex; align-items: center; gap: 10px; margin: 0 0 10px; min-height: 26px; }
.left > .ghead ~ .ghead, .list + .ghead, .nofilter + .ghead, .hiddenbtn + .ghead { margin-top: 22px; }
.gtitle { font-size: 16px; font-weight: 600; color: var(--text); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.gtitle.small { font-size: 14px; font-weight: 500; }
.gbar { width: 76px; flex: none; }
.gbar :deep(.pct) { display: none; }
.gcount { font-size: 13px; color: var(--muted); white-space: nowrap; }
.gbtn { font-size: 14px; color: var(--text-2); white-space: nowrap; }
.gbtn:hover { color: var(--text); text-decoration: underline; }
.gopen { display: inline-flex; align-items: center; gap: 2px; font-size: 14px; }
.nofilter { padding: 12px 15px; border: 1px dashed var(--border); border-radius: var(--r-card); font-size: 14px; color: var(--muted); }
.hiddenbtn { height: 40px; }
.dashed { margin-top: 22px; height: 44px; border-style: dashed; gap: 8px; color: var(--text-2); }
.subform { margin-top: 22px; gap: 8px; }
.subform .input { height: 40px; font-size: 14px; }

.side-head { justify-content: space-between; margin-bottom: 11px; }
.side-label { font-size: 16px; line-height: 22px; font-weight: 500; color: var(--text-2); }
.side-label .n { color: var(--muted); font-weight: 400; }
.act .side-label { margin-bottom: 11px; }
.notes { display: flex; flex-direction: column; gap: 10px; }
.act { margin-top: 24px; }
.right :deep(.alist) { padding: 6px 16px; }
.fab { position: fixed; right: 20px; bottom: calc(84px + env(safe-area-inset-bottom)); width: 56px; height: 56px; border-radius: 18px; background: var(--accent); color: #fff; display: grid; place-items: center; box-shadow: var(--shadow-fab); }
@media (max-width: 1100px) {
  .cols { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 767px) {
  .mtop { display: flex !important; justify-content: space-between; align-items: center; margin: -2px 0 16px; }
  .back { color: var(--text); padding: 6px; margin-left: -6px; }
  .mshare { height: 40px; padding: 0 16px; font-size: 15px; border-radius: 10px; }
  .h1 { font-size: 28px; }
  .desc { font-size: 15px; line-height: 22px; margin-top: 8px; }
  .pbar { flex: 1; width: auto; }
  .pbar :deep(.pct) { display: none; }
  .mcount { font-size: 14px; font-weight: 600; color: var(--text); }
  .msubs { display: flex !important; gap: 8px; overflow-x: auto; margin-top: 14px; }
  .msub { flex: none; display: flex; flex-direction: column; padding: 8px 11px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); font-size: 12px; color: var(--muted); }
  .msub b { font-size: 13px; color: var(--text); font-weight: 600; }
  .mtabs { display: flex !important; width: 100%; margin-top: 16px; }
  .mtabs button { flex: 1; }
  .toolbar { margin-top: 14px; }
  .chips-row { flex-wrap: nowrap; overflow-x: auto; width: 100%; padding-bottom: 4px; scrollbar-width: none; }
  .gbar { display: none; }
  .fchip { height: 34px; font-size: 13px; }
  .tools { margin-left: 0; width: 100%; }
  .person { flex: 1; height: 40px; }
  .cols { margin-top: 16px; }
  .m-hidden { display: none; }
  .d-hidden { display: block; }
  .act { margin-top: 0; }
}
.pdel { width: 44px; padding: 0; justify-content: center; color: var(--muted); }
.pdel:hover { color: var(--warn-text); }
</style>
