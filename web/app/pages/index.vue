<script setup lang="ts">
import type { Activity, DashboardCard, Task } from '~/utils/types'

const { me } = useSession()
const { data: cards, refresh: refreshCards } = await useAsyncData('dashboard', () =>
  api<DashboardCard[]>('/api/dashboard', { query: { date: todayStr() } }), { default: () => [] })
const { data: activity, refresh: refreshActivity } = await useAsyncData('recent-activity', () =>
  api<Activity[]>('/api/activity'), { default: () => [] })
const { data: today } = await useAsyncData('dash-today', () =>
  api<Task[]>('/api/today', { query: { date: todayStr() } }), { default: () => [] })
usePolling(() => { refreshCards(); refreshActivity() })

const summary = computed(() => {
  const n = cards.value.length
  if (n === 0) return 'No active projects yet. Press N to start one.'
  const stalled = cards.value.filter((c) => c.stalled)
  let s = `${plural(n, 'active project')}.`
  if (stalled.length === 1) s += ` One has had no activity for ${stalled[0]!.days_since_activity} days.`
  else if (stalled.length > 1) s += ` ${stalled.length} have had no activity for a week or more.`
  return s
})
const membersOf = (projectId: string) => cards.value.find((c) => c.id === projectId)?.members
</script>

<template>
  <div class="dash">
    <header class="page-head">
      <div>
        <h1 class="h1">Dashboard</h1>
        <p class="subtitle desktop-only">{{ summary }}</p>
      </div>
      <NuxtLink to="/today" class="card today-pill desktop-only">
        <span class="dot" :style="{ background: 'var(--danger-dot)' }" />
        <span>{{ plural(today.length, 'task') }} for today</span>
        <span class="link">Open Today</span>
      </NuxtLink>
      <Avatar class="mobile-only" :name="me?.name" :color="PALETTE[0]" size="lg" />
    </header>

    <NuxtLink to="/today" class="card today-pill wide mobile-only">
      <span class="dot" :style="{ background: 'var(--danger-dot)' }" />
      <span class="grow">{{ plural(today.length, 'task') }} for today</span>
      <span class="link">Open</span>
    </NuxtLink>

    <div class="cols">
      <section>
        <h2 class="section-label desktop-only">Active projects</h2>
        <div class="cards">
          <ProjectCard v-for="c in cards" :key="c.id" :p="c" />
        </div>
      </section>
      <section class="desktop-only side">
        <h2 class="section-label">Recent activity</h2>
        <ActivityList :items="activity" :max="4" :members-of="membersOf" show-project />
      </section>
    </div>
  </div>
</template>

<style scoped>
.today-pill {
  display: inline-flex; align-items: center; gap: 10px; height: 44px; padding: 0 17px 0 17px; margin-top: 13px;
  font-size: 14px; font-weight: 500; color: var(--text); border-radius: 10px;
}
.today-pill .link { margin-left: 2px; }
.cols { margin-top: 24px; display: grid; grid-template-columns: minmax(0, 1fr) 280px; gap: 28px; align-items: start; }
.cards { margin-top: 12px; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.side .card { margin-top: 12px; }
.side { display: block; }
@media (max-width: 1100px) {
  .cols { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 767px) {
  .page-head { align-items: center; }
  .h1 { font-size: 32px; line-height: 40px; }
  .today-pill.wide { display: flex; margin-top: 16px; height: 50px; padding: 0 16px; border-radius: 12px; font-size: 16px; }
  .cols { margin-top: 17px; }
  .cards { margin-top: 0; grid-template-columns: minmax(0, 1fr); }
}
</style>
