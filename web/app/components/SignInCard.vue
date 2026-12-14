<script setup lang="ts">
// Shared by /signin and /join/:token. Google goes through the server redirect;
// the email field signs in directly and only exists in dev (APP_ENV=dev).
const props = defineProps<{ next: string }>()
const email = ref('')
const error = ref('')
const dev = useRuntimeConfig().public.appEnv === 'dev'

const googleHref = computed(() => `/auth/google/login?next=${encodeURIComponent(props.next)}`)
async function devLogin() {
  error.value = ''
  try {
    await $fetch('/auth/dev/login', { method: 'POST', body: { email: email.value } })
    useSession().loaded.value = false
    await navigateTo(props.next)
  } catch { error.value = 'That didn\'t work. Check the address.' }
}
</script>

<template>
  <a class="btn btn-dark google" :href="googleHref">Continue with Google</a>
  <template v-if="dev">
    <div class="or"><span>or</span></div>
    <form @submit.prevent="devLogin">
      <label class="elabel" for="email">Email</label>
      <input id="email" v-model="email" class="input" type="email" placeholder="you@example.com" required autocomplete="email">
      <button class="btn elink" type="submit">Sign in (dev only)</button>
      <p v-if="error" class="err">{{ error }}</p>
    </form>
  </template>
</template>

<style scoped>
.google { width: 100%; height: 48px; font-size: 15px; border-radius: 10px; margin-top: 28px; }
.or { display: flex; align-items: center; gap: 12px; margin: 21px 0 22px; font-size: 13px; color: var(--muted); }
.or::before, .or::after { content: ''; flex: 1; height: 1px; background: var(--border); }
.elabel { display: block; font-size: 14px; font-weight: 500; color: var(--text-2); margin-bottom: 9px; }
.input { height: 46px; }
.elink { width: 100%; height: 46px; margin-top: 8px; font-size: 15px; font-weight: 600; border-radius: 10px; }
.err { margin-top: 10px; font-size: 13px; color: var(--warn-text); }
</style>
