<script setup lang="ts">
import type { Theme } from '~/utils/types'

const { me, setTheme } = useSession()
const { pickable, pathOf, refresh } = useWorkspace()
const themes: { v: Theme; l: string }[] = [{ v: 'system', l: 'System' }, { v: 'light', l: 'Light' }, { v: 'dark', l: 'Dark' }]

const target = ref('new')
const dragging = ref(false)
const status = ref('')
const busy = ref(false)
const picker = ref<HTMLInputElement>()

// Folder drops arrive as directory entries; walk them so every file keeps its vault path.
async function filesFromDrop(e: DragEvent): Promise<{ file: File; path: string }[]> {
  const out: { file: File; path: string }[] = []
  const walk = async (entry: FileSystemEntry, prefix: string): Promise<void> => {
    if (entry.isFile) {
      out.push({ file: await new Promise<File>((r, j) => (entry as FileSystemFileEntry).file(r, j)), path: prefix + entry.name })
    } else if (entry.isDirectory) {
      const reader = (entry as FileSystemDirectoryEntry).createReader()
      for (;;) {
        const batch = await new Promise<FileSystemEntry[]>((r, j) => reader.readEntries(r, j))
        if (!batch.length) break
        for (const c of batch) await walk(c, `${prefix}${entry.name}/`)
      }
    }
  }
  const entries = Array.from(e.dataTransfer?.items ?? []).map((i) => i.webkitGetAsEntry()).filter(Boolean) as FileSystemEntry[]
  for (const en of entries) await walk(en, '')
  return out
}

async function upload(items: { file: File; path: string }[]) {
  const wanted = items.filter((i) => /\.(md|zip)$/i.test(i.file.name))
  if (!wanted.length) { status.value = 'No .md or .zip files in that.'; return }
  const form = new FormData()
  for (const i of wanted) { form.append('file', i.file, i.file.name); form.append('path', i.path) }
  form.append('target', target.value)
  busy.value = true; status.value = 'Importing...'
  try {
    const r = await api<{ notes: number; projects_created: number; skipped: string[] }>('/api/import/vault', { method: 'POST', body: form })
    status.value = `Imported ${plural(r.notes, 'note')}${r.projects_created ? ` into ${plural(r.projects_created, 'new project')}` : ''}.${r.skipped.length ? ` Skipped ${plural(r.skipped.length, 'file')}.` : ''}`
    await refresh()
  } catch (e) { status.value = (e as Error).message } finally { busy.value = false }
}
async function onDrop(e: DragEvent) { dragging.value = false; await upload(await filesFromDrop(e)) }
function onPick(e: Event) {
  const files = Array.from((e.target as HTMLInputElement).files ?? [])
  upload(files.map((f) => ({ file: f, path: f.webkitRelativePath || f.name })))
  ;(e.target as HTMLInputElement).value = ''
}
</script>

<template>
  <div class="main-narrow">
    <h1 class="h1">Settings</h1>
    <p class="subtitle">Choose how Tracker looks, move your notes in or out, and connect AI assistants.</p>

    <section class="card sc row appear">
      <div class="grow">
        <h2 class="st">Appearance</h2>
        <p class="sd">System follows your phone or computer setting.</p>
      </div>
      <div class="segmented">
        <button v-for="t in themes" :key="t.v" type="button" :class="{ on: (me?.theme ?? 'system') === t.v }" @click="setTheme(t.v)">{{ t.l }}</button>
      </div>
    </section>

    <section class="card sc">
      <h2 class="st">Import an Obsidian vault</h2>
      <p class="sd">Each .md file becomes a note. Links, callouts, properties and checkboxes keep working.</p>
      <button type="button" class="drop" :class="{ over: dragging }" :disabled="busy"
        @click="picker?.click()" @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="onDrop">
        <Icon name="upload" :size="26" class="up" />
        <span class="dt">Drop your vault folder or a .zip here</span>
        <span class="ds">or click to choose it</span>
      </button>
      <input ref="picker" type="file" accept=".md,.zip" multiple hidden @change="onPick">
      <div class="row put">
        <label for="target">Put the notes in</label>
        <select id="target" v-model="target" class="select tsel">
          <option value="new">A new project named after the vault</option>
          <option v-for="p in pickable" :key="p.id" :value="p.id">{{ pathOf(p.id) }}</option>
        </select>
      </div>
      <p class="sd small">{{ status || 'Only .md files come in; pictures and other files are skipped. Imported notes stay private until you share their project.' }}</p>
    </section>

    <section class="card sc">
      <h2 class="st">Export</h2>
      <p class="sd">Downloads every project you can see, shared ones included.</p>
      <div class="exports">
        <div class="row ex">
          <div class="grow"><p class="et">Obsidian vault (.zip)</p><p class="ed">One folder per project, one .md file per note. Open the folder in Obsidian as a vault.</p></div>
          <a class="btn btn-primary eb" href="/api/export/vault" download>Download vault</a>
        </div>
        <div class="row ex">
          <div class="grow"><p class="et">Full backup (.json)</p><p class="ed">Projects, tasks and notes in one file.</p></div>
          <a class="btn eb" href="/api/export" download>Download backup</a>
        </div>
      </div>
    </section>

    <AIAccess />
  </div>
</template>

<style scoped>
.sc { margin-top: 21px; padding: 23px 24px 25px; }
.sc + .sc { margin-top: 20px; }
.appear { padding: 23px 24px 25px; gap: 16px; }
.st { font-size: 17px; line-height: 24px; font-weight: 600; color: var(--text); }
.sd { margin-top: 1px; font-size: 14px; line-height: 21px; color: var(--muted); }
.sd.small { margin-top: 18px; font-size: 13px; line-height: 20px; }
.appear .segmented button { height: 36px; padding: 0 18px; }
.drop {
  margin-top: 17px; width: 100%; height: 150px; display: flex; flex-direction: column; align-items: center; justify-content: center;
  border: 1px dashed var(--dashed); border-radius: 10px; background: var(--surface-sunk);
}
.drop.over { border-color: var(--accent); background: var(--accent-soft); }
.up { color: var(--accent); }
.dt { margin-top: 8px; font-size: 15px; font-weight: 600; color: var(--text); }
.ds { margin-top: 5px; font-size: 13px; color: var(--muted); }
.put { margin-top: 14px; gap: 15px; font-size: 14px; font-weight: 500; color: var(--text); }
.tsel { height: 44px; min-width: 281px; font-size: 14px; }
.exports { margin-top: 17px; border: 1px solid var(--border); border-radius: 10px; }
.ex { padding: 15px 16px 14px; gap: 16px; }
.ex + .ex { border-top: 1px solid var(--divider); }
.et { font-size: 14px; font-weight: 600; color: var(--text); }
.ed { font-size: 13px; line-height: 18px; color: var(--muted); }
.eb { height: 44px; padding: 0 16px; font-size: 14px; }
@media (max-width: 767px) {
  .appear { flex-wrap: wrap; }
  .appear > .grow { flex-basis: 100%; }
  .put { flex-wrap: wrap; }
  .tsel { min-width: 0; width: 100%; }
  .ex { flex-wrap: wrap; }
}
</style>
