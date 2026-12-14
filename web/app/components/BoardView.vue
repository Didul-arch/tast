<script setup lang="ts">
import type { ID, Member, Status, Task } from '~/utils/types'

// One column per status, in the project's order. Drag a card to another column to change its status.
const props = defineProps<{ tasks: Task[]; statuses: Status[]; members: Member[]; showProject: boolean }>()
const emit = defineEmits<{ open: [Task]; add: [ID]; move: [Task, ID] }>()
const { me } = useSession()
const { nameOf } = useWorkspace()

const columns = computed(() => props.statuses.map((s) => ({ status: s, tasks: props.tasks.filter((t) => t.status_id === s.id) })))
const dragging = ref<Task | null>(null)
const over = ref<ID | null>(null)
const nameIn = (id: string | null) => (id === me.value?.id ? 'you' : props.members.find((m) => m.user_id === id)?.name.split(' ')[0] ?? '')
const assignee = (t: Task) => props.members.find((m) => m.user_id === t.assignee_id)

function drop(s: Status) {
  const t = dragging.value
  dragging.value = null
  over.value = null
  if (t && t.status_id !== s.id) emit('move', t, s.id)
}
</script>

<template>
  <div class="board">
    <section v-for="c in columns" :key="c.status.id" class="col" :class="{ over: over === c.status.id }"
      @dragover.prevent="over = c.status.id" @dragleave.self="over = null" @drop.prevent="drop(c.status)">
      <header class="chead">
        <span class="dot" :style="{ background: c.status.color }" />
        <span class="cname">{{ c.status.name }}</span>
        <span class="ccount">{{ c.tasks.length }}</span>
        <button type="button" class="cadd" :aria-label="`Add a task to ${c.status.name}`" @click="emit('add', c.status.id)"><Icon name="plus" :size="16" /></button>
      </header>
      <article v-for="t in c.tasks" :key="t.id" class="bcard" draggable="true"
        @dragstart="dragging = t" @dragend="dragging = null; over = null" @click="emit('open', t)">
        <p class="btitle">{{ t.title }}</p>
        <span v-if="showProject && t.project_id" class="chip small">{{ nameOf(t.project_id) }}</span>
        <div class="bfoot">
          <div class="bmeta">
            <span v-if="t.due_date" :class="{ warn: isOverdue(t.due_date, t.done) }">{{ isOverdue(t.due_date, t.done) ? `Overdue, ${shortDate(t.due_date)}` : dueLabel(t.due_date) }}</span>
            <span v-if="t.assigner_id">by {{ nameIn(t.assigner_id) }}</span>
          </div>
          <Avatar v-if="assignee(t)" :name="assignee(t)!.name" :color="personColor(t.assignee_id, members, me?.id)" />
          <Avatar v-else empty />
        </div>
      </article>
      <button type="button" class="addrow" @click="emit('add', c.status.id)">+ Add task</button>
    </section>
  </div>
</template>

<style scoped>
.board { display: flex; gap: 14px; overflow-x: auto; padding-bottom: 10px; align-items: flex-start; }
.col { flex: 0 0 232px; background: var(--segment); border-radius: 12px; padding: 10px 8px 8px; border: 2px solid transparent; }
.col.over { border-color: var(--accent); }
.chead { display: flex; align-items: center; gap: 7px; padding: 2px 6px 10px; font-size: 13px; }
.cname { font-weight: 600; color: var(--text); }
.ccount { color: var(--muted); }
.cadd { margin-left: auto; color: var(--muted); padding: 2px; border-radius: 4px; }
.cadd:hover { color: var(--text); background: var(--chip); }
.bcard { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 11px 12px; margin-bottom: 8px; cursor: grab; }
.bcard:hover { border-color: #d4d4d8; }
.bcard:active { cursor: grabbing; }
.btitle { font-size: 14px; line-height: 19px; color: var(--text); }
.small { margin-top: 7px; height: 20px; font-size: 11px; }
.bfoot { margin-top: 9px; display: flex; align-items: flex-end; justify-content: space-between; gap: 8px; }
.bmeta { display: flex; flex-direction: column; font-size: 12px; line-height: 16px; color: var(--muted); }
.bmeta .warn { color: var(--warn-text); }
.addrow { width: 100%; text-align: left; padding: 6px; font-size: 13px; color: var(--muted); border-radius: 6px; }
.addrow:hover { color: var(--text); background: var(--chip); }
</style>
