<script setup lang="ts">
import type { FileDoc, ID } from '~/utils/types'

// A task description, edited like an Obsidian note in live preview. Images (paste, drop or the
// button) upload to the project and go in as ![name](/api/files/id); `uploaded` lets the caller
// link the file to its task too. bare: no box around it, for the task's own page.
const text = defineModel<string>({ required: true })
const props = defineProps<{ projectId: ID; placeholder?: string; bare?: boolean }>()
const emit = defineEmits<{ uploaded: [FileDoc] }>()

const editor = ref<{ insert: (md: string) => void }>()
const picker = ref<HTMLInputElement>()
const busy = ref(false)
const error = ref('')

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
async function pick(input: HTMLInputElement) {
  const files = Array.from(input.files ?? [])
  input.value = ''
  for (const m of await upload(files)) editor.value?.insert(m)
}
</script>

<template>
  <div class="mde" :class="{ bare }">
    <MdCode ref="editor" v-model="text" :placeholder="placeholder" :on-images="upload" />
    <div class="row tools">
      <p v-if="error" class="err grow">{{ error }}</p>
      <span v-else class="grow" />
      <button type="button" class="link" :disabled="busy" @click="picker?.click()">{{ busy ? 'Uploading…' : 'Add image' }}</button>
      <input ref="picker" type="file" accept="image/png,image/jpeg,image/webp" multiple hidden @change="pick($event.target as HTMLInputElement)">
    </div>
  </div>
</template>

<style scoped>
.mde { display: flex; flex-direction: column; gap: 4px; font-weight: 400; }
.bare :deep(.mdcode) { border: 0; background: none; box-shadow: none; min-height: 320px; }
.bare :deep(.cm-content) { padding: 4px 0; }
.bare :deep(.cm-editor) { font-size: 16px; }
.tools { gap: 8px; }
.link { font-size: 13px; color: var(--muted); padding: 2px 0; }
.link:hover { color: var(--link); }
.err { font-size: 13px; color: var(--warn-text); }
</style>
