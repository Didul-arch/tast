<script setup lang="ts">
import type { FileDoc, ID, Member, Note, Status, Task } from '~/utils/types'

// New task (pass projectId, optionally statusId) or edit (pass task). Only the title is required.
// The sub-project list is the top-level project and its sub-projects; the assigner is set by the server.
// Blocked by and files pick from the whole top-level project, as the server allows.
const props = defineProps<{ task?: Task; projectId?: ID; statusId?: ID }>()
const emit = defineEmits<{ close: []; saved: [Task] }>()
const { byId, childrenOf, rootOf, refresh } = useWorkspace()
const { get: getMembers } = useMembers()
const { get: getStatuses } = useStatuses()
const { me } = useSession()

const editing = !!props.task
const title = ref(props.task?.title ?? '')
const description = ref(props.task?.description ?? '')
const start = ref(props.task?.start_date ?? '')
const due = ref(props.task?.due_date ?? '')
const blockedBy = ref<ID[]>([...(props.task?.blocked_by ?? [])])
const noteIds = ref<ID[]>([...(props.task?.note_ids ?? [])])
const fileIds = ref<ID[]>([...(props.task?.file_ids ?? [])])
const rootTasks = ref<Task[]>([])
const rootNotes = ref<Note[]>([])
const rootFiles = ref<FileDoc[]>([])
const uploading = ref(false)
const picker = ref<HTMLInputElement>()
const statusId = ref(props.task?.status_id ?? props.statusId ?? '')
const projectId = ref<ID>(props.task?.project_id ?? props.projectId ?? '')
const assigneeId = ref(props.task?.assignee_id ?? '')
const isToday = ref(props.task?.is_today ?? false)
const members = ref<Member[]>([])
const statuses = ref<Status[]>([])
const error = ref('')
const saving = ref(false)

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
const titleOf = (id: ID) => rootTasks.value.find((t) => t.id === id)?.title ?? 'A task'
const docs = computed(() => [
  ...rootNotes.value.map((n) => ({ key: `n:${n.id}`, id: n.id, name: n.title, kind: 'MD' as const })),
  ...rootFiles.value.map((f) => ({ key: `f:${f.id}`, id: f.id, name: f.name, kind: docKind(f.mime) })),
])
const linked = computed(() => docs.value.filter((d) => (d.kind === 'MD' ? noteIds.value : fileIds.value).includes(d.id)))
const docOptions = computed(() => docs.value.filter((d) => !linked.value.includes(d)))
function addBlocker(e: Event) {
  const el = e.target as HTMLSelectElement
  if (el.value) blockedBy.value.push(el.value)
  el.value = ''
}
function linkDoc(e: Event) {
  const el = e.target as HTMLSelectElement
  const d = docs.value.find((x) => x.key === el.value)
  if (d) (d.kind === 'MD' ? noteIds : fileIds).value.push(d.id)
  el.value = ''
}
function unlink(d: { id: ID; kind: string }) {
  const list = d.kind === 'MD' ? noteIds : fileIds
  list.value = list.value.filter((x) => x !== d.id)
}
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

const assignerNote = computed(() => {
  if (!assigneeId.value) return ''
  if (editing && props.task?.assignee_id === assigneeId.value && props.task?.assigner_id) {
    const by = props.task.assigner_id === me.value?.id ? 'you' : members.value.find((m) => m.user_id === props.task!.assigner_id)?.name ?? 'someone'
    return `Assigned by ${by}.`
  }
  return 'Assigned by you. This is set automatically.'
})

async function save() {
  error.value = ''
  if (!title.value.trim()) { error.value = 'Give the task a title.'; return }
  saving.value = true
  const body = {
    title: title.value.trim(), description: description.value.trim() || null, start_date: start.value || null, due_date: due.value || null,
    blocked_by: blockedBy.value, note_ids: noteIds.value, file_ids: fileIds.value,
    status_id: statusId.value, project_id: projectId.value, assignee_id: assigneeId.value || null, is_today: isToday.value,
  }
  try {
    const t = editing
      ? await api<Task>(`/api/tasks/${props.task!.id}`, { method: 'PATCH', body })
      : await api<Task>('/api/tasks', { method: 'POST', body })
    await refresh()
    emit('saved', t); emit('close')
  } catch (e) { error.value = (e as Error).message } finally { saving.value = false }
}
async function remove() {
  if (!props.task || !confirm(`Delete "${props.task.title}"? This can't be undone.`)) return
  await api(`/api/tasks/${props.task.id}`, { method: 'DELETE' })
  await refresh()
  emit('saved', props.task); emit('close')
}
</script>

<template>
  <Modal :title="editing ? 'Edit task' : 'New task'" :width="586" @close="emit('close')">
    <form class="tm" @submit.prevent="save">
      <div class="row head">
        <h2 class="mtitle">{{ editing ? 'Edit task' : 'New task' }}</h2>
        <button class="x" type="button" aria-label="Close" @click="emit('close')"><Icon name="x" :size="20" /></button>
      </div>
      <div class="fields">
        <label class="f">Title <input v-model="title" class="input" autofocus></label>
        <label class="f">
          <span>Description <span class="opt">(optional)</span></span>
          <textarea v-model="description" class="input desc" rows="3" />
        </label>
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
          <label class="f">Blocked by
            <select class="select" :disabled="!blockerOptions.length" @change="addBlocker">
              <option value="">{{ blockerOptions.length ? 'Add a task it waits for' : 'No other tasks yet' }}</option>
              <option v-for="t in blockerOptions" :key="t.id" :value="t.id">{{ t.title }}</option>
            </select>
          </label>
        </div>
        <div v-if="blockedBy.length" class="links">
          <span class="lhint">Can start once these are done:</span>
          <span v-for="b in blockedBy" :key="b" class="lchip"><span class="truncate">{{ titleOf(b) }}</span>
            <button type="button" :aria-label="`Remove ${titleOf(b)}`" @click="blockedBy = blockedBy.filter((x) => x !== b)"><Icon name="x" :size="14" /></button>
          </span>
        </div>
        <div class="f">Files
          <div class="row filerow">
            <select class="select grow" :disabled="!docOptions.length" aria-label="Link a project document" @change="linkDoc">
              <option value="">{{ docOptions.length ? 'Link a project document' : 'No other documents yet' }}</option>
              <option v-for="d in docOptions" :key="d.key" :value="d.key">{{ d.kind }} · {{ d.name }}</option>
            </select>
            <button class="btn btn-lg" type="button" :disabled="uploading" @click="picker?.click()">{{ uploading ? 'Uploading…' : 'Upload' }}</button>
            <input ref="picker" type="file" accept="application/pdf,image/png,image/jpeg,image/webp" hidden @change="upload">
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
      <div class="row foot">
        <button v-if="editing" class="btn-text" type="button" @click="remove">Delete task</button>
        <span class="grow" />
        <button class="btn btn-lg" type="button" @click="emit('close')">Cancel</button>
        <button class="btn btn-primary btn-lg" type="submit" :disabled="saving">{{ editing ? 'Save' : 'Add task' }}</button>
      </div>
    </form>
  </Modal>
</template>

<style scoped>
.tm { margin: -28px -29px -29px; }
.head { justify-content: space-between; padding: 24px 22px 20px; border-bottom: 1px solid var(--divider); }
.mtitle { font-size: 19px; line-height: 24px; font-weight: 600; }
.x { color: var(--text-2); padding: 4px; margin: -4px; }
.fields { padding: 18px 22px 20px; display: flex; flex-direction: column; gap: 16px; }
.f { display: flex; flex-direction: column; gap: 7px; font-size: 14px; font-weight: 500; color: var(--text); }
.opt { font-weight: 400; color: var(--muted); }
.desc { height: auto; min-height: 88px; padding: 11px 13px; resize: vertical; line-height: 21px; }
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
.filerow { gap: 10px; }
.filerow .select { height: 46px; border-radius: 10px; min-width: 0; }
.fields { max-height: calc(100dvh - 220px); overflow-y: auto; }
.assigner { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--muted); }
.error { color: var(--warn-text); font-size: 13px; }
.foot { gap: 10px; padding: 14px 22px; border-top: 1px solid var(--divider); }
@media (max-width: 767px) {
  .grid { grid-template-columns: minmax(0, 1fr); }
  .fields { max-height: calc(100dvh - 180px); padding: 16px 18px; }
  .head, .foot { padding-left: 18px; padding-right: 18px; }
}
</style>
