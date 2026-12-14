<script setup lang="ts">
import type { Member, ProjectDetail } from '~/utils/types'

const props = defineProps<{ project: ProjectDetail; members: Member[] }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const { me } = useSession()
const isOwner = computed(() => props.project.role === 'owner')

const token = ref('')
const copied = ref(false)
const link = computed(() => (token.value ? `${location.origin}/join/${token.value}` : ''))
const shownLink = computed(() => link.value.replace(/^https?:\/\//, ''))

onMounted(async () => {
  if (isOwner.value) token.value = (await api<{ token: string }>(`/api/projects/${props.project.id}/invite`)).token
})
async function copy() {
  await navigator.clipboard.writeText(link.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}
async function reset() {
  token.value = (await api<{ token: string }>(`/api/projects/${props.project.id}/invite/reset`, { method: 'POST' })).token
  emit('changed')
}
async function remove(m: Member) {
  await api(`/api/projects/${props.project.id}/members/${m.user_id}`, { method: 'DELETE' })
  emit('changed')
}
async function leave() {
  await api(`/api/projects/${props.project.id}/members/${me.value!.id}`, { method: 'DELETE' })
  await navigateTo('/')
}
const subline = (m: Member) => (m.role === 'owner' ? 'Owner' : `Member, joined ${ago(m.joined_at)}`)
</script>

<template>
  <Modal :title="`Share ${project.name}`" @close="emit('close')">
    <div class="row top">
      <div>
        <h2 class="mtitle">Share {{ project.name }}</h2>
        <p class="lead">Anyone with this link can join as a member after signing in. They see this project only.</p>
      </div>
      <button class="x" type="button" aria-label="Close" @click="emit('close')"><Icon name="x" :size="20" /></button>
    </div>

    <template v-if="isOwner">
      <label class="label" for="invite-link">Invite link</label>
      <div class="row linkrow">
        <input id="invite-link" class="input linkbox" :value="shownLink" readonly @focus="($event.target as HTMLInputElement).select()">
        <button class="btn btn-primary copy" type="button" @click="copy">{{ copied ? 'Copied' : 'Copy link' }}</button>
      </div>
      <button class="reset" type="button" @click="reset">Reset link (the old one stops working)</button>
    </template>

    <h3 class="mhead">Members ({{ members.length }})</h3>
    <div class="members">
      <div v-for="m in members" :key="m.user_id" class="member">
        <Avatar :name="m.name" :color="personColor(m.user_id, members, me?.id)" size="lg" />
        <div class="grow">
          <p class="mname">{{ m.name }}<template v-if="m.user_id === me?.id"> (you)</template></p>
          <p class="msub">{{ subline(m) }}</p>
        </div>
        <button v-if="isOwner && m.role !== 'owner'" class="btn rm" type="button" @click="remove(m)">Remove</button>
        <button v-else-if="!isOwner && m.user_id === me?.id" class="btn rm" type="button" @click="leave">Leave</button>
      </div>
    </div>

    <p class="foot">
      <template v-if="isOwner">Only you, the owner, can invite or remove people and delete this project. Members can add, edit and finish tasks and notes.</template>
      <template v-else>Only the owner can invite or remove people. You can add, edit and finish tasks and notes.</template>
    </p>
  </Modal>
</template>

<style scoped>
.top { align-items: flex-start; justify-content: space-between; gap: 16px; }
.mtitle { font-size: 21px; line-height: 28px; font-weight: 700; color: var(--text); }
.lead { margin-top: 3px; font-size: 15px; line-height: 22px; color: var(--muted); max-width: 360px; }
.x { color: var(--text-2); padding: 4px; margin: 6px -4px 0 0; }
.label { display: block; margin-top: 23px; font-size: 14px; font-weight: 600; color: var(--text-2); }
.linkrow { margin-top: 9px; gap: 8px; }
.linkbox { height: 46px; background: var(--chip); border-color: var(--border); font-size: 15px; color: var(--text-2); }
.copy { height: 46px; padding: 0 19px; border-radius: 10px; font-size: 15px; }
.reset { margin-top: 18px; font-size: 14px; color: var(--muted); text-decoration: underline; text-underline-offset: 3px; }
.mhead { margin-top: 31px; padding-bottom: 11px; font-size: 14px; font-weight: 600; color: var(--text-2); border-bottom: 1px solid var(--divider); }
.member { display: flex; align-items: center; gap: 12px; padding: 12px 0 11px; }
.member + .member { border-top: 1px solid var(--divider); }
.mname { font-size: 15px; line-height: 19px; font-weight: 500; color: var(--text); }
.msub { font-size: 13px; line-height: 17px; color: var(--muted); }
.rm { height: 38px; font-weight: 400; }
.foot { margin-top: 19px; font-size: 13px; line-height: 19px; color: var(--muted); }
</style>
