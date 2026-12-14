<script setup lang="ts">
import type { SearchResult, Task } from '~/utils/types'

const route = useRoute()
const router = useRouter()
const { pathOf, rootOf } = useWorkspace()
const { cache } = useMembers()
const q = ref((route.query.q as string) ?? '')
const res = ref<SearchResult | null>(null)
const editing = ref<Task | null>(null)

let timer: ReturnType<typeof setTimeout>
async function run() {
  const term = q.value.trim()
  router.replace({ query: term ? { q: term } : {} })
  res.value = term ? await api<SearchResult>('/api/search', { query: { q: term } }) : null
}
watch(q, () => { clearTimeout(timer); timer = setTimeout(run, 200) })
onMounted(run)

const total = computed(() => (res.value ? res.value.tasks.length + res.value.notes.length : 0))
function taskSub(t: Task) {
  const parts = [pathOf(t.project_id)]
  const who = t.project_id ? cache.value[rootOf(t.project_id) ?? t.project_id]?.find((m) => m.user_id === t.assignee_id) : undefined
  if (who) parts.push(who.name.split(' ')[0]!)
  if (t.done) parts.push(`done ${shortDate(t.updated_at.slice(0, 10))}`)
  else if (isOverdue(t.due_date, t.done)) parts.push('overdue')
  else if (t.due_date) parts.push(`due ${dueLabel(t.due_date).toLowerCase()}`)
  return parts.join(', ')
}
/** The sentence around the first hit, in quotes. */
function snippet(body: string) {
  const term = q.value.trim().toLowerCase()
  const plain = parseFrontmatter(body).content.replace(/[#>*_`[\]]/g, '').replace(/\s+/g, ' ')
  const i = plain.toLowerCase().indexOf(term)
  if (i < 0) return ''
  const start = Math.max(plain.lastIndexOf('.', i) + 1, i - 60)
  const endDot = plain.indexOf('.', i)
  const end = Math.min(endDot < 0 ? plain.length : endDot, i + 80)
  return `"${plain.slice(start, end).trim()}"`
}
</script>

<template>
  <div class="main-narrow">
    <h1 class="h1">Search</h1>
    <label class="box">
      <Icon name="search" :size="18" />
      <input v-model="q" class="input sinput" placeholder="Search tasks and notes" aria-label="Search" autofocus>
    </label>

    <template v-if="res">
      <p class="count">{{ plural(total, 'result') }} in projects you can see</p>
      <template v-if="res.tasks.length">
        <h2 class="group-label">Tasks ({{ res.tasks.length }})</h2>
        <div class="list">
          <button v-for="t in res.tasks" :key="t.id" type="button" class="hit" @click="editing = t">
            <span class="ht">{{ t.title }}</span><span class="hs">{{ taskSub(t) }}</span>
          </button>
        </div>
      </template>
      <template v-if="res.notes.length">
        <h2 class="group-label">Notes ({{ res.notes.length }})</h2>
        <div class="list">
          <NuxtLink v-for="n in res.notes" :key="n.id" :to="`/notes/${n.id}`" class="hit">
            <span class="ht">{{ n.title }}</span>
            <span class="hs truncate">{{ pathOf(n.project_id) }}<template v-if="snippet(n.body)">: {{ snippet(n.body) }}</template></span>
          </NuxtLink>
        </div>
      </template>
    </template>
    <TaskModal v-if="editing" :task="editing" @close="editing = null" @saved="run" />
  </div>
</template>

<style scoped>
.box { position: relative; display: block; margin-top: 23px; color: var(--muted); }
.box svg { position: absolute; left: 16px; top: 14px; }
.sinput { height: 47px; padding-left: 46px; font-size: 16px; }
.count { margin-top: 26px; font-size: 14px; color: var(--muted); }
.group-label { margin: 19px 0 8px; font-size: 14px; }
.list + .group-label { margin-top: 30px; }
.hit { display: flex; flex-direction: column; width: 100%; text-align: left; padding: 14px 16px 13px; gap: 2px; }
.hit:hover { background: var(--surface-sunk); }
.ht { font-size: 16px; line-height: 22px; color: var(--text); }
.hs { font-size: 13px; line-height: 18px; color: var(--muted); }
</style>
