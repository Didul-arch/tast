<script setup lang="ts">
import type { FileDoc, ID, Member, Note, Status, Task } from '~/utils/types'

// New task (pass projectId, optionally statusId) or edit (pass task). Only the title is required.
// The sub-project list is the top-level project and its sub-projects; the assigner is set by the server.
// Order and files pick from the whole top-level project, as the server allows.
// after: start a new task as the next step of that one (it waits on it and starts the day after).
// page: the task's own page (/tasks/:id) instead of a modal. It saves by itself, like Obsidian.
const props = defineProps<{ task?: Task; projectId?: ID; statusId?: ID; after?: Task; page?: boolean }>()
const emit = defineEmits<{ close: []; saved: [Task] }>()
const { byId, childrenOf, rootOf, refresh } = useWorkspace()
const { get: getMembers } = useMembers()
const { get: getStatuses } = useStatuses()
const { me } = useSession()

const editing = !!props.task
const title = ref(props.task?.title ?? '')
const description = ref(props.task?.description ?? '')
const afterEnd = props.after && endOf(props.after)
const start = ref(props.task?.start_date ?? (afterEnd ? addDays(afterEnd, 1) : ''))
const due = ref(props.task?.due_date ?? '')
const blockedBy = ref<ID[]>([...(props.task?.blocked_by ?? (props.after ? [props.after.id] : []))])
const noteIds = ref<ID[]>([...(props.task?.note_ids ?? [])])
const fileIds = ref<ID[]>([...(props.task?.file_ids ?? [])])
const rootTasks = ref<Task[]>([])
const rootNotes = ref<Note[]>([])
const rootFiles = ref<FileDoc[]>([])
const uploading = ref(false)
const picker = ref<HTMLInputElement>()
const statusId = ref(props.task?.status_id ?? props.statusId ?? '')
const projectId = ref<ID>(props.task?.project_id ?? props.after?.project_id ?? props.projectId ?? '')
const assigneeId = ref(props.task?.assignee_id ?? props.after?.assignee_id ?? '')
const isToday = ref(props.task?.is_today ?? false)
const members = ref<Member[]>([])
const statuses = ref<Status[]>([])
const error = ref('')
const saving = ref(false)
const saved = ref(false)
const Shell = resolveComponent('Modal')
const projectLink = computed(() => `/projects/${projectId.value}`)

const root = computed(() => rootOf(projectId.value) ?? projectId.value)
const places = computed(() => {
  const r = byId(root.value)
  return r ? [{ id: r.id, label: `None (${r.name})` }, ...childrenOf(r.id).map((c) => ({ id: c.id, label: c.name }))] : []
})
watch(root, async (r) => {
  if (!r) return
  ;[members.value, statuses.value, rootTasks.value, rootNotes.value, rootFiles.value] = await Promise.all([
    getMembers(r), getStatuses(r),
    api<Task[]>(`/api/projects/${r}/tasks`), api<Note[]>(`/api/projects/${r}/notes`), api<FileDoc[]>(`/api/projects/${r}/files`),
  ])
  if (!statuses.value.some((s) => s.id === statusId.value)) statusId.value = statuses.value[0]?.id ?? ''
}, { immediate: true })

// Tasks this one may wait for: others in the project that don't already wait on it (directly).
const blockerOptions = computed(() => rootTasks.value.filter((t) => t.id !== props.task?.id && !blockedBy.value.includes(t.id) && !t.blocked_by.includes(props.task?.id ?? '')))
const taskOf = (id: ID) => rootTasks.value.find((t) => t.id === id)
const titleOf = (id: ID) => taskOf(id)?.title ?? 'A task'
// Tasks that wait on this one.
const nextTasks = computed(() => (props.task ? rootTasks.value.filter((t) => t.blocked_by.includes(props.task!.id)) : []))
const picking = ref(false)
const moved = ref('')
const changedOthers = ref(false)
const docs = computed(() => [
  ...rootNotes.value.map((n) => ({ key: `n:${n.id}`, id: n.id, name: n.title, kind: 'MD' as const })),
  ...rootFiles.value.map((f) => ({ key: `f:${f.id}`, id: f.id, name: f.name, kind: docKind(f.mime) })),
])
const { view } = useDocViewer()
const linked = computed(() => docs.value.filter((d) => (d.kind === 'MD' ? noteIds.value : fileIds.value).includes(d.id)))
const docOptions = computed(() => docs.value.filter((d) => !linked.value.includes(d)))
function addBlocker(e: Event) {
  const el = e.target as HTMLSelectElement
  if (el.value) { blockedBy.value.push(el.value); fitDates() }
  el.value = ''
  picking.value = false
}
// Like the server: start after the open tasks it waits on, keeping the task's length.
function fitDates() {
  const first = start.value || due.value
  if (!first) return
  const ends = blockedBy.value.map(taskOf).filter((b): b is Task => !!b && !b.done).map(endOf).filter((d): d is string => !!d)
  const latest = ends.sort().at(-1)
  if (!latest || first > latest) return
  const n = daysBetween(first, latest) + 1
  if (start.value) start.value = addDays(start.value, n)
  if (due.value) due.value = addDays(due.value, n)
  const by = blockedBy.value.map(taskOf).find((b) => b && endOf(b) === latest)
  moved.value = `Dates moved to start after "${by?.title ?? 'that task'}".`
}
// Quick chain: each step waits on the one before and starts the day after it.
const nextTitle = ref('')
const chainFrom = ref<Task | undefined>(props.task)
const chainAdded = ref<string[]>([])
async function addNext() {
  const t = nextTitle.value.trim()
  const prev = chainFrom.value
  if (!t || !prev) return
  error.value = ''
  const end = endOf(prev)
  try {
    const n = await api<Task>('/api/tasks', { method: 'POST', body: {
      title: t, project_id: prev.project_id, assignee_id: prev.assignee_id, blocked_by: [prev.id], start_date: end ? addDays(end, 1) : null,
    } })
    rootTasks.value.push(n)
    chainAdded.value.push(n.title)
    chainFrom.value = n
    nextTitle.value = ''
    changedOthers.value = true
  } catch (err) { error.value = (err as Error).message }
}
async function unlinkNext(n: Task) {
  const blocked_by = n.blocked_by.filter((x) => x !== props.task!.id)
  await api(`/api/tasks/${n.id}`, { method: 'PATCH', body: { blocked_by } })
  n.blocked_by = blocked_by
  changedOthers.value = true
}
function close() {
  if (changedOthers.value && props.task) emit('saved', props.task)
  emit('close')
}
function linkDoc(e: Event) {
  const el = e.target as HTMLSelectElement
  const d = docs.value.find((x) => x.key === el.value)
  if (d) (d.kind === 'MD' ? noteIds : fileIds).value.push(d.id)
  el.value = ''
  linking.value = false
}
function unlink(d: { id: ID; kind: string }) {
  const list = d.kind === 'MD' ? noteIds : fileIds
  list.value = list.value.filter((x) => x !== d.id)
}
function onUploaded(f: FileDoc) { rootFiles.value.unshift(f); fileIds.value.push(f.id) }
async function upload(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  error.value = ''
  uploading.value = true
  try {
    const f = await uploadFile(projectId.value, file)
    rootFiles.value.unshift(f)
    fileIds.value.push(f.id)
  } catch (err) { error.value = (err as Error).message } finally { uploading.value = false }
}

// The page's header: where it sits, and the chips under the title.
const crumbs = computed(() => [byId(root.value), root.value !== projectId.value ? byId(projectId.value) : undefined].filter((p) => !!p))
const status = computed(() => statuses.value.find((s) => s.id === statusId.value))
const dateChip = computed(() => {
  if (start.value && due.value) {
    const sameMonth = start.value.slice(0, 7) === due.value.slice(0, 7)
    return `${sameMonth ? Number(start.value.slice(8)) : shortDate(start.value)} → ${shortDate(due.value)}`
  }
  return due.value ? `Due ${shortDate(due.value)}` : start.value ? `From ${shortDate(start.value)}` : ''
})
const waitingOn = computed(() => {
  const open = blockedBy.value.map(taskOf).filter((b): b is Task => !!b && !b.done)
  return open.length ? `Waiting on ${open[0]!.title}${open.length > 1 ? ` +${open.length - 1}` : ''}` : ''
})
const assignedBy = computed(() => {
  const by = props.task?.assigner_id
  if (!assigneeId.value) return ''
  if (!by || props.task?.assignee_id !== assigneeId.value || by === me.value?.id) return 'You'
  return members.value.find((m) => m.user_id === by)?.name ?? 'Someone'
})
const assignee = computed(() => members.value.find((m) => m.user_id === assigneeId.value))
const linking = ref(false)

const assignerNote = computed(() => {
  if (!assigneeId.value) return ''
  if (editing && props.task?.assignee_id === assigneeId.value && props.task?.assigner_id) {
    const by = props.task.assigner_id === me.value?.id ? 'you' : members.value.find((m) => m.user_id === props.task!.assigner_id)?.name ?? 'someone'
    return `Assigned by ${by}.`
  }
  return 'Assigned by you. This is set automatically.'
})

const body = computed(() => ({
  title: title.value.trim(), description: description.value.trim() || null, start_date: start.value || null, due_date: due.value || null,
  blocked_by: [...blockedBy.value], note_ids: [...noteIds.value], file_ids: [...fileIds.value],
  status_id: statusId.value, project_id: projectId.value, assignee_id: assigneeId.value || null, is_today: isToday.value,
}))
// On the page, any change saves shortly after typing stops, and once more on the way out.
let timer: ReturnType<typeof setTimeout> | undefined
const dirty = ref(false)
if (props.page) {
  watch(body, () => { dirty.value = true; saved.value = false; clearTimeout(timer); timer = setTimeout(autosave, 700) }, { deep: true })
  onBeforeUnmount(() => { clearTimeout(timer); if (dirty.value) save() })
}
async function autosave() {
  if (saving.value) { timer = setTimeout(autosave, 300); return }
  await save()
}

async function save() {
  error.value = ''
  if (!title.value.trim()) { error.value = 'Give the task a title.'; return }
  saving.value = true
  dirty.value = false
  try {
    const t = editing
      ? await api<Task>(`/api/tasks/${props.task!.id}`, { method: 'PATCH', body: body.value })
      : await api<Task>('/api/tasks', { method: 'POST', body: body.value })
    await refresh()
    emit('saved', t)
    if (props.page) saved.value = !dirty.value
    else emit('close')
  } catch (e) { error.value = (e as Error).message; dirty.value = true } finally { saving.value = false }
}
async function remove() {
  if (!props.task || !confirm(`Delete "${props.task.title}"? This can't be undone.`)) return
  await api(`/api/tasks/${props.task.id}`, { method: 'DELETE' })
  await refresh()
  emit('saved', props.task); emit('close')
}
</script>

<template>
  <component :is="page ? 'div' : Shell" v-bind="page ? {} : { title: editing ? 'Edit task' : 'New task', width: 586 }" @close="close">
    <form class="tm" :class="{ page }" @submit.prevent="save">
      <div v-if="page" class="row head">
        <nav class="pcrumbs" aria-label="Where this task is">
          <template v-for="(p, i) in crumbs" :key="p!.id"><span v-if="i" class="sep">/</span><NuxtLink :to="`/projects/${p!.id}`">{{ p!.name }}</NuxtLink></template>
        </nav>
        <span class="savedmsg" :class="{ bad: error }">{{ error ? 'Not saved' : saving || dirty ? 'Saving…' : saved ? 'Saved' : '' }}</span>
      </div>
      <div v-else class="row head">
        <h2 class="mtitle">{{ editing ? 'Edit task' : 'New task' }}</h2>
        <NuxtLink v-if="editing" :to="`/tasks/${task!.id}`" class="olink full">Open as page</NuxtLink>
        <button class="x" type="button" aria-label="Close" @click="close"><Icon name="x" :size="20" /></button>
      </div>
      <input ref="picker" type="file" accept="application/pdf,image/png,image/jpeg,image/webp" hidden @change="upload">
      <div class="fields">
        <div class="tmain">
        <label v-if="page" class="ptitle-wrap"><span class="sr-only">Title</span><textarea v-model="title" class="ptitle" rows="1" @keydown.enter.prevent /></label>
        <div v-if="page" class="chips">
          <span v-if="status" class="pchip"><span class="sdot" :style="{ background: status.color }" />{{ status.name }}</span>
          <span v-if="dateChip" class="pchip">{{ dateChip }}</span>
          <span v-if="waitingOn" class="pchip wait"><span class="truncate">{{ waitingOn }}</span></span>
        </div>
        <label v-else class="f">Title <input v-model="title" class="input" autofocus></label>
        <div class="f">
          <span v-if="!page">Description <span class="opt">(optional)</span></span>
          <MarkdownEditor v-model="description" :project-id="projectId" :bare="page" :placeholder="page ? 'Write anything: steps, links, - [ ] checklists. Paste screenshots.' : 'What needs doing, links, screenshots…'" @uploaded="onUploaded" />
        </div>
        </div>
        <div v-if="page" class="tside pside">
          <div class="psec props">
            <label class="prow">Status
              <select v-model="statusId" class="pval">
                <option v-for="s in statuses" :key="s.id" :value="s.id">{{ s.name }}</option>
              </select>
            </label>
            <label class="prow">Assignee
              <span class="pval-wrap"><Avatar v-if="assignee" :name="assignee.name" :color="personColor(assignee.user_id, members, me?.id)" size="sm" />
                <select v-model="assigneeId" class="pval">
                  <option value="">Nobody</option>
                  <option v-for="m in members" :key="m.user_id" :value="m.user_id">{{ m.user_id === me?.id ? `${m.name} (you)` : m.name }}</option>
                </select>
              </span>
            </label>
            <div v-if="assignedBy" class="prow">Assigned by <span class="ptext">{{ assignedBy }}</span></div>
            <label class="prow">Sub-project
              <select v-model="projectId" class="pval">
                <option v-for="p in places" :key="p.id" :value="p.id">{{ p.label }}</option>
              </select>
            </label>
            <label class="prow">Start <input v-model="start" class="pval" type="date" :max="due || undefined"></label>
            <label class="prow">Deadline <input v-model="due" class="pval" type="date" :min="start || undefined"></label>
            <label class="prow wide">Picked for today <input v-model="isToday" class="check pcheck" type="checkbox"></label>
          </div>
          <div class="psec">
            <p class="ph">Order</p>
            <p class="phint">{{ blockedBy.length ? 'Starts once these are done. If they run late, its dates move along.' : 'Can start any time.' }}</p>
            <p v-if="blockedBy.length" class="pk">After</p>
            <div v-for="b in blockedBy" :key="b" class="prow-item" :class="{ isdone: taskOf(b)?.done }">
              <Icon v-if="taskOf(b)?.done" name="check" :size="14" /><span v-else class="sdot" :style="{ background: statuses.find((s) => s.id === taskOf(b)?.status_id)?.color }" />
              <NuxtLink :to="`/tasks/${b}`" class="truncate grow">{{ titleOf(b) }}</NuxtLink>
              <span v-if="!taskOf(b)?.done && taskOf(b) && endOf(taskOf(b)!)" class="when">ends {{ shortDate(endOf(taskOf(b)!)!) }}</span>
              <button type="button" :aria-label="`Stop waiting for ${titleOf(b)}`" @click="blockedBy = blockedBy.filter((x) => x !== b); moved = ''"><Icon name="x" :size="16" /></button>
            </div>
            <button v-if="!picking" type="button" class="plink" :disabled="!blockerOptions.length" @click="picking = true">+ Wait for another task</button>
            <select v-else class="select psel" autofocus @change="addBlocker" @blur="picking = false">
              <option value="">Pick the task it waits for</option>
              <option v-for="t in blockerOptions" :key="t.id" :value="t.id">{{ t.title }}</option>
            </select>
            <p v-if="moved" class="moved">{{ moved }}</p>
            <p class="pk">Then</p>
            <div v-for="n in nextTasks" :key="n.id" class="prow-item">
              <span class="sdot" :style="{ background: statuses.find((s) => s.id === n.status_id)?.color }" />
              <NuxtLink :to="`/tasks/${n.id}`" class="truncate grow">{{ n.title }}</NuxtLink>
              <button type="button" :aria-label="`${n.title} no longer waits for this`" @click="unlinkNext(n)"><Icon name="x" :size="16" /></button>
            </div>
            <p v-if="chainAdded.length" class="moved">Added: {{ chainAdded.join(' → ') }}</p>
            <input v-model="nextTitle" class="input nextin" aria-label="Add the next step"
              :placeholder="chainFrom?.id === task?.id ? 'Add the next step, then press Enter' : `Add a step after &quot;${chainFrom?.title}&quot;`"
              @keydown.enter.prevent="addNext">
          </div>
          <div class="psec">
            <p class="ph">Files</p>
            <p v-if="!linked.length" class="phint">No files linked yet.</p>
            <div v-for="d in linked" :key="d.key" class="prow-item doc">
              <span class="kind" :class="d.kind">{{ d.kind }}</span>
              <NuxtLink v-if="d.kind === 'MD'" :to="`/notes/${d.id}`" class="truncate grow">{{ d.name }}</NuxtLink>
              <a v-else :href="`/api/files/${d.id}`" class="truncate grow" @click="!$event.ctrlKey && !$event.metaKey && ($event.preventDefault(), view(linked, d.id))">{{ d.name }}</a>
              <button type="button" :aria-label="`Unlink ${d.name}`" @click="unlink(d)"><Icon name="x" :size="16" /></button>
            </div>
            <select v-if="linking" class="select psel" autofocus aria-label="Link a project document" @change="linkDoc" @blur="linking = false">
              <option value="">Pick a project document</option>
              <option v-for="d in docOptions" :key="d.key" :value="d.key">{{ d.kind }} · {{ d.name }}</option>
            </select>
            <div class="pbtns">
              <button class="btn" type="button" :disabled="!docOptions.length" @click="linking = true">Link document</button>
              <button class="btn" type="button" :disabled="uploading" @click="picker?.click()">{{ uploading ? 'Uploading…' : 'Upload' }}</button>
            </div>
          </div>
          <p v-if="error" class="error psec">{{ error }}</p>
          <button class="btn-text pdel" type="button" @click="remove">Delete task</button>
        </div>
        <div v-else class="tside">
        <div class="grid">
          <label class="f">Start date <input v-model="start" class="input" type="date" :max="due || undefined"></label>
          <label class="f">Deadline <input v-model="due" class="input" type="date" :min="start || undefined"></label>
          <label class="f">Status
            <select v-model="statusId" class="select">
              <option v-for="s in statuses" :key="s.id" :value="s.id">{{ s.name }}</option>
            </select>
          </label>
          <label class="f">Assign to
            <select v-model="assigneeId" class="select">
              <option value="">Nobody</option>
              <option v-for="m in members" :key="m.user_id" :value="m.user_id">{{ m.user_id === me?.id ? `${m.name} (you)` : m.name }}</option>
            </select>
          </label>
          <label class="f">Sub-project
            <select v-model="projectId" class="select">
              <option v-for="p in places" :key="p.id" :value="p.id">{{ p.label }}</option>
            </select>
          </label>
        </div>
        <div class="f order">Order
          <p class="ohint">{{ blockedBy.length ? 'Starts once these are done. If they run late, its dates move along.' : 'Can start any time.' }}</p>
          <div v-if="blockedBy.length" class="orow">
            <span class="okey">After</span>
            <div class="links">
              <span v-for="b in blockedBy" :key="b" class="lchip" :class="{ isdone: taskOf(b)?.done }">
                <Icon v-if="taskOf(b)?.done" name="check" :size="14" />
                <span class="truncate">{{ titleOf(b) }}</span>
                <span v-if="!taskOf(b)?.done && taskOf(b) && endOf(taskOf(b)!)" class="when">ends {{ shortDate(endOf(taskOf(b)!)!) }}</span>
                <button type="button" :aria-label="`Stop waiting for ${titleOf(b)}`" @click="blockedBy = blockedBy.filter((x) => x !== b); moved = ''"><Icon name="x" :size="14" /></button>
              </span>
            </div>
          </div>
          <div v-if="nextTasks.length" class="orow">
            <span class="okey">Then</span>
            <div class="links">
              <span v-for="n in nextTasks" :key="n.id" class="lchip"><span class="truncate">{{ n.title }}</span>
                <button type="button" :aria-label="`${n.title} no longer waits for this`" @click="unlinkNext(n)"><Icon name="x" :size="14" /></button>
              </span>
            </div>
          </div>
          <p v-if="moved" class="moved">{{ moved }}</p>
          <p v-if="chainAdded.length" class="moved">Added: {{ chainAdded.join(' → ') }}</p>
          <input v-if="editing" v-model="nextTitle" class="input nextin" :aria-label="'Add the next step'"
            :placeholder="chainFrom?.id === task?.id ? 'Add the next step, then press Enter' : `Add a step after &quot;${chainFrom?.title}&quot;`"
            @keydown.enter.prevent="addNext">
          <button v-if="!picking" type="button" class="olink" :disabled="!blockerOptions.length" @click="picking = true">Wait for another task…</button>
          <select v-else class="select" autofocus @change="addBlocker" @blur="picking = false">
            <option value="">Pick the task it waits for</option>
            <option v-for="t in blockerOptions" :key="t.id" :value="t.id">{{ t.title }}</option>
          </select>
        </div>
        <div class="f">Files
          <div class="row filerow">
            <select class="select grow" :disabled="!docOptions.length" aria-label="Link a project document" @change="linkDoc">
              <option value="">{{ docOptions.length ? 'Link a project document' : 'No other documents yet' }}</option>
              <option v-for="d in docOptions" :key="d.key" :value="d.key">{{ d.kind }} · {{ d.name }}</option>
            </select>
            <button class="btn btn-lg" type="button" :disabled="uploading" @click="picker?.click()">{{ uploading ? 'Uploading…' : 'Upload' }}</button>
          </div>
          <div v-if="linked.length" class="links">
            <span v-for="d in linked" :key="d.key" class="lchip doc"><span class="kind" :class="d.kind">{{ d.kind }}</span><span class="truncate">{{ d.name }}</span>
              <button type="button" :aria-label="`Unlink ${d.name}`" @click="unlink(d)"><Icon name="x" :size="14" /></button>
            </span>
          </div>
        </div>
        <label class="today"><input v-model="isToday" class="check" type="checkbox"> Picked for today</label>
        <p v-if="assignerNote" class="assigner"><Avatar :name="me?.name" :color="PALETTE[0]" size="sm" />{{ assignerNote }}</p>
        <p v-if="error" class="error">{{ error }}</p>
        </div>
      </div>
      <div v-if="!page" class="row foot">
        <button v-if="editing" class="btn-text" type="button" @click="remove">Delete task</button>
        <span class="grow" />
        <button v-if="!page" class="btn btn-lg" type="button" @click="close">Cancel</button>
        <button class="btn btn-primary btn-lg" type="submit" :disabled="saving">{{ editing ? 'Save' : 'Add task' }}</button>
      </div>
    </form>
  </component>
</template>

<style scoped>
.tm { margin: -28px -29px -29px; }
.head { justify-content: space-between; padding: 24px 22px 20px; border-bottom: 1px solid var(--divider); }
.mtitle { font-size: 19px; line-height: 24px; font-weight: 600; }
.x { color: var(--text-2); padding: 4px; margin: -4px; }
.fields { padding: 18px 22px 20px; display: flex; flex-direction: column; gap: 16px; }
.f { display: flex; flex-direction: column; gap: 7px; font-size: 14px; font-weight: 500; color: var(--text); }
.opt { font-weight: 400; color: var(--muted); }
.tmain, .tside { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
.full { margin-left: auto; margin-right: 14px; }
.savedmsg { font-size: 13px; color: var(--muted); }
.savedmsg.bad { color: var(--warn-text); }
.pdel { align-self: flex-start; font-size: 13px; }
/* The task's own page: title and description on the left, the details beside them. */
.tm.page { margin: 0; }
.page .head { padding: 0 0 10px; border: 0; }
.back { display: inline-flex; align-items: center; gap: 4px; font-size: 14px; color: var(--text-2); }
/* Page header: Project / Sub-project, then the title and its chips. */
.pcrumbs { display: flex; gap: 6px; font-size: 14px; color: var(--muted); }
.pcrumbs a:hover { color: var(--text); }
.pcrumbs .sep { color: var(--faint); }
.page .head { justify-content: space-between; }
.chips { display: flex; flex-wrap: wrap; gap: 8px; margin: 6px 0 22px; }
.pchip { display: inline-flex; align-items: center; gap: 7px; height: 30px; max-width: 100%; padding: 0 11px; border-radius: 8px; background: var(--chip); font-size: 14px; font-weight: 400; color: var(--text-2); }
.pchip.wait { background: var(--warn-bg, #fff4e5); color: var(--warn-text); }
.sdot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--faint); }
/* Details panel: label left, value right; sections split by lines. */
.page .tside.pside { padding: 0; gap: 0; }
.psec { padding: 18px 20px; display: flex; flex-direction: column; gap: 8px; }
.psec + .psec { border-top: 1px solid var(--divider); }
.props { gap: 2px; padding-top: 14px; padding-bottom: 14px; }
.prow { display: grid; grid-template-columns: 96px minmax(0, 1fr); align-items: center; min-height: 40px; font-size: 14px; font-weight: 400; color: var(--muted); }
.pval, .pval-wrap { width: 100%; min-width: 0; height: 36px; border: 0; background: transparent; font: inherit; font-size: 15px; color: var(--text); border-radius: 8px; padding: 0 6px; }
select.pval { appearance: none; padding-right: 24px; background: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='%2371717a' stroke-width='2'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E") right 6px center no-repeat; cursor: pointer; }
.pval:hover, .pval:focus { background-color: var(--surface-sunk); outline: none; }
.pval-wrap { display: flex; align-items: center; gap: 6px; padding: 0 0 0 6px; }
.pval-wrap .pval { padding-left: 0; }
.ptext { padding: 0 6px; font-size: 15px; color: var(--text); }
.prow.wide { grid-template-columns: minmax(0, 1fr) auto; }
.pcheck { justify-self: end; margin-right: 6px; }
.ph { font-size: 14px; font-weight: 600; color: var(--text); }
.phint { margin-top: -6px; font-size: 13px; line-height: 18px; color: var(--muted); }
.pk { margin-top: 4px; font-size: 11.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; color: var(--muted); }
.prow-item { display: flex; align-items: center; gap: 9px; min-height: 40px; padding: 0 8px 0 12px; border: 1px solid var(--border); border-radius: 9px; background: var(--surface); font-size: 14px; color: var(--text); }
.prow-item a:hover { color: var(--link); }
.prow-item.isdone { color: var(--muted); }
.prow-item button { color: var(--muted); padding: 3px; border-radius: 5px; display: grid; place-items: center; }
.prow-item button:hover { color: var(--text); background: var(--chip); }
.prow-item.doc { padding-left: 6px; }
.plink { align-self: flex-start; font-size: 14px; color: var(--link); padding: 2px 0; }
.plink:disabled { color: var(--faint); }
.psel { height: 40px; border-radius: 9px; font-size: 14px; }
.pside .nextin { height: 40px; font-size: 14px; }
.pbtns { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.pbtns .btn { height: 40px; font-size: 14px; }
.pside .pdel { align-self: flex-start; margin: 0 20px 16px; font-size: 13px; }
/* The details panel always sits on the right edge; the writing column keeps a readable width. */
.page .fields { max-height: none; overflow: visible; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr) 340px; gap: 40px; align-items: start; }
.page .tmain { max-width: 820px; }
.page .tside { padding: 18px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); position: sticky; top: 16px; max-height: calc(100dvh - 32px); overflow-y: auto; }
.page .grid { grid-template-columns: minmax(0, 1fr); }
.ptitle-wrap { display: block; }
.ptitle { width: 100%; border: 0; background: none; resize: none; field-sizing: content; font: inherit; font-size: 32px; line-height: 40px; font-weight: 700; letter-spacing: -0.01em; color: var(--text); padding: 2px 0; }
.ptitle:focus { outline: none; box-shadow: inset 0 -2px 0 var(--accent-soft-border); }
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px 18px; }
.grid .select { width: 100%; height: 46px; border-radius: 10px; }
.today { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--text-2); }
.links { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: -4px; }
.lhint { width: 100%; font-size: 14px; color: var(--muted); }
.lchip > :not(button) { min-width: 0; }
.lchip { max-width: 100%; overflow: hidden; white-space: nowrap; display: inline-flex; align-items: center; gap: 8px; height: 34px; padding: 0 6px 0 11px; border-radius: 999px; background: var(--chip); font-size: 14px; color: var(--text); font-weight: 400; }
.lchip.doc { border-radius: 8px; background: var(--surface); border: 1px solid var(--border); padding-left: 6px; }
.lchip button { color: var(--muted); display: grid; place-items: center; padding: 3px; border-radius: 4px; }
.lchip button:hover { color: var(--text); background: var(--chip); }
.order { gap: 9px; }
.ohint { margin-top: -4px; font-size: 13px; font-weight: 400; color: var(--muted); }
.orow { display: flex; align-items: flex-start; gap: 10px; }
.okey { flex: none; width: 42px; padding-top: 8px; font-size: 13px; font-weight: 500; color: var(--text-2); }
.orow .links { margin-top: 0; flex: 1; min-width: 0; }
.lchip.isdone { color: var(--muted); }
.when { flex: none; font-size: 12px; color: var(--muted); }
.moved { font-size: 13px; font-weight: 400; color: var(--accent-text); }
.nextin { height: 42px; border-style: dashed; font-weight: 400; }
.olink { align-self: flex-start; font-size: 13px; font-weight: 400; color: var(--link); }
.olink:disabled { color: var(--faint); cursor: default; }
.order .select { height: 42px; border-radius: 10px; font-weight: 400; }
.filerow { gap: 10px; }
.filerow .select { height: 46px; border-radius: 10px; min-width: 0; }
.fields { max-height: calc(100dvh - 220px); overflow-y: auto; }
.assigner { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--muted); }
.error { color: var(--warn-text); font-size: 13px; }
.foot { gap: 10px; padding: 14px 22px; border-top: 1px solid var(--divider); }
@media (max-width: 767px) {
  .grid { grid-template-columns: minmax(0, 1fr); }
  .page .fields { grid-template-columns: minmax(0, 1fr); gap: 20px; }
  .page .tside { padding: 16px; position: static; max-height: none; overflow: visible; }
  .page .fields { padding: 0; }
  .ptitle { font-size: 22px; line-height: 28px; }
  .full { display: none; }
  .fields { max-height: calc(100dvh - 180px); padding: 16px 18px; }
  .head, .foot { padding-left: 18px; padding-right: 18px; }
}
</style>
