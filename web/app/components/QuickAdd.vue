<script setup lang="ts">
import type { ID, Member } from '~/utils/types'

// Quick add: sheet on phones, dialog on desktop. Task, note or project; the pills open PillMenu popovers.
const { open, kind } = useQuickAdd()
const { me } = useSession()
const { pickable, pathOf, byId, rootOf, refresh } = useWorkspace()
const { last, remember } = useLastProject()
const { get } = useMembers()
const route = useRoute()

const title = ref('')
const body = ref('')
// Everything lives in a project: the one on screen, else the last one used, else the first (D11).
// The project on screen: a project page, or the project of the open note.
const noteProject = useState<string>('note-project', () => '')
const here = route.path.startsWith('/projects/') ? route.params.id as string : route.path.startsWith('/notes/') ? noteProject.value : ''
const projectId = ref<ID>([here, last.value].find((id) => id && byId(id)) || pickable.value[0]?.id || '')
const due = ref('') // YYYY-MM-DD, '' for none
const dueMenu = ref<{ close: () => void }>()
const assignee = ref<ID>('')
const today = ref(false)
const members = ref<Member[]>([])
const error = ref('')
const input = ref<HTMLInputElement>()

watch(projectId, async (id) => {
  members.value = id ? await get(rootOf(id) ?? id) : []
  assignee.value = id ? (me.value?.id ?? '') : ''
}, { immediate: true })
onMounted(() => input.value?.focus())
watch(kind, () => nextTick(() => input.value?.focus()))

const projectLabel = computed(() => pathOf(projectId.value) || 'Pick one')
const inDays = (n: number) => { const d = new Date(); d.setDate(d.getDate() + n); return todayStr(d) }
const dueOptions = computed(() => [
  { value: '', label: 'None' },
  { value: inDays(0), label: 'Today' },
  { value: inDays(1), label: 'Tomorrow' },
  { value: inDays(7), label: 'In a week' },
])
const projectOptions = computed(() => pickable.value.map((p) => ({ value: p.id, label: pathOf(p.id) })))
const assigneeOptions = computed(() => [{ value: '', label: 'Nobody' }, ...members.value.map((m) => ({ value: m.user_id, label: m.user_id === me.value?.id ? 'Me' : m.name }))])
const PLACEHOLDER = { task: 'What needs doing?', note: 'Note title', project: 'Project name' }
const SUBMIT = { task: 'Add task', note: 'Add note', project: 'Create project' }
const assigneeLabel = computed(() =>
  !assignee.value ? 'Nobody' : assignee.value === me.value?.id ? 'Me' : (members.value.find((m) => m.user_id === assignee.value)?.name.split(' ')[0] ?? 'Someone'))


async function submit() {
  error.value = ''
  if (!title.value.trim()) return
  try {
    const project_id = projectId.value
    if (kind.value !== 'project' && !project_id) { error.value = 'Pick a project first.'; return }
    if (kind.value === 'project') {
      const p = await api<{ id: ID }>('/api/projects', { method: 'POST', body: { name: title.value.trim(), deadline: due.value || null } })
      open.value = false
      await refresh()
      await navigateTo(`/projects/${p.id}`)
      return
    }
    if (kind.value === 'task') {
      await api('/api/tasks', { method: 'POST', body: { title: title.value.trim(), project_id, due_date: due.value || null, is_today: today.value, assignee_id: assignee.value || null } })
      remember(project_id)
    } else {
      remember(project_id)
      const n = await api<{ id: ID }>('/api/notes', { method: 'POST', body: { title: title.value.trim(), body: body.value, project_id } })
      open.value = false
      await navigateTo(`/notes/${n.id}`)
    }
    open.value = false
    await refresh()
    await refreshNuxtData()
  } catch (e) { error.value = (e as Error).message }
}
function onKey(e: KeyboardEvent) { if (e.key === 'Escape') open.value = false }
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <div class="overlay qa-wrap" @mousedown.self="open = false">
      <form class="qa" role="dialog" aria-modal="true" aria-label="Quick add" @submit.prevent="submit">
        <div class="grabber mobile-only" />
        <div class="segmented seg">
          <button type="button" :class="{ on: kind === 'task' }" @click="kind = 'task'">Task</button>
          <button type="button" :class="{ on: kind === 'note' }" @click="kind = 'note'">Note</button>
          <button type="button" :class="{ on: kind === 'project' }" @click="kind = 'project'">Project</button>
        </div>
        <input ref="input" v-model="title" class="input big" :placeholder="PLACEHOLDER[kind]" aria-label="Title">
        <textarea v-if="kind === 'note'" v-model="body" class="textarea nbody" placeholder="Write in Markdown. [[Links]] work." aria-label="Body" />

        <div class="pills">
          <PillMenu v-if="kind !== 'project'" v-model="projectId" label="Project" :display="projectLabel" :set="!!projectId" :options="projectOptions" />
          <PillMenu v-if="kind !== 'note'" ref="dueMenu" v-model="due" :label="kind === 'project' ? 'Deadline' : 'Due'" :display="due ? dueLabel(due) : 'None'" :set="!!due" :options="dueOptions">
            <label class="pick">Pick a date <input v-model="due" type="date" class="date" @change="dueMenu?.close()"></label>
          </PillMenu>
          <template v-if="kind === 'task'">
            <PillMenu v-model="assignee" label="Assignee" :display="assigneeLabel" :set="false" :options="assigneeOptions" />
            <button type="button" class="pill" :class="{ set: today }" @click="today = !today">Today <b>{{ today ? 'On' : 'Off' }}</b></button>
          </template>
        </div>
        <p v-if="error" class="error">{{ error }}</p>
        <button class="btn btn-primary add" type="submit">{{ SUBMIT[kind] }}</button>
      </form>
    </div>
  </Teleport>
</template>

<style scoped>
.qa-wrap { place-items: start center; padding-top: 120px; }
.qa { width: 520px; max-width: 100%; background: var(--surface); border-radius: 20px; padding: 20px; box-shadow: var(--shadow-pop); display: flex; flex-direction: column; }
.seg { display: flex; width: 100%; background: var(--chip); }
.seg button { flex: 1; height: 36px; }
.big { margin-top: 16px; height: 52px; font-size: 17px; border-color: #a5b4fc; box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.15); }
.big:focus { border-color: var(--accent); }
.nbody { margin-top: 12px; min-height: 140px; font-family: inherit; }
.pills { margin-top: 16px; display: flex; flex-wrap: wrap; gap: 8px; }
.pill {
  position: relative; display: inline-flex; align-items: center; gap: 6px; height: 40px; padding: 0 16px;
  border: 1px solid var(--border); border-radius: 999px; background: var(--surface);
  font-size: 15px; color: var(--muted); cursor: pointer;
}
.pill b { font-weight: 500; color: var(--text); }
.pill.set { background: var(--accent-soft); border-color: var(--accent-soft-border); }
.pill.set b { color: var(--accent-text); }
.pick { margin-top: 4px; padding: 8px 10px 4px; border-top: 1px solid var(--divider); display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: var(--muted); }
.date { height: 36px; padding: 0 10px; border: 1px solid var(--border); border-radius: 8px; background: var(--surface); color: var(--text); font-size: 14px; }
.add { margin-top: 18px; height: 52px; font-size: 18px; border-radius: 12px; }
.error { margin-top: 10px; color: var(--warn-text); font-size: 13px; }
@media (max-width: 767px) {
  .qa-wrap { place-items: end stretch; padding: 0; }
  .qa { width: 100%; border-radius: 20px 20px 0 0; padding: 12px 16px calc(24px + env(safe-area-inset-bottom)); box-shadow: none; }
  .grabber { display: block !important; }
  .seg { padding: 4px; border-radius: 12px; }
  .seg button { height: 36px; font-size: 15px; }
}
</style>
