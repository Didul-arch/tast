<script setup lang="ts">
import type { DashboardCard } from '~/utils/types'
const props = defineProps<{ p: DashboardCard }>()
const { me } = useSession()

const nextAssignee = computed(() => {
  const id = props.p.next_task?.assignee_id
  if (!id || id === me.value?.id) return null
  return props.p.members.find((m) => m.user_id === id)?.name.split(' ')[0] ?? null
})
const activityChip = computed(() => {
  const p = props.p
  if (p.stalled) return { warn: true, text: `No activity for ${p.days_since_activity} days` }
  if (!p.last_activity_at) return { warn: false, text: 'No activity yet' }
  return { warn: false, text: `Updated ${ago(p.last_activity_at)}` }
})
const people = computed(() => (props.p.members.length > 1 ? `${props.p.members.length} people` : 'Just you'))
</script>

<template>
  <NuxtLink :to="`/projects/${p.id}`" class="card pcard">
    <div class="head">
      <h3 class="title truncate">{{ p.name }}</h3>
      <AvatarStack class="desktop-only" :members="p.members" />
      <span class="people mobile-only">{{ people }}</span>
    </div>
    <ProgressBar class="prog" :percent="p.percent" />
    <p class="next truncate">
      <template v-if="p.next_task"><span class="muted">Next:</span> {{ p.next_task.title }}<template v-if="nextAssignee"> ({{ nextAssignee }})</template></template>
      <span v-else class="muted">No open tasks. Add the next step.</span>
    </p>
    <div class="chips">
      <span class="chip desktop-only">{{ p.deadline ? `Due ${shortDate(p.deadline)}` : 'No deadline' }}</span>
      <span class="chip" :class="{ warn: activityChip.warn }">{{ activityChip.text }}</span>
      <span v-if="p.sub_projects" class="chip desktop-only">{{ plural(p.sub_projects, 'sub-project') }}</span>
    </div>
  </NuxtLink>
</template>

<style scoped>
.pcard { display: block; padding: 19px 20px 20px; transition: border-color 0.15s; }
.pcard:hover { border-color: #d4d4d8; }
:root[data-theme='dark'] .pcard:hover { border-color: #3f3f46; }
.head { height: 30px; display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.title { font-size: 17px; line-height: 22px; font-weight: 600; color: var(--text); }
.prog { margin-top: 12px; height: 20px; }
.next { margin-top: 12px; font-size: 14px; line-height: 20px; color: var(--text); }
.chips { margin-top: 14px; }
.people { font-size: 13px; color: var(--muted); flex: none; }
@media (max-width: 767px) {
  .pcard { padding: 16px 17px 16px; }
  .head { height: 24px; }
  .title { font-size: 18px; }
  .people { font-size: 14px; }
  .next { font-size: 16px; line-height: 22px; }
  .chip { height: 26px; font-size: 14px; padding: 0 8px; }
  .progress :deep(.pct) { font-size: 15px; }
  .prog { margin-top: 9px; }
  .next { margin-top: 9px; }
  .chips { margin-top: 10px; }
}
</style>
