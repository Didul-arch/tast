<script setup lang="ts">
import type { FileDoc, ID } from '~/utils/types'

// Markdown edited like Obsidian (live preview) and read like an Obsidian note. Images (button,
// paste or drop) upload to the project and go in as ![name](/api/files/id); `uploaded` lets the
// caller link the file to its task too. notes resolve [[links]] in the reading view.
const text = defineModel<string>({ required: true })
const props = defineProps<{ projectId: ID; notes?: { id: ID; title: string }[]; placeholder?: string }>()
const emit = defineEmits<{ uploaded: [FileDoc] }>()

const mode = ref<'write' | 'preview'>(text.value.trim() ? 'preview' : 'write')
const raw = ref('')
const html = computed(() => obsidianHtml(raw.value, props.notes ?? []))
const editor = ref<{ insert: (md: string) => void; focus: () => void }>()
const picker = ref<HTMLInputElement>()
const busy = ref(false)
const error = ref('')

watch(mode, async (m) => {
  if (m === 'write') { nextTick(() => editor.value?.focus()); return }
  raw.value = text.value.trim() ? (await api<{ html: string }>('/api/markdown', { method: 'POST', body: { text: text.value } })).html : ''
}, { immediate: true })

async function upload(files: File[]) {
  error.value = ''
  busy.value = true
  const out: string[] = []
  try {
    for (const f of files) {
      const doc = await uploadFile(props.projectId, f)
      emit('uploaded', doc)
      out.push(`![${doc.name.replace(/[[\]]/g, '')}](/api/files/${doc.id})`)
    }
  } catch (e) { error.value = (e as Error).message } finally { busy.value = false }
  return out
}
async function pick(list: FileList | null) {
  const files = Array.from(list ?? [])
  if (!files.length) return
  mode.value = 'write'
  const md = await upload(files)
  await nextTick()
  for (const m of md) editor.value?.insert(m)
}
// In-app links in the reading view navigate without a reload.
function onPreviewClick(e: MouseEvent) {
  const href = (e.target as HTMLElement).closest('a')?.getAttribute('href')
  if (href?.startsWith('/') && !href.startsWith('/api/')) { e.preventDefault(); navigateTo(href) }
}
</script>

<template>
  <div class="mde">
    <div class="row mbar">
      <div class="segmented">
        <button type="button" :class="{ on: mode === 'write' }" @click="mode = 'write'">Edit</button>
        <button type="button" :class="{ on: mode === 'preview' }" @click="mode = 'preview'">Read</button>
      </div>
      <span class="grow" />
      <button type="button" class="link" :disabled="busy" @click="picker?.click()">{{ busy ? 'Uploading…' : 'Add image' }}</button>
      <input ref="picker" type="file" accept="image/png,image/jpeg,image/webp" multiple hidden
        @change="pick(($event.target as HTMLInputElement).files); ($event.target as HTMLInputElement).value = ''">
    </div>
    <MdCode v-if="mode === 'write'" ref="editor" v-model="text" :placeholder="placeholder" :on-images="upload" />
    <!-- eslint-disable-next-line vue/no-v-html : sanitized on the server (bluemonday) -->
    <div v-else-if="html" class="prose pv" @click="onPreviewClick" @dblclick="mode = 'write'" v-html="html" />
    <button v-else type="button" class="empty" @click="mode = 'write'">Nothing written yet. Press to write.</button>
    <p v-if="mode === 'write'" class="hint">Markdown, as in Obsidian. Ctrl+B bold, Ctrl+I italic, - [ ] checkboxes, &gt; [!note] callouts. Paste or drop images.</p>
    <p v-if="error" class="err">{{ error }}</p>
  </div>
</template>

<style scoped>
.mde { display: flex; flex-direction: column; gap: 8px; font-weight: 400; }
.mbar { gap: 8px; }
.mbar .segmented { flex: none; }
.segmented button { height: 32px; padding: 0 13px; font-size: 13px; }
.link { font-size: 13px; color: var(--link); padding: 4px 2px; }
.pv { margin-top: 0; min-height: 60px; padding: 4px 2px; }
.pv :deep(img) { border-radius: 8px; border: 1px solid var(--border); }
.empty { text-align: left; padding: 14px; border: 1px dashed var(--border); border-radius: 10px; font-size: 14px; color: var(--muted); }
.hint { font-size: 12px; color: var(--muted); }
.err { font-size: 13px; color: var(--warn-text); }
</style>
