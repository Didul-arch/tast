<script setup lang="ts">
const route = useRoute()
const { show } = useQuickAdd()
const tabs = [
  { to: '/', label: 'Dashboard' },
  { to: '/today', label: 'Today' },
  { to: '/inbox', label: 'Inbox' },
  { to: '/search', label: 'Search' },
]
const isActive = (to: string) =>
  to === '/' ? route.path === '/' || route.path.startsWith('/projects') || route.path.startsWith('/notes') : route.path.startsWith(to)
</script>

<template>
  <div>
  <button class="fab" type="button" aria-label="New task or note" @click="show()"><Icon name="plus" :size="26" :stroke="2.2" /></button>
  <nav class="tabs" aria-label="Main">
    <NuxtLink v-for="t in tabs" :key="t.to" :to="t.to" class="tab" :class="{ on: isActive(t.to) }">{{ t.label }}</NuxtLink>
  </nav>
  </div>
</template>

<style scoped>
.tabs {
  position: fixed; left: 0; right: 0; bottom: 0; z-index: 30; height: calc(72px + env(safe-area-inset-bottom));
  padding-bottom: env(safe-area-inset-bottom); display: grid; grid-template-columns: repeat(4, 1fr);
  background: var(--surface); border-top: 1px solid var(--border);
}
.tab { position: relative; display: grid; place-items: center; padding-bottom: 6px; font-size: 13px; font-weight: 600; color: var(--muted); }
.tab.on { color: var(--accent-text); }
.tab.on::before { content: ''; position: absolute; top: 20px; width: 20px; height: 3px; border-radius: 2px; background: var(--accent); }
.fab {
  position: fixed; right: 17px; bottom: calc(92px + env(safe-area-inset-bottom)); z-index: 31;
  width: 58px; height: 58px; border-radius: 16px; display: grid; place-items: center;
  background: var(--accent); color: #fff; box-shadow: var(--shadow-fab);
}
</style>
