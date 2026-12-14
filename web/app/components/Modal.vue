<script setup lang="ts">
// Centered dialog on desktop. Esc and the backdrop close it.
const emit = defineEmits<{ close: [] }>()
const props = defineProps<{ title?: string; labelledby?: string; width?: number }>()
function onKey(e: KeyboardEvent) { if (e.key === 'Escape') emit('close') }
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <div class="overlay" @mousedown.self="emit('close')">
      <div class="modal" role="dialog" aria-modal="true" :aria-label="props.title" :style="props.width ? { width: `${props.width}px` } : undefined">
        <slot />
      </div>
    </div>
  </Teleport>
</template>
