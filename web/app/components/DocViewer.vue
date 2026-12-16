<script setup lang="ts">
// Shows an uploaded image or PDF over the page. PDFs use the browser's own viewer.
const { list, at, close } = useDocViewer()
const doc = computed(() => list.value[at.value])
const broken = ref(false)
watch(doc, () => { broken.value = false })
const step = (d: number) => { at.value = (at.value + d + list.value.length) % list.value.length }
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') close()
  else if (e.key === 'ArrowRight' && list.value.length > 1) step(1)
  else if (e.key === 'ArrowLeft' && list.value.length > 1) step(-1)
}
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div v-if="doc" class="viewer" role="dialog" aria-modal="true" :aria-label="doc.name" @click.self="close()">
    <header class="vbar">
      <span class="kind" :class="doc.kind">{{ doc.kind }}</span>
      <span class="vname truncate">{{ doc.name }}</span>
      <span v-if="list.length > 1" class="vcount">{{ at + 1 }} / {{ list.length }}</span>
      <span class="grow" />
      <a class="vbtn" :href="`/api/files/${doc.id}?download=1`" :download="doc.name">Download</a>
      <a class="vbtn" :href="`/api/files/${doc.id}`" target="_blank" rel="noopener">Open in new tab</a>
      <button type="button" class="vbtn icon" aria-label="Close" @click="close()"><Icon name="x" :size="18" /></button>
    </header>
    <div class="vbody" @click.self="close()">
      <button v-if="list.length > 1" type="button" class="vnav prev" aria-label="Previous file" @click="step(-1)"><Icon name="chevronLeft" :size="22" /></button>
      <iframe v-if="doc.kind === 'PDF'" :key="doc.id" class="vpdf" :src="`/api/files/${doc.id}`" :title="doc.name" />
      <p v-else-if="broken" class="vbroken">This file couldn't be loaded. It may have been deleted.</p>
      <img v-else :key="doc.id" class="vimg" :src="`/api/files/${doc.id}`" :alt="doc.name" @error="broken = true">
      <button v-if="list.length > 1" type="button" class="vnav next" aria-label="Next file" @click="step(1)"><Icon name="chevronRight" :size="22" /></button>
    </div>
  </div>
</template>

<style scoped>
.viewer { position: fixed; inset: 0; z-index: 100; display: flex; flex-direction: column; background: rgba(10, 10, 14, 0.86); backdrop-filter: blur(2px); }
.vbar { display: flex; align-items: center; gap: 10px; padding: 10px 14px; color: #f4f4f5; }
.vname { font-size: 15px; font-weight: 500; min-width: 0; }
.vcount { font-size: 13px; color: #a1a1aa; flex: none; }
.vbtn { flex: none; display: inline-flex; align-items: center; height: 34px; padding: 0 12px; border-radius: 8px; font-size: 14px; color: #f4f4f5; background: rgba(255, 255, 255, 0.08); }
.vbtn:hover { background: rgba(255, 255, 255, 0.16); }
.vbtn.icon { padding: 0 8px; }
.vbody { position: relative; flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; padding: 0 64px 20px; }
.vimg { max-width: 100%; max-height: 100%; object-fit: contain; border-radius: 6px; background: #fff; }
.vbroken { color: #d4d4d8; font-size: 15px; }
.vpdf { width: min(1000px, 100%); height: 100%; border: 0; border-radius: 8px; background: #fff; }
.vnav { position: absolute; top: 50%; transform: translateY(-50%); width: 44px; height: 44px; display: grid; place-items: center; border-radius: 50%; color: #f4f4f5; background: rgba(255, 255, 255, 0.1); }
.vnav:hover { background: rgba(255, 255, 255, 0.2); }
.prev { left: 12px; }
.next { right: 12px; }
@media (max-width: 767px) {
  .vbar a.vbtn:not([download]) { display: none; }
  .vbody { padding: 0 0 12px; }
  .vnav { top: auto; bottom: 20px; transform: none; }
}
</style>
