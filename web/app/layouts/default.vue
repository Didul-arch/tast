<script setup lang="ts">
const { refresh } = useWorkspace()
const { open, show } = useQuickAdd()
const router = useRouter()
// The sidebar folds away (button or Ctrl/Cmd+\), remembered on this device.
const folded = useState('sidebar-folded', () => false)
onMounted(() => { folded.value = localStorage.getItem('sidebar-folded') === '1' })
watch(folded, (f) => localStorage.setItem('sidebar-folded', f ? '1' : '0'))

onMounted(refresh)
usePolling(refresh, 20_000)

// N = new, / = search, Esc closes whatever is open (handled by each dialog).
function onKey(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key === '\\') { e.preventDefault(); folded.value = !folded.value; return }
  const t = e.target as HTMLElement
  if (e.metaKey || e.ctrlKey || e.altKey || t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)) return
  if (open.value) return
  if (e.key === 'n' || e.key === 'N') { e.preventDefault(); show() }
  if (e.key === '/') { e.preventDefault(); router.push('/search') }
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="shell">
    <AppSidebar v-if="!folded" class="desktop-only" @fold="folded = true" />
    <button v-else type="button" class="unfold desktop-only" aria-label="Show sidebar (Ctrl+\)" title="Show sidebar (Ctrl+\)" @click="folded = false"><Icon name="panel" :size="18" /></button>
    <main class="main"><slot /></main>
    <MobileTabs class="mobile-only" />
    <QuickAdd v-if="open" />
    <DocViewer />
  </div>
</template>

<style scoped>
.unfold { position: fixed; top: 18px; left: 14px; z-index: 20; display: grid; place-items: center; width: 34px; height: 34px; border-radius: 8px; color: var(--text-2); background: var(--surface); border: 1px solid var(--border); }
.unfold:hover { color: var(--text); }
.unfold + .main { padding-left: 72px; }
</style>
