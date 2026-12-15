<script setup lang="ts">
import type { Notification } from '~/utils/types'

// The Inbox: what changed for you (assigned to you, deadlines moved, project access, notes edited).
const { data: items, refresh } = await useAsyncData('notifications', () => api<Notification[]>('/api/notifications'), { default: () => [] })
const { refresh: refreshShell } = useWorkspace()
const { me } = useSession()
usePolling(refresh)

type Filter = 'unread' | 'all' | 'assigned' | 'access'
const filter = ref<Filter>('unread')
const ACCESS = ['member_joined', 'removed']
const matches = (n: Notification, f: Filter) =>
  f === 'all' || (f === 'unread' && !n.read) || (f === 'assigned' && n.kind === 'assigned') || (f === 'access' && ACCESS.includes(n.kind))
const filters = computed(() => ([
  ['unread', 'Unread'], ['all', 'All'], ['assigned', 'Assigned to me'], ['access', 'Project access'],
] as const).map(([key, label]) => ({ key, label, count: items.value.filter((n) => matches(n, key)).length })))
const shown = computed(() => items.value.filter((n) => matches(n, filter.value)))

// Grouped by day: "Today", "Yesterday", "3 days ago".
const groups = computed(() => {
  const out: { label: string; items: Notification[] }[] = []
  for (const n of shown.value) {
    const a = ago(n.created_at)
    const label = a[0]!.toUpperCase() + a.slice(1)
    const last = out[out.length - 1]
    if (last?.label === label) last.items.push(n)
    else out.push({ label, items: [n] })
  }
  return out
})

const when = (iso: string) => {
  const d = new Date(iso)
  const hours = Math.floor((Date.now() - d.getTime()) / 3_600_000)
  if (hours < 1) return 'just now'
  if (hours < 24) return `${plural(hours, 'hour')} ago`
  return ago(iso)
}
const link = (n: Notification) => (n.note_id ? `/notes/${n.note_id}` : n.task_id && n.kind !== 'removed' ? `/tasks/${n.task_id}` : n.project_id ? `/projects/${n.project_id}` : '/')
const linkLabel = (n: Notification) => (n.note_id ? 'Open note' : n.task_id ? 'Open task' : n.kind === 'removed' ? '' : 'Open project')

async function markRead(ids: number[] = []) {
  await api('/api/notifications/read', { method: 'POST', body: { ids } })
  await Promise.all([refresh(), refreshShell()])
}
async function open(n: Notification) {
  if (!n.read) await markRead([n.id])
  await navigateTo(link(n))
}
const unread = computed(() => items.value.filter((n) => !n.read).length)
</script>

<template>
  <div class="inbox">
    <h1 class="h1">Inbox</h1>
    <p class="subtitle">What changed for you: tasks assigned to you, deadlines that moved, and changes to your projects.</p>

    <button class="btn markall" type="button" :disabled="!unread" @click="markRead()">Mark all as read</button>

    <div class="filters" role="tablist" aria-label="Filter">
      <button v-for="f in filters" :key="f.key" type="button" role="tab" class="fchip" :class="{ on: filter === f.key }"
        :aria-selected="filter === f.key" @click="filter = f.key">
        {{ f.label }} <span class="n">{{ f.count }}</span>
      </button>
    </div>

    <p v-if="!shown.length" class="card empty">
      {{ filter === 'unread' ? "You're all caught up." : 'Nothing here yet. When someone assigns you a task or changes your projects, it shows up here.' }}
    </p>

    <template v-for="g in groups" :key="g.label">
      <h2 class="group-label">{{ g.label }}</h2>
      <div class="list">
        <div v-for="n in g.items" :key="n.id" class="nrow" :class="{ read: n.read }">
          <span class="udot" :class="{ on: !n.read }" aria-hidden="true" />
          <Avatar v-if="n.actor_name" :name="n.actor_name" :color="personColor(n.actor_id, undefined, me?.id)" size="md" />
          <div class="grow">
            <p class="ntext">{{ notificationText(n).text }}</p>
            <p class="nmeta">
              <span class="tag" :class="notificationText(n).tone">{{ notificationText(n).tag }}</span>
              <span v-if="n.project_path">{{ n.project_path }}</span>
              <span>{{ when(n.created_at) }}</span>
            </p>
          </div>
          <button v-if="linkLabel(n)" type="button" class="link open" @click="open(n)">{{ linkLabel(n) }}</button>
          <button v-if="!n.read" type="button" class="tick" title="Mark as read" aria-label="Mark as read" @click="markRead([n.id])">
            <Icon name="check" :size="18" />
          </button>
          <span v-else class="tick" />
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.inbox { max-width: 860px; }
.markall { margin-top: 24px; height: 46px; padding: 0 15px; font-size: 15px; border-radius: 10px; }
.markall:disabled { opacity: 0.5; cursor: default; }
.filters { margin-top: 20px; display: flex; flex-wrap: wrap; gap: 8px; }
.fchip { height: 38px; padding: 0 13px; border-radius: 999px; border: 1px solid var(--border); background: var(--surface); font-size: 15px; color: var(--text-2); }
.fchip .n { color: var(--faint); margin-left: 2px; }
.fchip.on { background: var(--text); border-color: var(--text); color: var(--bg); font-weight: 500; }
.fchip.on .n { color: inherit; opacity: 0.7; }
.group-label { margin: 22px 0 9px; }
.empty { margin-top: 22px; }
.nrow { display: flex; align-items: flex-start; gap: 12px; padding: 15px 18px 15px 14px; background: var(--accent-soft); }
:root[data-theme='dark'] .nrow { background: var(--surface-sunk); }
.nrow.read { background: var(--surface); }
.udot { width: 8px; height: 8px; border-radius: 50%; margin-top: 12px; flex: none; }
.udot.on { background: var(--accent); }
.nrow :deep(.avatar) { margin-top: 1px; }
.ntext { font-size: 15px; line-height: 21px; font-weight: 500; color: var(--text); }
.read .ntext { font-weight: 400; }
.nmeta { margin-top: 3px; display: flex; flex-wrap: wrap; align-items: center; gap: 10px; font-size: 13px; color: var(--muted); }
.tag { display: inline-flex; align-items: center; height: 20px; padding: 0 7px; border-radius: 4px; font-weight: 600; background: var(--chip); color: var(--chip-text); }
.tag.warn { background: var(--warn-bg); color: var(--warn-text); }
.tag.accent { background: var(--accent-soft-border); color: var(--accent-text); }
.tag.ok { background: rgba(21, 128, 61, 0.12); color: #15803d; }
:root[data-theme='dark'] .tag.ok { color: #4ade80; }
.open { flex: none; margin-top: 8px; font-size: 15px; }
.tick { flex: none; width: 30px; height: 30px; display: grid; place-items: center; margin-top: 3px; color: var(--muted); border-radius: 6px; }
button.tick:hover { background: var(--chip); color: var(--text); }
@media (max-width: 767px) {
  .nrow { flex-wrap: wrap; padding: 14px; }
  .nrow > .grow { flex: 1 1 calc(100% - 64px); min-width: 0; }
  .open { margin: 0 auto 0 60px; }
  .tick { margin-top: 0; }
}
</style>
