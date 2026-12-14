<script setup lang="ts">
import type { Activity, Member } from '~/utils/types'
const props = defineProps<{ items: Activity[]; membersOf?: (projectId: string) => Member[] | undefined; showProject?: boolean; max?: number }>()
const { me } = useSession()
const grouped = computed(() => groupActivity(props.items).slice(0, props.max ?? 8))
const color = (a: Activity) => personColor(a.actor_id, props.membersOf?.(a.project_id), me.value?.id)
</script>

<template>
  <div class="card alist">
    <p v-if="!grouped.length" class="empty">Nothing has happened yet.</p>
    <div v-for="a in grouped" :key="a.id" class="aitem">
      <Avatar :name="a.actor_name" :color="color(a)" :size="showProject ? 'md' : 'sm'" />
      <div class="grow">
        <p class="atext">{{ activityText(a, me?.id) }}</p>
        <p class="asub">{{ showProject ? `${a.project_name}, ${ago(a.created_at)}` : ago(a.created_at) }}</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.alist { padding: 8px 16px; }
.aitem { display: flex; gap: 11px; padding: 12px 0 11px; }
.aitem + .aitem { border-top: 1px solid var(--divider); }
.atext { font-size: 14px; line-height: 21px; color: var(--text); }
.asub { margin-top: 1px; font-size: 12px; line-height: 16px; color: var(--muted); }
</style>
