<script setup lang="ts">
import type { ID, Member } from '~/utils/types'
const props = defineProps<{ members: Member[]; size?: 'sm' | 'md' | 'lg'; max?: number }>()
const { me } = useSession()
const shown = computed(() => props.members.slice(0, props.max ?? 5))
const colorOf = (id: ID) => personColor(id, props.members, me.value?.id)
</script>

<template>
  <span class="stack">
    <Avatar v-for="m in shown" :key="m.user_id" :name="m.name" :color="colorOf(m.user_id)" :size="props.size" />
  </span>
</template>
