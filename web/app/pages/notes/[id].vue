<script setup lang="ts">
import type { Member, Note } from '~/utils/types'

const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.id as string)
const { me } = useSession()
const { pathOf, rootOf } = useWorkspace()
const { get } = useMembers()

const { data: note, refresh, error } = await useAsyncData(`note-${id.value}`, () => api<Note>(`/api/notes/${id.value}`))
const { data: siblings } = await useAsyncData(`note-siblings-${id.value}`, async () =>
  api<Note[]>(`/api/projects/${note.value!.project_id}/notes`),
{ default: () => [] as Note[] })
const members = ref<Member[]>([])
watch(note, async (n) => { members.value = n?.project_id ? await get(rootOf(n.project_id) ?? n.project_id) : [] }, { immediate: true })

const mode = ref<'preview' | 'edit'>('preview')
const parsed = computed(() => parseFrontmatter(note.value?.body ?? ''))
const author = computed(() => members.value.find((m) => m.user_id === note.value?.author_id))
const byline = computed(() => {
  if (!note.value) return ''
  const who = note.value.author_id === me.value?.id ? 'you' : (author.value?.name ?? 'someone')
  return `Written by ${who}, edited ${ago(note.value.updated_at)}`
})
useHead(() => ({ title: note.value?.title }))
const noteProject = useState<string>('note-project', () => '')
watchEffect(() => { noteProject.value = note.value?.project_id ?? '' })
const parentName = computed(() => pathOf(note.value?.project_id))
const parentLink = computed(() => `/projects/${note.value?.project_id}`)

const html = computed(() => (note.value ? obsidianHtml(note.value.body_html ?? '', siblings.value, note.value.title) : ''))

// In-app links inside the rendered note navigate without a page reload.
function onProseClick(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest('a')
  const href = a?.getAttribute('href')
  if (href?.startsWith('/')) { e.preventDefault(); router.push(href) }
}

const draftTitle = ref('')
const draftBody = ref('')
const saving = ref(false)
watch(mode, (m) => { if (m === 'edit' && note.value) { draftTitle.value = note.value.title; draftBody.value = note.value.body } })
async function save() {
  saving.value = true
  try {
    await api(`/api/notes/${id.value}`, { method: 'PATCH', body: { title: draftTitle.value, body: draftBody.value } })
    await refresh()
    mode.value = 'preview'
  } finally { saving.value = false }
}
async function addImages(files: File[]) {
  const out: string[] = []
  for (const f of files) { const d = await uploadFile(note.value!.project_id, f); out.push(`![${d.name.replace(/[[\]]/g, '')}](/api/files/${d.id})`) }
  return out
}
async function remove() {
  const back = parentLink.value
  await api(`/api/notes/${id.value}`, { method: 'DELETE' })
  await navigateTo(back)
}
</script>

<template>
  <div v-if="error" class="card empty">This note doesn't exist, or it's in a project you're not part of.</div>
  <div v-else-if="note" class="notepage">
    <div class="mtop mobile-only">
      <NuxtLink :to="parentLink" class="back"><Icon name="chevronLeft" :size="20" />{{ parentName }}</NuxtLink>
      <button class="btn btn-soft medit" type="button" @click="mode = mode === 'edit' ? 'preview' : 'edit'">{{ mode === 'edit' ? 'Preview' : 'Edit' }}</button>
    </div>

    <nav class="crumbs desktop-only"><NuxtLink :to="parentLink">{{ parentName }}</NuxtLink> / Notes</nav>
    <div class="row byline desktop-only">
      <Avatar :name="author?.name ?? me?.name" :color="personColor(note.author_id, members, me?.id)" />
      <span class="grow">{{ byline }}</span>
      <div class="segmented">
        <button type="button" :class="{ on: mode === 'preview' }" @click="mode = 'preview'">Preview</button>
        <button type="button" :class="{ on: mode === 'edit' }" @click="mode = 'edit'">Edit</button>
      </div>
    </div>

    <article v-if="mode === 'preview'" class="card paper">
      <div v-if="parsed.props.length" class="props">
        <p class="props-head">Properties</p>
        <div v-for="[k, v] in parsed.props" :key="k" class="prop">
          <span class="pk">{{ k }}</span>
          <span v-if="k === 'tags'" class="pv chips"><span v-for="t in tagsOf(parsed.props)" :key="t" class="chip tag">#{{ t }}</span></span>
          <span v-else-if="k === 'date' && typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v)" class="pv">{{ longDate(v) }}</span>
          <span v-else class="pv">{{ Array.isArray(v) ? v.join(', ') : v }}</span>
        </div>
      </div>
      <h1 class="ntitle">{{ note.title }}</h1>
      <!-- eslint-disable-next-line vue/no-v-html : sanitized on the server (bluemonday) -->
      <div class="prose" @click="onProseClick" v-html="html" />
    </article>

    <form v-else class="editor" @submit.prevent="save">
      <input v-model="draftTitle" class="input" aria-label="Title" required>
      <MdCode v-model="draftBody" class="nbody" :on-images="addImages" />
      <p class="hint">Markdown, as in Obsidian: [[links]], &gt; [!note] callouts, - [ ] checkboxes, and --- properties --- at the top.</p>
      <div class="row actions">
        <button class="btn-text" type="button" @click="remove">Delete note</button>
        <span class="grow" />
        <button class="btn" type="button" @click="mode = 'preview'">Cancel</button>
        <button class="btn btn-primary" type="submit" :disabled="saving">Save</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.notepage { max-width: 940px; }
.crumbs { margin-bottom: 12px; }
.byline { gap: 11px; font-size: 14px; color: var(--muted); }
.byline .segmented { margin-left: auto; }
.byline .segmented button { height: 37px; padding: 0 17px; }
.paper, .editor { margin-top: 20px; max-width: 760px; }
.paper { padding: 33px 33px 40px; }
.props { border: 1px solid var(--border); background: var(--surface-sunk); border-radius: 8px; padding: 13px 14px 12px; margin-bottom: 26px; }
.props-head { font-size: 13px; font-weight: 600; color: var(--text-2); margin-bottom: 7px; }
.prop { display: flex; align-items: center; min-height: 28px; font-size: 14px; }
.pk { width: 113px; flex: none; color: var(--muted); }
.pv { color: var(--text); }
.pv.chips { gap: 8px; }
.pv .chip.tag { height: 24px; font-size: 13px; font-weight: 600; }
.ntitle { font-size: 26px; line-height: 32px; font-weight: 700; color: var(--text); letter-spacing: -0.01em; }
.editor { display: flex; flex-direction: column; gap: 12px; }
.hint { font-size: 13px; color: var(--muted); }
.nbody { min-height: 420px; }
.actions { gap: 8px; }
.mtop { display: flex; justify-content: space-between; align-items: center; margin: -6px -2px 16px; }
.back { display: inline-flex; align-items: center; gap: 4px; font-size: 16px; font-weight: 500; color: var(--text); }
.medit { height: 40px; padding: 0 16px; font-size: 15px; border-radius: 10px; }
@media (max-width: 767px) {
  .mtop { display: flex !important; }
  .paper { margin-top: 0; padding: 0; border: 0; background: none; }
  .props { margin-bottom: 18px; }
}
</style>
