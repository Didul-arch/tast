<script setup lang="ts">
import type { Task } from '~/utils/types'

const day = todayStr()
const { data: tasks, refresh } = await useAsyncData('today', () => api<Task[]>('/api/today', { query: { date: day } }), { default: () => [] })
const { refresh: refreshShell } = useWorkspace()
usePolling(refresh)

const overdue = computed(() => tasks.value.filter((t) => t.due_date && daysFrom(t.due_date, day) < 0))
const dueToday = computed(() => tasks.value.filter((t) => t.due_date && daysFrom(t.due_date, day) === 0))
const picked = computed(() => tasks.value.filter((t) => !t.due_date || daysFrom(t.due_date, day) > 0))
const subtitle = computed(() => {
  const n = tasks.value.length
  const o = overdue.value.length
  return `${dayHeading(day)}. ${plural(n, 'task')}${o ? `, ${o} of them overdue` : ''}.`
})

const editing = ref<Task | null>(null)
async function toggle(t: Task) {
  await api(`/api/tasks/${t.id}`, { method: 'PATCH', body: { done: !t.done } })
  await Promise.all([refresh(), refreshShell()])
}
</script>

<template>
  <div class="main-narrow">
    <h1 class="h1">Today</h1>
    <p class="subtitle">{{ subtitle }}</p>

    <template v-for="g in [
      { label: 'Overdue', items: overdue, warn: true },
      { label: 'Due today', items: dueToday, warn: false },
      { label: 'Picked for today', items: picked, warn: false },
    ]" :key="g.label">
      <template v-if="g.items.length">
        <h2 class="group-label" :class="{ warn: g.warn }">{{ g.label }}</h2>
        <div class="list">
          <TaskRow v-for="t in g.items" :key="t.id" :task="t" variant="today" @toggle="toggle" @open="editing = t" />
        </div>
      </template>
    </template>

    <p v-if="!tasks.length" class="card empty first">Nothing for today yet. Flag a few tasks in your projects.</p>

    <NuxtLink to="/" class="pick">Pick more from your projects</NuxtLink>
    <TaskModal v-if="editing" :task="editing" @close="editing = null" @saved="refresh(); refreshShell()" />
  </div>
</template>

<style scoped>
.group-label:first-of-type { margin-top: 23px; }
.first { margin-top: 24px; }
.pick {
  margin-top: 25px; height: 52px; display: grid; place-items: center; border-radius: var(--r-card);
  border: 1px dashed var(--dashed); color: var(--link); font-size: 14px; font-weight: 500;
}
.pick:hover { background: var(--surface); }
</style>
