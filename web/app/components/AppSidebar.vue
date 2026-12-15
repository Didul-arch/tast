<script setup lang="ts">
const { me, logout } = useSession()
const { sidebarProjects, childrenOf, todayCount, inboxCount, colorOf } = useWorkspace()
const { show } = useQuickAdd()
const route = useRoute()
const emit = defineEmits<{ fold: [] }>()

const nav = computed(() => [
  { to: '/', label: 'Dashboard', count: null },
  { to: '/today', label: 'Today', count: todayCount.value },
  { to: '/inbox', label: 'Inbox', count: inboxCount.value },
  { to: '/search', label: 'Search', count: null },
])
const isActive = (to: string) => (to === '/' ? route.path === '/' : route.path.startsWith(to))
const projectActive = (id: string) => route.path === `/projects/${id}` || route.query.project === id
</script>

<template>
  <aside class="sidebar">
    <div class="brand"><NuxtLink to="/"><Logo /></NuxtLink>
      <button type="button" class="fold" aria-label="Hide sidebar (Ctrl+\)" title="Hide sidebar (Ctrl+\)" @click="emit('fold')"><Icon name="panel" :size="18" /></button>
    </div>

    <button class="new" type="button" @click="show()">
      <span>+ New</span><kbd>N</kbd>
    </button>

    <nav class="nav" aria-label="Main">
      <NuxtLink v-for="item in nav" :key="item.to" :to="item.to" class="nav-item" :class="{ on: isActive(item.to) }">
        <span>{{ item.label }}</span>
        <span v-if="item.count" class="count">{{ item.count }}</span>
      </NuxtLink>
    </nav>

    <div class="projects-label">Projects</div>
    <nav class="projects" aria-label="Projects">
      <template v-for="p in sidebarProjects" :key="p.id">
        <NuxtLink :to="`/projects/${p.id}`" class="project" :class="{ on: projectActive(p.id) }">
          <span class="dot" :style="{ background: colorOf(p.id) }" />
          <span class="grow truncate">{{ p.name }}</span>
          <span v-if="(p.member_count ?? 1) > 1" class="people">{{ p.member_count }} people</span>
        </NuxtLink>
        <NuxtLink v-for="c in childrenOf(p.id).filter((c) => c.status !== 'done')" :key="c.id" :to="`/projects/${c.id}`" class="project sub" :class="{ on: projectActive(c.id) }">
          <span class="dot dot-sm" :style="{ background: colorOf(c.id) }" />
          <span class="grow truncate">{{ c.name }}</span>
        </NuxtLink>
      </template>
    </nav>

    <div class="foot">
      <NuxtLink to="/settings" class="nav-item settings" :class="{ on: route.path === '/settings' }">
        <Icon name="settings" :size="18" /><span>Settings</span>
      </NuxtLink>
      <div class="me">
        <Avatar :name="me?.name" :color="PALETTE[0]" size="md" />
        <span class="grow truncate">{{ me?.name }}</span>
        <button class="signout" type="button" title="Sign out" @click="logout"><Icon name="logout" :size="16" /></button>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  position: sticky; top: 0; height: 100vh; width: var(--sidebar-w); flex: none;
  display: flex; flex-direction: column; padding: 25px 16px 32px;
  background: var(--surface); border-right: 1px solid var(--border); overflow-y: auto;
}
.brand { display: flex; padding-left: 9px; height: 24px; align-items: center; justify-content: space-between; }
.fold { display: grid; place-items: center; width: 30px; height: 30px; margin-right: -4px; border-radius: 7px; color: var(--muted); }
.fold:hover { color: var(--text); background: var(--chip); }
.new {
  margin-top: 25px; height: 44px; padding: 0 14px 0 15px; border-radius: 10px;
  display: flex; align-items: center; justify-content: space-between;
  background: var(--accent); color: #fff; font-size: 15px; font-weight: 600;
}
.new:hover { background: var(--accent-hover); }
.new kbd {
  display: grid; place-items: center; min-width: 21px; height: 19px; padding: 0 5px; border-radius: 4px;
  background: rgba(255, 255, 255, 0.22); font: 500 12px/1 inherit;
}
.nav { margin-top: 25px; display: flex; flex-direction: column; gap: 4px; }
.nav-item {
  height: 44px; padding: 0 12px; border-radius: 8px; display: flex; align-items: center; justify-content: space-between;
  font-size: 14px; color: var(--text-2);
}
.nav-item:hover { background: var(--surface-sunk); }
.nav-item.on { background: var(--accent-soft); color: var(--accent-text); font-weight: 500; }
.count { font-size: 12px; color: var(--muted); }
.nav-item.on .count { color: var(--accent-text); }
.projects-label {
  margin-top: 23px; padding-left: 13px; font-size: 12px; line-height: 16px; font-weight: 500;
  letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted);
}
.projects { margin-top: 4px; display: flex; flex-direction: column; gap: 2px; }
.project { height: 40px; padding: 0 12px; border-radius: 8px; display: flex; align-items: center; gap: 12px; font-size: 14px; color: var(--text-2); }
.project:hover { background: var(--surface-sunk); }
.project.on { background: var(--chip); color: var(--text); }
.people { font-size: 12px; color: var(--muted); flex: none; }
.project.sub { height: 40px; padding-left: 32px; gap: 11px; font-size: 13px; }
.foot { margin-top: auto; padding-top: 16px; }
.settings { justify-content: flex-start; gap: 8px; height: 40px; }
.me { margin-top: 8px; padding: 8px 12px 0; border-top: 1px solid var(--border); display: flex; align-items: center; gap: 11px; font-size: 14px; font-weight: 500; color: var(--text); }
.signout { color: var(--faint); opacity: 0; transition: opacity 0.15s; padding: 4px; }
.me:hover .signout, .signout:focus-visible { opacity: 1; }
</style>
