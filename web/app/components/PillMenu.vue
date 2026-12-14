<script setup lang="ts">
// A pill that opens a small styled menu. Replaces native <select>, whose popup the OS draws (and draws badly in dark mode).
const props = defineProps<{ label: string; display: string; set?: boolean; options: { value: string; label: string }[] }>()
const model = defineModel<string>({ required: true })
const open = ref(false)
const root = ref<HTMLElement>()

function pick(v: string) { model.value = v; open.value = false }
function outside(e: MouseEvent) { if (!root.value?.contains(e.target as Node)) open.value = false }
watch(open, (o) => (o ? document.addEventListener('mousedown', outside) : document.removeEventListener('mousedown', outside)))
onBeforeUnmount(() => document.removeEventListener('mousedown', outside))
defineExpose({ close: () => (open.value = false) })
</script>

<template>
  <div ref="root" class="pm" @keydown.esc.stop="open = false">
    <button type="button" class="pill" :class="{ set: props.set }" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open">
      {{ label }} <b>{{ display }}</b>
    </button>
    <div v-if="open" class="menu" role="listbox" :aria-label="label">
      <button
        v-for="o in options" :key="o.value" type="button" role="option" class="opt"
        :class="{ on: o.value === model }" :aria-selected="o.value === model" @click="pick(o.value)"
      >{{ o.label }}</button>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.pm { position: relative; }
.pill {
  display: inline-flex; align-items: center; gap: 6px; height: 40px; padding: 0 16px;
  border: 1px solid var(--border); border-radius: 999px; background: var(--surface);
  font-size: 15px; color: var(--muted);
}
.pill:hover { background: var(--surface-sunk); }
.pill b { font-weight: 500; color: var(--text); }
.pill.set { background: var(--accent-soft); border-color: var(--accent-soft-border); }
.pill.set b { color: var(--accent-text); }
.menu {
  position: absolute; z-index: 10; top: calc(100% + 6px); left: 0; min-width: 200px; max-height: 280px; overflow-y: auto;
  padding: 6px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); box-shadow: var(--shadow-pop);
  display: flex; flex-direction: column; gap: 2px;
}
.opt { text-align: left; height: 36px; padding: 0 10px; border-radius: 8px; font-size: 14px; color: var(--text-2); white-space: nowrap; }
.opt:hover { background: var(--surface-sunk); color: var(--text); }
.opt.on { background: var(--accent-soft); color: var(--accent-text); font-weight: 500; }
</style>
