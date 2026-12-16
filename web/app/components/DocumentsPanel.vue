<script setup lang="ts">
import type { FileDoc, ID, Member, Note, Task } from '~/utils/types'

// A project's documents: Markdown notes and uploaded PDFs and images, newest first, with how many
// tasks each is linked to. Pinned ones come first. Drop files on it: .md files become notes, PDFs and
// images are uploaded.
const props = defineProps<{ projectId: ID; notes: Note[]; files: FileDoc[]; tasks: Task[]; members: Member[] }>()
const emit = defineEmits<{ changed: [] }>()
const { me } = useSession()
const { show: showQuickAdd } = useQuickAdd()
const { view } = useDocViewer()
const NuxtLink = resolveComponent('NuxtLink')

const picker = ref<HTMLInputElement>()
const over = ref(false)
const busy = ref(false)
const error = ref('')

const who = (id: ID | null) => (id === me.value?.id ? 'you' : props.members.find((m) => m.user_id === id)?.name.split(' ')[0] ?? 'someone')
const links = (id: ID, key: 'note_ids' | 'file_ids') => props.tasks.filter((t) => t[key].includes(id)).length
const linkText = (n: number) => (n ? `, linked to ${plural(n, 'task')}` : '')
const rows = computed(() => [
  ...props.notes.map((n) => ({ id: n.id, kind: 'MD' as const, name: n.title, at: n.updated_at, to: `/notes/${n.id}`, pinned: n.pinned,
    meta: `Note, ${who(n.author_id)}${linkText(links(n.id, 'note_ids'))}` })),
  ...props.files.map((f) => ({ id: f.id, kind: docKind(f.mime), name: f.name, at: f.created_at, to: `/api/files/${f.id}`, pinned: f.pinned,
    meta: `${fileSize(f.size)}, ${who(f.uploader_id)}${linkText(links(f.id, 'file_ids'))}` })),
].sort((a, b) => Number(b.pinned) - Number(a.pinned) || b.at.localeCompare(a.at)))

async function add(list: FileList | File[] | null | undefined) {
  const files = Array.from(list ?? [])
  if (!files.length) return
  error.value = ''
  busy.value = true
  try {
    for (const f of files) {
      if (f.name.toLowerCase().endsWith('.md')) {
        await api('/api/notes', { method: 'POST', body: { title: f.name.replace(/\.md$/i, ''), body: await f.text(), project_id: props.projectId } })
      } else {
        await uploadFile(props.projectId, f)
      }
    }
    emit('changed')
  } catch (e) { error.value = (e as Error).message } finally { busy.value = false }
}
async function pin(r: { id: ID; kind: string; pinned: boolean }) {
  await api(`/api/${r.kind === 'MD' ? 'notes' : 'files'}/${r.id}/pin`, { method: 'PUT', body: { pinned: !r.pinned } })
  emit('changed')
}
async function removeFile(id: ID, name: string) {
  if (!confirm(`Delete "${name}"? It is unlinked from every task. This can't be undone.`)) return
  await api(`/api/files/${id}`, { method: 'DELETE' })
  emit('changed')
}
</script>

<template>
  <section>
    <div class="row side-head">
      <h2 class="side-label">Documents <span class="n">{{ rows.length }}</span></h2>
      <span class="grow" />
      <button type="button" class="link" @click="showQuickAdd('note')">New note</button>
      <button type="button" class="btn btn-soft up" :disabled="busy" @click="picker?.click()">{{ busy ? 'Uploading…' : 'Upload' }}</button>
      <input ref="picker" type="file" multiple accept=".md,application/pdf,image/png,image/jpeg,image/webp" hidden
        @change="add(($event.target as HTMLInputElement).files); ($event.target as HTMLInputElement).value = ''">
    </div>
    <div class="card docs" :class="{ over }" @dragover.prevent="over = true" @dragleave.self="over = false" @drop.prevent="over = false; add($event.dataTransfer?.files)">
      <!-- Notes open on their page; files in the viewer (the href still works for a new tab). -->
      <component :is="r.kind === 'MD' ? NuxtLink : 'a'" v-for="r in rows" :key="r.id" class="drow"
        :to="r.kind === 'MD' ? r.to : undefined" :href="r.kind === 'MD' ? undefined : r.to"
        @click="r.kind !== 'MD' && !$event.ctrlKey && !$event.metaKey && ($event.preventDefault(), view(rows, r.id))">
        <span class="kind big" :class="r.kind">{{ r.kind }}</span>
        <span class="grow dtext">
          <span class="dname truncate">{{ r.name }}</span>
          <span class="dmeta truncate">{{ r.meta }}</span>
        </span>
        <button type="button" class="pin" :class="{ on: r.pinned }" :aria-pressed="r.pinned" :aria-label="`${r.pinned ? 'Unpin' : 'Pin'} ${r.name}`"
          :title="r.pinned ? 'Unpin' : 'Pin to the top'" @click.prevent.stop="pin(r)">
          <Icon name="pin" :size="14" />
        </button>
        <button v-if="r.kind !== 'MD'" type="button" class="del" :aria-label="`Delete ${r.name}`" @click.prevent.stop="removeFile(r.id, r.name)">
          <Icon name="trash" :size="14" />
        </button>
      </component>
      <p class="drop desktop-only">{{ rows.length ? 'Drop PDFs, images or .md files here' : 'No documents yet. Drop PDFs, images or .md files here.' }}</p>
      <p v-if="!rows.length" class="drop mobile-only">No documents yet. Press Upload to add PDFs or images.</p>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
  </section>
</template>

<style scoped>
.side-head { gap: 6px; margin-bottom: 11px; }
.side-label { font-size: 16px; line-height: 22px; font-weight: 500; color: var(--text-2); }
.side-label .n { color: var(--muted); font-weight: 400; }
.link { font-size: 14px; padding: 4px 6px; }
.up { height: 30px; padding: 0 10px; font-size: 14px; border-radius: 8px; }
.docs { padding: 0; overflow: hidden; border: 1px solid var(--border); transition: border-color 0.15s; }
.docs.over { border-color: var(--accent); background: var(--accent-soft); }
.drow { display: flex; align-items: center; gap: 12px; padding: 10px 12px; border-bottom: 1px solid var(--divider); color: var(--text); }
.drow:hover { background: var(--surface-sunk); }
.kind.big { min-width: 34px; height: 28px; border-radius: 7px; }
.dtext { display: flex; flex-direction: column; min-width: 0; }
.dname { font-size: 14px; line-height: 19px; font-weight: 500; }
.dmeta { font-size: 12px; line-height: 17px; color: var(--muted); }
.del, .pin { color: var(--muted); padding: 5px; border-radius: 6px; opacity: 0; }
.drow:hover .del, .del:focus-visible, .drow:hover .pin, .pin:focus-visible, .pin.on { opacity: 1; }
@media (hover: none) { .del, .pin { opacity: 1; } }
.pin:hover { color: var(--text); background: var(--chip); }
.pin.on { color: var(--accent-text); }
.pin.on :deep(svg) { fill: currentColor; }
.del:hover { color: var(--warn-text); background: var(--chip); }
.drop { padding: 12px; text-align: center; font-size: 13px; color: var(--muted); }
.error { margin-top: 8px; font-size: 13px; color: var(--warn-text); }
</style>
