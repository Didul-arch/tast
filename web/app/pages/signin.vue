<script setup lang="ts">
definePageMeta({ layout: 'bare', public: true })
const route = useRoute()
const { me } = useSession()
const next = computed(() => {
  const n = route.query.next as string | undefined
  return n?.startsWith('/') && !n.startsWith('//') ? n : '/'
})
if (me.value) await navigateTo(next.value)
</script>

<template>
  <Logo class="top" />
  <div class="card auth">
    <h1 class="at">Sign in to Tracker</h1>
    <p class="ad">Track your projects, alone or with a group.</p>
    <SignInCard :next="next" />
  </div>
</template>

<style scoped>
.top { transform: scale(1.15); }
.auth { width: 420px; max-width: 100%; margin-top: 39px; padding: 31px 28px 32px; border-radius: 16px; text-align: center; }
.auth :deep(form) { text-align: left; }
.at { font-size: 22px; line-height: 29px; font-weight: 700; }
.ad { margin-top: 7px; font-size: 15px; line-height: 21px; color: var(--muted); }
</style>
