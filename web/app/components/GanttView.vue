<script setup lang="ts">
import type { ID, Member, Project, Status, Task } from '~/utils/types'

// One bar per task from its start date to its deadline (one day if it has only one of them),
// grouped by sub-project, with an elbow arrow from each blocker. A bar is dashed while it waits.
// Drag a bar to move both dates; drag its right end to change only the deadline.
const props = defineProps<{ tasks: Task[]; allTasks: Task[]; statuses: Status[]; members: Member[]; project: Project; children: Project[] }>()
const emit = defineEmits<{ open: [Task]; dates: [Task, string | null, string | null] }>()
const { me } = useSession()

const DAY = 23 // px per day
const ROW = 46
const HEAD = 40
const LEFT = 270

const MS = 86_400_000
const toDay = (s: string) => Math.round(Date.UTC(+s.slice(0, 4), +s.slice(5, 7) - 1, +s.slice(8, 10)) / MS)
const fromDay = (n: number) => new Date(n * MS).toISOString().slice(0, 10)
const today = toDay(todayStr())

/** A task's span in days, or null when it has no dates. */
function span(t: Task, drag?: { id: ID; move: number; end: number }) {
  if (!t.start_date && !t.due_date) return null
  let s = toDay(t.start_date ?? t.due_date!)
  let e = toDay(t.due_date ?? t.start_date!)
  if (drag?.id === t.id) { s += drag.move; e += drag.move + drag.end }
  return { s, e: Math.max(s, e) }
}

// Rows: a header per group (main project first, then sub-projects), then its tasks.
type Row = { kind: 'group'; key: string; title: string; done: number; total: number; tasks: Task[] } | { kind: 'task'; task: Task }
const groups = computed(() => {
  const all = [{ id: props.project.id, title: props.children.length ? 'Main project' : '' }, ...props.children.map((c) => ({ id: c.id, title: c.name }))]
  return all.map((g) => {
    // Earliest first; undated tasks last.
    const tasks = props.tasks.filter((t) => t.project_id === g.id).sort((a, b) => (span(a)?.s ?? Infinity) - (span(b)?.s ?? Infinity))
    const every = props.allTasks.filter((t) => t.project_id === g.id)
    return { key: g.id, title: g.title, tasks, done: every.filter((t) => t.done).length, total: every.length }
  }).filter((g) => g.tasks.length)
})
const rows = computed<Row[]>(() => groups.value.flatMap((g) => [
  ...(g.title ? [{ kind: 'group' as const, ...g }] : []),
  ...g.tasks.map((task) => ({ kind: 'task' as const, task })),
]))
const rowOf = computed(() => new Map(rows.value.flatMap((r, i) => (r.kind === 'task' ? [[r.task.id, i] as const] : []))))

// Time range: every dated task plus today, padded, starting on a Monday.
const range = computed(() => {
  const days = props.tasks.flatMap((t) => [t.start_date, t.due_date]).filter(Boolean).map((d) => toDay(d!))
  let s = Math.min(today, ...days) - 3
  const e = Math.max(today, ...days) + 10
  s -= (new Date(s * MS).getUTCDay() + 6) % 7 // back to Monday
  return { s, n: e - s }
})
const x = (day: number) => (day - range.value.s) * DAY
const width = computed(() => range.value.n * DAY)
const height = computed(() => rows.value.length * ROW)
const weeks = computed(() => Array.from({ length: Math.ceil(range.value.n / 7) }, (_, i) => range.value.s + i * 7))
const weekLabel = (d: number) => shortDate(fromDay(d))

const statusOf = (t: Task) => props.statuses.find((s) => s.id === t.status_id)
const isDone = (id: ID) => props.allTasks.find((t) => t.id === id)?.done ?? true
const waits = (t: Task) => !t.done && t.blocked_by.some((b) => !isDone(b))
const person = (t: Task) => props.members.find((m) => m.user_id === t.assignee_id)

// Dragging
const drag = ref<{ id: ID; mode: 'move' | 'end'; x0: number; move: number; end: number } | null>(null)
function down(e: PointerEvent, t: Task) {
  const box = (e.currentTarget as SVGElement).getBoundingClientRect()
  drag.value = { id: t.id, mode: e.clientX > box.right - 8 && t.due_date ? 'end' : 'move', x0: e.clientX, move: 0, end: 0 }
  ;(e.currentTarget as SVGElement).setPointerCapture(e.pointerId)
}
function moveTo(e: PointerEvent) {
  const d = drag.value
  if (!d) return
  const days = Math.round((e.clientX - d.x0) / DAY)
  if (d.mode === 'move') d.move = days
  else d.end = days
}
function up(t: Task) {
  const d = drag.value
  drag.value = null
  if (!d) return
  if (!d.move && !d.end) { emit('open', t); return }
  const shift = (s: string | null, n: number) => (s ? fromDay(toDay(s) + n) : null)
  let start = shift(t.start_date, d.move)
  const due = shift(t.due_date, d.move + d.end)
  if (start && due && start > due) start = due
  emit('dates', t, start, due)
}

// Elbow arrows from each blocker's end to the waiting task's start.
const arrows = computed(() => props.tasks.flatMap((t) => {
  const to = span(t, drag.value ?? undefined)
  const ti = rowOf.value.get(t.id)
  if (!to || ti === undefined) return []
  return t.blocked_by.flatMap((b) => {
    const bt = props.tasks.find((x) => x.id === b)
    const from = bt && span(bt, drag.value ?? undefined)
    const bi = rowOf.value.get(b)
    if (!from || bi === undefined) return []
    // Out of the blocker's end, into the waiting bar's start from the left. With room in
    // between, one elbow just before the target; when the bars touch or overlap, run along the
    // gap between rows and come back, so the arrow always points into the bar.
    const x1 = x(from.e + 1) - 1, y1 = bi * ROW + ROW / 2
    const x2 = x(to.s), y2 = ti * ROW + ROW / 2
    const out = x1 + 8, into = x2 - 10
    const d = into >= out
      ? `M${x1} ${y1} H${into} V${y2} H${x2}`
      : `M${x1} ${y1} H${out} V${bi < ti ? ti * ROW : (ti + 1) * ROW} H${into} V${y2} H${x2}`
    return [{ key: `${b}-${t.id}`, d }]
  })
}))
// Open with today in view, a little left of the right edge.
const scroller = ref<HTMLElement>()
onMounted(() => {
  const el = scroller.value
  if (el) el.scrollLeft = Math.max(0, LEFT + x(today) - el.clientWidth * 0.7)
})
const groupSpan = (g: { tasks: Task[] }) => {
  const sp = g.tasks.map((t) => span(t)).filter(Boolean) as { s: number; e: number }[]
  return sp.length ? { s: Math.min(...sp.map((p) => p.s)), e: Math.max(...sp.map((p) => p.e)) } : null
}
</script>

<template>
  <div class="gantt">
    <div class="legend">
      <span><i class="lg solid" />Can start or in progress</span>
      <span><i class="lg dashed" />Waiting on another task</span>
      <span><svg width="22" height="10"><path d="M1 2 H8 V8 H18" fill="none" stroke="currentColor" stroke-width="1.4" /><path d="M16 5 L21 8 L16 11" fill="currentColor" /></svg>Blocked by</span>
      <span><i class="lg span" />Sub-project span</span>
      <span><i class="lg today" />Today</span>
    </div>
    <div class="frame">
      <div ref="scroller" class="scroll">
        <div class="grid" :style="{ width: `${LEFT + width}px` }">
          <!-- Left: names -->
          <div class="left" :style="{ width: `${LEFT}px` }">
            <div class="lhead" :style="{ height: `${HEAD}px` }">Task</div>
            <template v-for="r in rows" :key="r.kind === 'group' ? `g-${r.key}` : r.task.id">
              <div v-if="r.kind === 'group'" class="lrow grp" :style="{ height: `${ROW}px` }">
                <b class="truncate">{{ r.title }}</b><span>{{ r.done }} of {{ r.total }} done</span>
              </div>
              <button v-else type="button" class="lrow task" :style="{ height: `${ROW}px` }" @click="emit('open', r.task)">
                <span class="dot dot-sm" :style="{ background: statusOf(r.task)?.color }" />
                <span class="grow truncate">{{ r.task.title }}</span>
                <Avatar v-if="person(r.task)" :name="person(r.task)!.name" :color="personColor(r.task.assignee_id, members, me?.id)" size="sm" />
                <Avatar v-else empty size="sm" />
              </button>
            </template>
          </div>
          <!-- Right: time line -->
          <div class="right">
            <div class="thead" :style="{ height: `${HEAD}px`, width: `${width}px` }">
              <span v-for="w in weeks" :key="w" class="wk" :style="{ left: `${x(w)}px` }">{{ weekLabel(w) }}</span>
              <span class="tlabel" :style="{ left: `${x(today) + DAY / 2}px` }">Today</span>
            </div>
            <svg :width="width" :height="height" class="tl" @pointermove="moveTo">
              <defs>
                <marker id="gantt-arrow" viewBox="0 0 6 6" refX="5" refY="3" markerWidth="6" markerHeight="6" orient="auto">
                  <path d="M0 0 L6 3 L0 6 z" fill="currentColor" />
                </marker>
              </defs>
              <template v-for="(r, i) in rows" :key="r.kind === 'group' ? `bg-${r.key}` : `bg-${r.task.id}`">
                <rect v-if="r.kind === 'group'" x="0" :y="i * ROW" :width="width" :height="ROW" class="grpbg" />
                <line x1="0" :x2="width" :y1="(i + 1) * ROW" :y2="(i + 1) * ROW" class="hline" />
              </template>
              <line v-for="w in weeks" :key="`w${w}`" :x1="x(w)" :x2="x(w)" y1="0" :y2="height" class="vline" />
              <line :x1="x(today) + DAY / 2" :x2="x(today) + DAY / 2" y1="0" :y2="height" class="todayline" />
              <template v-for="(r, i) in rows" :key="`bar-${r.kind === 'group' ? r.key : r.task.id}`">
                <template v-if="r.kind === 'group' && groupSpan(r)">
                  <rect :x="x(groupSpan(r)!.s)" :y="i * ROW + ROW / 2 - 3" :width="x(groupSpan(r)!.e + 1) - x(groupSpan(r)!.s)" height="6" rx="3" class="span" />
                </template>
                <g v-else-if="r.kind === 'task' && span(r.task, drag ?? undefined)" class="bar" :class="{ waits: waits(r.task), done: r.task.done, dragging: drag?.id === r.task.id }"
                  @pointerdown="down($event, r.task)" @pointerup="up(r.task)">
                  <title>{{ r.task.title }}{{ r.task.start_date ? `, from ${shortDate(r.task.start_date)}` : '' }}{{ r.task.due_date ? `, due ${shortDate(r.task.due_date)}` : '' }}</title>
                  <rect :x="x(span(r.task, drag ?? undefined)!.s) + 1" :y="i * ROW + 12" :width="Math.max(8, x(span(r.task, drag ?? undefined)!.e + 1) - x(span(r.task, drag ?? undefined)!.s) - 2)"
                    :height="ROW - 24" rx="5" :style="waits(r.task) ? undefined : { fill: statusOf(r.task)?.color }" />
                </g>
              </template>
              <path v-for="a in arrows" :key="a.key" :d="a.d" class="arrow" marker-end="url(#gantt-arrow)" />
            </svg>
          </div>
        </div>
      </div>
    </div>
    <p class="hint">Bars run from a task's start date to its deadline. Drag a bar to move both dates, drag its end to change the deadline. Tasks without dates have no bar.</p>
  </div>
</template>

<style scoped>
.legend { display: flex; flex-wrap: wrap; gap: 6px 20px; font-size: 13px; color: var(--text-2); margin-bottom: 12px; }
.legend span { display: inline-flex; align-items: center; gap: 7px; }
.legend svg { color: var(--text-2); }
.lg { display: inline-block; width: 22px; height: 9px; border-radius: 3px; }
.lg.solid { background: var(--accent); }
.lg.dashed { border: 1.5px dashed #b91c1c; height: 10px; }
.lg.span { height: 5px; background: #9ca3af; }
.lg.today { width: 2px; height: 14px; background: #e11d48; }
.frame { border: 1px solid var(--border); border-radius: var(--r-card); background: var(--surface); overflow: hidden; }
.scroll { overflow: auto; max-height: 70vh; }
.grid { display: flex; position: relative; }
.left { position: sticky; left: 0; z-index: 2; background: var(--surface); border-right: 1px solid var(--border); flex: none; }
.lhead, .thead { position: sticky; top: 0; z-index: 3; background: var(--surface); border-bottom: 1px solid var(--border); }
.lhead { display: flex; align-items: center; padding: 0 14px; font-size: 13px; color: var(--text-2); }
.lrow { display: flex; align-items: center; gap: 9px; width: 100%; padding: 0 12px 0 14px; border-bottom: 1px solid var(--divider); font-size: 14px; color: var(--text); text-align: left; }
.lrow.grp { background: var(--surface-sunk); justify-content: space-between; }
.lrow.grp b { font-weight: 600; }
.lrow.grp span { font-size: 13px; color: var(--muted); flex: none; }
.lrow.task { padding-left: 24px; }
.lrow.task:hover { background: var(--surface-sunk); }
.right { flex: none; position: relative; }
.thead { position: sticky; }
.wk { position: absolute; top: 12px; font-size: 13px; color: var(--text-2); padding-left: 6px; border-left: 1px solid var(--border); height: 28px; }
.tlabel { position: absolute; top: 0; transform: translateX(-50%); font-size: 11px; font-weight: 600; color: #e11d48; }
.tl { display: block; color: var(--text-2); }
.grpbg { fill: var(--surface-sunk); }
.hline { stroke: var(--divider); }
.vline { stroke: var(--divider); }
.todayline { stroke: #e11d48; stroke-width: 2; }
.span { fill: #9ca3af; }
.bar { cursor: grab; }
.bar rect { fill: var(--accent); }
.bar.done rect { opacity: 0.45; }
.bar.waits rect { fill: transparent; stroke: #b91c1c; stroke-width: 1.5; stroke-dasharray: 5 3; }
.bar.dragging { cursor: grabbing; opacity: 0.8; }
.arrow { fill: none; stroke: currentColor; stroke-width: 1.3; opacity: 0.75; }
.hint { margin-top: 10px; font-size: 14px; color: var(--muted); }
</style>
