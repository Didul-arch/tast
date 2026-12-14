<script setup lang="ts">
const props = defineProps<{ name?: string | null; color?: string; size?: 'sm' | 'md' | 'lg' | 'xl'; empty?: boolean }>()
</script>

<template>
  <span v-if="props.empty" class="avatar unassigned" :class="props.size" title="Unassigned">+</span>
  <span v-else class="avatar" :class="props.size" :style="{ background: props.color }" :title="props.name ?? ''">
    {{ initials(props.name ?? '?') }}
  </span>
</template>
