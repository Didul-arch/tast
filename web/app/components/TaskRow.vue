<script setup lang="ts">
import type { Member, Status, Task } from '~/utils/types'

// One task line. "today" shows the project chip; "project" shows status, who assigned it, and the assignee.
// waitingOn: titles of its blockers that aren't done yet.
const props = defineProps<{ task: Task; variant: 'today' | 'project'; members?: Member[]; status?: Status; hideStatus?: boolean; waitingOn?: string[] }>()
const emit = defineEmits<{ toggle: [Task]; open: [Task]; next: [Task] }>()
const { me } = useSession()
const { colorOf, pathOf } = useWorkspace()

const overdue = computed(() => isOverdue(props.task.due_date, props.task.done))
const due = computed(() => {
  const d = props.task.due_date
  if (props.variant === 'today') {
    if (!d) return 'No date'
    return overdue.value ? `Due ${dueLabel(d)}` : dueLabel(d)
  }
  if (!d) return ''
  return overdue.value ? `Overdue, ${shortDate(d)}` : dueLabel(d)
})
const nameIn = (id: string | null) => (id === me.value?.id ? 'you' : props.members?.find((m) => m.user_id === id)?.name.split(' ')[0] ?? 'someone')
const assignee = computed(() => props.members?.find((m) => m.user_id === props.task.assignee_id))
const assigner = computed(() => (props.task.assigner_id ? nameIn(props.task.assigner_id) : ''))
const docCount = computed(() => props.task.note_ids.length + props.task.file_ids.length)
const waiting = computed(() => {
  const w = props.waitingOn ?? []
  if (!w.length || props.task.done) return ''
  return `Waiting on "${w[0]}"${w.length > 1 ? ` +${w.length - 1}` : ''}`
})
</script>

<template>
  <div class="trow" :class="[variant, { done: task.done }]" @click="emit('open', task)">
    <input class="check" type="checkbox" :checked="task.done" :aria-label="`Done: ${task.title}`" @click.stop @change="emit('toggle', task)">
    <div class="grow body">
      <span class="title truncate">{{ task.title }}</span>
      <span v-if="variant === 'project'" class="sub">
        <span v-if="status && !hideStatus" class="st"><span class="dot dot-sm" :style="{ background: status.color }" />{{ status.name }}</span>
        <span v-if="assigner">Assigned by {{ assigner }}</span>
        <span v-if="docCount" class="clip" :title="plural(docCount, 'file')"><Icon name="paperclip" :size="12" />{{ plural(docCount, 'file') }}</span>
        <span v-if="waiting" class="wait">{{ waiting }}</span>
        <span v-if="due" class="mobile-only" :class="{ warn: overdue }">{{ due }}</span>
      </span>
      <span v-else class="sub mobile-only" :class="{ warn: overdue }">{{ pathOf(task.project_id) }}<template v-if="task.due_date">, {{ /^\d/.test(due) ? due : due[0]!.toLowerCase() + due.slice(1) }}</template></span>
    </div>
    <span v-if="variant === 'today'" class="chip pchip desktop-only">
      <span class="dot dot-sm" :style="{ background: colorOf(task.project_id) }" />{{ pathOf(task.project_id) }}
    </span>
    <button v-if="variant === 'project' && !task.done" type="button" class="nextbtn desktop-only" title="Add a task that starts after this one" @click.stop="emit('next', task)">
      <Icon name="plus" :size="14" />Next step
    </button>
    <span v-if="due" class="due desktop-only" :class="{ warn: overdue }">{{ due }}</span>
    <template v-if="variant === 'project'">
      <Avatar v-if="assignee" :name="assignee.name" :color="personColor(assignee.user_id, members, me?.id)" />
      <Avatar v-else empty />
    </template>
  </div>
</template>

<style scoped>
.trow { display: flex; align-items: center; gap: 16px; min-height: 56px; padding: 9px 16px 9px 19px; cursor: pointer; background: var(--surface); }
.trow:hover { background: var(--surface-sunk); }
.nextbtn { flex: none; display: inline-flex; align-items: center; gap: 4px; height: 28px; padding: 0 9px; border-radius: 7px; font-size: 13px; color: var(--text-2); border: 1px solid var(--border); background: var(--surface); visibility: hidden; }
.trow:hover .nextbtn, .nextbtn:focus-visible { visibility: visible; }
.nextbtn:hover { color: var(--text); border-color: var(--text-2); }
.trow.project { gap: 12px; }
.trow.project .check { margin-right: 4px; }
.body { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
.title { font-size: 15px; line-height: 20px; color: var(--text); }
.done .title { color: var(--muted); text-decoration: line-through; }
.sub { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; font-size: 13px; line-height: 17px; color: var(--muted); }
.sub .warn, .sub.warn { color: var(--warn-text); }
.st { display: inline-flex; align-items: center; gap: 5px; }
.clip { display: inline-flex; align-items: center; gap: 3px; }
.wait { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0 6px; border-radius: 4px; background: var(--warn-bg); color: var(--warn-text); }
.pchip { flex: none; margin-left: 8px; }
.due { flex: none; min-width: 48px; text-align: right; font-size: 13px; color: var(--muted); }
.due.warn { color: var(--warn-text); }
.today .due { min-width: 72px; }
@media (max-width: 767px) {
  .trow { min-height: 59px; padding: 9px 16px 9px 19px; gap: 18px; }
  .body .sub { display: flex !important; }
}
</style>
