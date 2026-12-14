<script setup lang="ts">
import type { ID, Member, Status, Task } from '~/utils/types'

// New task (pass projectId, optionally statusId) or edit (pass task). Only the title is required.
// The sub-project list is the top-level project and its sub-projects; the assigner is set by the server.
const props = defineProps<{ task?: Task; projectId?: ID; statusId?: ID }>()
const emit = defineEmits<{ close: []; saved: [Task] }>()
const { byId, childrenOf, rootOf, refresh } = useWorkspace()
const { get: getMembers } = useMembers()
const { get: getStatuses } = useStatuses()
const { me } = useSession()

const editing = !!props.task
const title = ref(props.task?.title ?? '')
const description = ref(props.task?.description ?? '')
const due = ref(props.task?.due_date ?? '')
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
  ;[members.value, statuses.value] = await Promise.all([getMembers(r), getStatuses(r)])
  if (!statuses.value.some((s) => s.id === statusId.value)) statusId.value = statuses.value[0]?.id ?? ''
}, { immediate: true })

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
    title: title.value.trim(), description: description.value.trim() || null, due_date: due.value || null,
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
          <label class="f">Deadline <input v-model="due" class="input" type="date"></label>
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
.assigner { display: flex; align-items: center; gap: 10px; font-size: 14px; color: var(--muted); }
.error { color: var(--warn-text); font-size: 13px; }
.foot { gap: 10px; padding: 14px 22px; border-top: 1px solid var(--divider); }
@media (max-width: 767px) {
  .grid { grid-template-columns: 1fr; }
}
</style>
