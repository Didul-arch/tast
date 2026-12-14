<script setup lang="ts">
import type { Member, Status, Task } from '~/utils/types'

// One task line. "today" shows the project chip; "project" shows status, who assigned it, and the assignee.
const props = defineProps<{ task: Task; variant: 'today' | 'project'; members?: Member[]; status?: Status; hideStatus?: boolean }>()
const emit = defineEmits<{ toggle: [Task]; open: [Task] }>()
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
</script>

<template>
  <div class="trow" :class="[variant, { done: task.done }]" @click="emit('open', task)">
    <input class="check" type="checkbox" :checked="task.done" :aria-label="`Done: ${task.title}`" @click.stop @change="emit('toggle', task)">
    <div class="grow body">
      <span class="title truncate">{{ task.title }}</span>
      <span v-if="variant === 'project'" class="sub">
        <span v-if="status && !hideStatus" class="st"><span class="dot dot-sm" :style="{ background: status.color }" />{{ status.name }}</span>
        <span v-if="assigner">Assigned by {{ assigner }}</span>
        <span v-if="due" class="mobile-only" :class="{ warn: overdue }">{{ due }}</span>
      </span>
      <span v-else class="sub mobile-only" :class="{ warn: overdue }">{{ pathOf(task.project_id) }}<template v-if="task.due_date">, {{ due.toLowerCase() }}</template></span>
    </div>
    <span v-if="variant === 'today'" class="chip pchip desktop-only">
      <span class="dot dot-sm" :style="{ background: colorOf(task.project_id) }" />{{ pathOf(task.project_id) }}
    </span>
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
.trow.project { gap: 12px; }
.trow.project .check { margin-right: 4px; }
.body { display: flex; flex-direction: column; gap: 1px; }
.title { font-size: 15px; line-height: 20px; color: var(--text); }
.done .title { color: var(--muted); text-decoration: line-through; }
.sub { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; font-size: 13px; line-height: 17px; color: var(--muted); }
.sub .warn, .sub.warn { color: var(--warn-text); }
.st { display: inline-flex; align-items: center; gap: 5px; }
.pchip { flex: none; margin-left: 8px; }
.due { flex: none; min-width: 48px; text-align: right; font-size: 13px; color: var(--muted); }
.due.warn { color: var(--warn-text); }
.today .due { min-width: 72px; }
@media (max-width: 767px) {
  .trow { min-height: 59px; padding: 9px 16px 9px 19px; gap: 18px; }
  .body .sub { display: flex !important; }
}
</style>
