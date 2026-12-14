<script setup lang="ts">
defineProps<{ percent: number; label?: string }>()
</script>

<template>
  <div class="progress">
    <div class="bar" role="progressbar" :aria-valuenow="percent" aria-valuemin="0" aria-valuemax="100">
      <span :style="{ width: `${percent}%` }" />
    </div>
    <span class="pct">{{ label ?? `${percent}%` }}</span>
  </div>
</template>
