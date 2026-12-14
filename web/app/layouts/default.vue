<script setup lang="ts">
const { refresh } = useWorkspace()
const { open, show } = useQuickAdd()
const router = useRouter()

onMounted(refresh)
usePolling(refresh, 20_000)

// N = new, / = search, Esc closes whatever is open (handled by each dialog).
function onKey(e: KeyboardEvent) {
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
    <AppSidebar class="desktop-only" />
    <main class="main"><slot /></main>
    <MobileTabs class="mobile-only" />
    <QuickAdd v-if="open" />
  </div>
</template>
