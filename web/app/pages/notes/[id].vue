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
const noteProject = useState<string>('note-project', () => '')
watchEffect(() => { noteProject.value = note.value?.project_id ?? '' })
const parentName = computed(() => pathOf(note.value?.project_id))
const parentLink = computed(() => `/projects/${note.value?.project_id}`)

/** Turns the server's sanitized HTML into the design: callouts, resolved [[links]], task list items. */
const html = computed(() => {
  if (!note.value?.body_html) return ''
  const doc = new DOMParser().parseFromString(`<div>${note.value.body_html}</div>`, 'text/html')
  const root = doc.body.firstElementChild!
  // A leading "# Title" that repeats the note title is shown once, as the page heading.
  const first = root.firstElementChild
  if (first?.tagName === 'H1' && first.textContent?.trim() === note.value.title.trim()) first.remove()

  for (const bq of Array.from(root.querySelectorAll('blockquote'))) {
    const p = bq.querySelector('p')
    const m = p?.firstChild?.textContent?.match(/^\s*\[!(\w+)\][+-]?\s*([^\n]*)/)
    if (!p || !m) continue
    const callout = doc.createElement('div')
    callout.className = `callout callout-${m[1]!.toLowerCase()}`
    const head = doc.createElement('div')
    head.className = 'callout-title'
    head.innerHTML = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>'
    head.append(m[2]!.trim() || m[1]!.charAt(0).toUpperCase() + m[1]!.slice(1))
    // Drop the "[!type] Title" line from the first paragraph; the rest is the body.
    const firstText = p.firstChild!
    const rest = firstText.textContent!.replace(/^\s*\[![^\]]+\][+-]?[^\n]*\n?/, '')
    firstText.textContent = rest
    if (!p.textContent?.trim()) p.remove()
    callout.append(head, ...Array.from(bq.childNodes))
    bq.replaceWith(callout)
  }

  const byTitle = new Map(siblings.value.map((n) => [n.title.toLowerCase(), n.id]))
  for (const a of Array.from(root.querySelectorAll<HTMLAnchorElement>('a[href^="/search?q="]'))) {
    const target = decodeURIComponent(a.getAttribute('href')!.slice('/search?q='.length)).replace(/\+/g, ' ')
    const hit = byTitle.get(target.toLowerCase())
    if (hit) { a.setAttribute('href', `/notes/${hit}`); a.className = 'wl' } else a.className = 'wl missing'
  }
  for (const box of Array.from(root.querySelectorAll('li > input[type="checkbox"]'))) {
    const li = box.parentElement!
    li.classList.add('task')
    if ((box as HTMLInputElement).hasAttribute('checked')) li.classList.add('checked')
    li.parentElement!.classList.add('tasks')
  }
  return root.innerHTML
})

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
      <textarea v-model="draftBody" class="textarea" aria-label="Markdown" spellcheck="true" />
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

<style>
/* Rendered Markdown (unscoped: the HTML comes from v-html). */
.prose { margin-top: 18px; font-size: 15px; line-height: 25px; color: var(--text); }
.prose > * + * { margin-top: 16px; }
.prose h1, .prose h2, .prose h3 { font-weight: 600; color: var(--text); }
.prose h1 { font-size: 22px; line-height: 30px; }
.prose h2 { font-size: 19px; line-height: 26px; margin-top: 26px; }
.prose h3 { font-size: 17px; line-height: 24px; margin-top: 22px; }
.prose a { color: var(--link); }
.prose a:hover { text-decoration: underline; }
.prose a.wl.missing { color: var(--muted); text-decoration: underline dashed; text-underline-offset: 4px; text-decoration-thickness: 1px; }
.prose ul, .prose ol { padding-left: 22px; }
.prose ul.tasks { list-style: none; padding-left: 0; }
.prose li + li { margin-top: 6px; }
.prose li.task { display: flex; align-items: center; gap: 11px; min-height: 31px; }
.prose ul.tasks li + li { margin-top: 6px; }
.prose li.task input {
  appearance: none; width: 18px; height: 18px; margin: 0; border-radius: 3px; flex: none;
  border: 1.5px solid #52525b; background: var(--surface); display: grid; place-content: center;
}
:root[data-theme='dark'] .prose li.task input { border-color: #71717a; background: #27272a; }
.prose li.task input:checked { background: var(--accent); border-color: var(--accent); }
.prose li.task input:checked::after { content: ''; width: 10px; height: 6px; border: 2px solid #fff; border-top: 0; border-right: 0; transform: translateY(-1px) rotate(-45deg); }
.prose li.task.checked { color: var(--muted); text-decoration: line-through; }
.prose code { font-family: ui-monospace, Menlo, monospace; font-size: 0.9em; background: var(--chip); padding: 1px 5px; border-radius: 4px; }
.prose pre { background: var(--chip); padding: 14px; border-radius: 8px; overflow-x: auto; }
.prose pre code { background: none; padding: 0; }
.prose blockquote { margin: 0; padding-left: 14px; border-left: 3px solid var(--border); color: var(--muted); }
.prose table { border-collapse: collapse; width: 100%; font-size: 14px; }
.prose th, .prose td { border: 1px solid var(--border); padding: 6px 10px; text-align: left; }
.prose img { max-width: 100%; }
.prose .callout { background: var(--callout-bg); border-radius: 8px; padding: 13px 15px 13px; font-size: 15px; line-height: 24px; color: var(--text); }
.prose .callout > * + * { margin-top: 4px; }
.prose .callout-title { display: flex; align-items: center; gap: 8px; font-weight: 600; color: var(--callout-text); }
.prose .callout p { margin: 0; }
@media (max-width: 767px) {
  .prose { font-size: 16px; }
}
</style>
