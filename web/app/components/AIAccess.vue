<script setup lang="ts">
import type { ApiToken } from '~/utils/types'

// Personal access tokens let an AI assistant use Tast over MCP as you. The token is shown once.
const tokens = ref<ApiToken[]>([])
const name = ref('Claude Code')
const fresh = ref<ApiToken | null>(null)
const error = ref('')
const busy = ref(false)
const copied = ref('')

const url = computed(() => (import.meta.client ? `${location.origin}/mcp` : '/mcp'))
const command = computed(() => fresh.value
  ? `claude mcp add --transport http tast ${url.value} --header "Authorization: Bearer ${fresh.value.token}"`
  : '')

async function load() { tokens.value = await api<ApiToken[]>('/api/tokens') }
onMounted(load)

async function create() {
  error.value = ''
  busy.value = true
  try {
    fresh.value = await api<ApiToken>('/api/tokens', { method: 'POST', body: { name: name.value } })
    await load()
  } catch (e) { error.value = (e as Error).message } finally { busy.value = false }
}
async function revoke(t: ApiToken) {
  if (!confirm(`Revoke "${t.name}"? Anything using it stops working right away.`)) return
  await api(`/api/tokens/${t.id}`, { method: 'DELETE' })
  if (fresh.value?.id === t.id) fresh.value = null
  await load()
}
async function copy(text: string, what: string) {
  await navigator.clipboard.writeText(text)
  copied.value = what
  setTimeout(() => { if (copied.value === what) copied.value = '' }, 1500)
}
const when = (s: string) => shortDate(s.slice(0, 10))
const until = (s: string) => `${when(s)} ${s.slice(0, 4)}`
</script>

<template>
  <section class="card sc">
    <h2 class="st">AI assistants (MCP)</h2>
    <p class="sd">
      Let Claude read and plan your projects: break work into steps, move dates, sum up what is late.
      It acts as you, sees only what you see, and its changes show under your name. It can't delete anything.
    </p>

    <form class="row make" @submit.prevent="create">
      <input v-model="name" class="input grow" maxlength="60" aria-label="Token name" placeholder="What will use it, e.g. Claude Code">
      <button class="btn btn-primary eb" type="submit" :disabled="busy || !name.trim()">Create token</button>
    </form>
    <p v-if="error" class="err">{{ error }}</p>

    <div v-if="fresh" class="fresh">
      <p class="et">Copy it now: it won't be shown again.</p>
      <div class="row codeline">
        <code class="grow">{{ fresh.token }}</code>
        <button type="button" class="btn small" @click="copy(fresh.token!, 'token')">{{ copied === 'token' ? 'Copied' : 'Copy' }}</button>
      </div>
      <p class="ed">For Claude Code, run this in a terminal:</p>
      <div class="row codeline">
        <code class="grow">{{ command }}</code>
        <button type="button" class="btn small" @click="copy(command, 'cmd')">{{ copied === 'cmd' ? 'Copied' : 'Copy' }}</button>
      </div>
      <p class="ed">Other MCP clients: server URL <code>{{ url }}</code> (streamable HTTP), header <code>Authorization: Bearer &lt;token&gt;</code>.</p>
    </div>

    <div v-if="tokens.length" class="exports">
      <div v-for="t in tokens" :key="t.id" class="row ex">
        <div class="grow">
          <p class="et">{{ t.name }}</p>
          <p class="ed">Made {{ when(t.created_at) }}, {{ t.last_used_at ? `last used ${ago(t.last_used_at)}` : 'not used yet' }}, works until {{ until(t.expires_at) }}</p>
        </div>
        <button type="button" class="btn eb" @click="revoke(t)">Revoke</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.sc { margin-top: 20px; padding: 23px 24px 25px; }
.st { font-size: 17px; line-height: 24px; font-weight: 600; color: var(--text); }
.sd { margin-top: 1px; font-size: 14px; line-height: 21px; color: var(--muted); }
.make { margin-top: 17px; gap: 10px; }
.make .input { height: 44px; min-width: 0; }
.eb { height: 44px; padding: 0 16px; font-size: 14px; }
.err { margin-top: 8px; font-size: 13px; color: var(--warn-text); }
.fresh { margin-top: 14px; padding: 14px 16px; border-radius: 10px; background: var(--accent-soft); border: 1px solid var(--accent-soft-border); display: flex; flex-direction: column; gap: 8px; }
.codeline { gap: 8px; align-items: stretch; }
.codeline code { min-width: 0; padding: 8px 10px; border-radius: 8px; background: var(--surface); border: 1px solid var(--border); font-size: 12.5px; line-height: 18px; word-break: break-all; }
.btn.small { height: auto; padding: 0 12px; font-size: 13px; }
.et { font-size: 14px; font-weight: 600; color: var(--text); }
.ed { font-size: 13px; line-height: 18px; color: var(--muted); }
.ed code { font-size: 12px; padding: 1px 5px; border-radius: 4px; background: var(--chip); }
.exports { margin-top: 17px; border: 1px solid var(--border); border-radius: 10px; }
.ex { padding: 13px 16px 12px; gap: 16px; }
.ex + .ex { border-top: 1px solid var(--divider); }
@media (max-width: 767px) {
  .make { flex-wrap: wrap; }
  .make .input { flex-basis: 100%; }
  .codeline { flex-direction: column; }
  .btn.small { height: 34px; }
}
</style>
