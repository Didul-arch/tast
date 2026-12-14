<script setup lang="ts">
import type { InviteInfo, Project } from '~/utils/types'
definePageMeta({ layout: 'bare', public: true })

const route = useRoute()
const token = route.params.token as string
const { me } = useSession()
const { data: info, error } = await useAsyncData(`invite-${token}`, () => api<InviteInfo>(`/api/invites/${token}`))
const joinError = ref('')

async function join() {
  try {
    const p = await api<Project>(`/api/invites/${token}/accept`, { method: 'POST' })
    await navigateTo(`/projects/${p.id}`)
  } catch (e) { joinError.value = (e as Error).message }
}
</script>

<template>
  <Logo class="top" />
  <div class="card auth">
    <template v-if="info">
      <Avatar :name="info.owner_name" :color="PALETTE[0]" size="xl" class="who" />
      <h1 class="at">{{ info.owner_name }} invited you to {{ info.project_name }}</h1>
      <template v-if="me">
        <p class="ad">You're signed in as {{ me.name }}. You'll see this project's tasks and notes, and nothing else.</p>
        <button class="btn btn-primary btn-lg join" type="button" @click="join">Join {{ info.project_name }}</button>
        <p v-if="joinError" class="err">{{ joinError }}</p>
      </template>
      <template v-else>
        <p class="ad">Sign in to join. You'll see this project's tasks and notes, and nothing else.</p>
        <SignInCard :next="`/join/${token}`" />
      </template>
    </template>
    <template v-else-if="error">
      <h1 class="at">This invite link doesn't work</h1>
      <p class="ad">The owner may have reset it. Ask them for a new one.</p>
    </template>
  </div>
</template>

<style scoped>
.top { transform: scale(1.15); }
.auth { width: 420px; max-width: 100%; margin-top: 39px; padding: 31px 28px 32px; border-radius: 16px; text-align: center; }
.auth :deep(form) { text-align: left; }
.who { width: 48px; height: 48px; margin-bottom: 23px; }
.at { font-size: 22px; line-height: 29px; font-weight: 700; }
.ad { margin-top: 8px; font-size: 15px; line-height: 21px; color: var(--muted); }
.join { width: 100%; height: 48px; margin-top: 28px; }
.err { margin-top: 10px; font-size: 13px; color: var(--warn-text); }
</style>
