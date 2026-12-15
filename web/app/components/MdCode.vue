<script setup lang="ts">
import { EditorSelection, EditorState, type Range } from '@codemirror/state'
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate, WidgetType, keymap, placeholder as cmPlaceholder } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { HighlightStyle, syntaxHighlighting, syntaxTree } from '@codemirror/language'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import { tags as t } from '@lezer/highlight'

// A Markdown editor in the style of Obsidian's live preview: text shows formatted as you type, and
// the markup (#, **, `, - [ ]) hides except on the lines being edited. Images show inline.
// onImages, when given, takes pasted or dropped image files and returns the Markdown to insert.
const text = defineModel<string>({ required: true })
const props = defineProps<{ placeholder?: string; onImages?: (files: File[]) => Promise<string[]> }>()

const host = ref<HTMLElement>()
let view: EditorView | undefined

class Img extends WidgetType {
  constructor(readonly src: string, readonly alt: string) { super() }
  override eq(o: Img) { return o.src === this.src }
  toDOM() { const i = document.createElement('img'); i.src = this.src; i.alt = this.alt; i.className = 'cm-img'; return i }
}
class Box extends WidgetType {
  constructor(readonly on: boolean, readonly at: number) { super() }
  override eq(o: Box) { return o.on === this.on && o.at === this.at }
  toDOM(v: EditorView) {
    const b = document.createElement('input')
    b.type = 'checkbox'; b.checked = this.on; b.className = 'cm-box'
    b.onmousedown = (e) => { e.preventDefault(); v.dispatch({ changes: { from: this.at + 1, to: this.at + 2, insert: this.on ? ' ' : 'x' } }) }
    return b
  }
  override ignoreEvent() { return false }
}
class Bullet extends WidgetType {
  override eq() { return true }
  toDOM() { const s = document.createElement('span'); s.className = 'cm-bullet'; s.textContent = '•'; return s }
}
const hide = Decoration.replace({})
const quoteLine = Decoration.line({ class: 'cm-quote' })
const headLine = Decoration.line({ class: 'cm-hl' })
const listLine = Decoration.line({ class: 'cm-li' })
const inlineCode = Decoration.mark({ class: 'cm-ic' })
class Count extends WidgetType {
  constructor(readonly text: string) { super() }
  override eq(o: Count) { return o.text === this.text }
  toDOM() { const s = document.createElement('span'); s.className = 'cm-count'; s.textContent = this.text; return s }
}

function decorate(v: EditorView): DecorationSet {
  const s = v.state
  const active = new Set<number>()
  // Markup shows only where the cursor is, and only while the editor has focus.
  if (v.hasFocus) for (const r of s.selection.ranges) {
    for (let l = s.doc.lineAt(r.from).number; l <= s.doc.lineAt(r.to).number; l++) active.add(l)
  }
  const out: Range<Decoration>[] = []
  for (const { from, to } of v.visibleRanges) {
    syntaxTree(s).iterate({ from, to, enter: (n) => {
      // Block looks hold on every line, edited or not: quote bars, heading space, code boxes, the
      // checklist card (with its "n of m" on the heading just above).
      const first = s.doc.lineAt(n.from).number, last = s.doc.lineAt(n.to).number
      if (n.name === 'Blockquote') for (let l = first; l <= last; l++) out.push(quoteLine.range(s.doc.line(l).from))
      if (/^ATXHeading[1-3]$/.test(n.name) && first > 1) out.push(headLine.range(s.doc.line(first).from))
      if (n.name === 'FencedCode') {
        for (let l = first; l <= last; l++) out.push(Decoration.line({ class: `cm-cb${l === first ? ' cm-cb-top' : ''}${l === last ? ' cm-cb-bot' : ''}` }).range(s.doc.line(l).from))
      }
      if (n.name === 'InlineCode') out.push(inlineCode.range(n.from, n.to))
      if (n.name === 'ListItem' && !n.node.getChild('Task')) out.push(listLine.range(s.doc.line(first).from))
      if (n.name === 'BulletList') {
        const items = n.node.getChildren('ListItem')
        if (items.length && items.every((i) => i.getChild('Task'))) {
          for (let l = first; l <= last; l++) out.push(Decoration.line({ class: `cm-tk${l === first ? ' cm-tk-top' : ''}${l === last ? ' cm-tk-bot' : ''}` }).range(s.doc.line(l).from))
          const done = items.filter((i) => /^\[[xX]\]/.test(s.sliceDoc(i.getChild('Task')!.from, i.getChild('Task')!.from + 3))).length
          let h = first - 1
          while (h > 0 && !s.doc.line(h).text.trim()) h--
          if (h > 0 && /^#{1,6} /.test(s.doc.line(h).text)) out.push(Decoration.widget({ widget: new Count(`${done} of ${items.length}`), side: 1 }).range(s.doc.line(h).to))
        }
      }
      if (active.has(s.doc.lineAt(n.from).number)) return
      switch (n.name) {
        case 'HeaderMark': {
          // "## " hides with the space after it.
          const end = s.sliceDoc(n.to, n.to + 1) === ' ' ? n.to + 1 : n.to
          if (n.node.parent?.name.startsWith('ATXHeading')) out.push(hide.range(n.from, end))
          break
        }
        case 'EmphasisMark': case 'StrikethroughMark':
          out.push(hide.range(n.from, n.to)); break
        case 'LinkMark': case 'URL':
          // Only a real [text](url) link shows as its text; [!note] and [[links]] stay as typed.
          if (n.node.parent?.name === 'Link' && n.node.parent.getChild('URL')) out.push(hide.range(n.from, n.to))
          break
        case 'QuoteMark': {
          const end = s.sliceDoc(n.to, n.to + 1) === ' ' ? n.to + 1 : n.to
          out.push(hide.range(n.from, end))
          break
        }
        case 'CodeMark': case 'CodeInfo':
          // Inline `ticks` hide; a fenced block's ``` lines empty out and pad its box.
          if (n.node.parent?.name === 'InlineCode' || n.node.parent?.name === 'FencedCode') out.push(hide.range(n.from, n.to))
          break
        case 'TaskMarker':
          out.push(Decoration.replace({ widget: new Box(s.sliceDoc(n.from + 1, n.from + 2).toLowerCase() === 'x', n.from) }).range(n.from, n.to))
          break
        case 'ListMark': {
          const item = n.node.parent
          const isTask = item?.getChild('Task')
          const bullet = /^[-*+]$/.test(s.sliceDoc(n.from, n.to))
          if (isTask) out.push(hide.range(n.from, Math.min(n.to + 1, s.doc.length)))
          else if (bullet) out.push(Decoration.replace({ widget: new Bullet() }).range(n.from, n.to))
          break
        }
        case 'Image': {
          const src = s.sliceDoc(n.from, n.to).match(/^!\[([^\]]*)\]\(([^)\s]+)/)
          if (src && /^(\/|https:)/.test(src[2]!)) out.push(Decoration.replace({ widget: new Img(src[2]!, src[1]!) }).range(n.from, n.to))
          return false
        }
      }
    } })
  }
  return Decoration.set(out, true)
}
const livePreview = ViewPlugin.fromClass(class {
  decorations: DecorationSet
  constructor(v: EditorView) { this.decorations = decorate(v) }
  update(u: ViewUpdate) { if (u.docChanged || u.selectionSet || u.viewportChanged || u.focusChanged) this.decorations = decorate(u.view) }
}, { decorations: (p) => p.decorations })

const look = HighlightStyle.define([
  { tag: t.heading1, fontSize: '1.45em', fontWeight: '700', letterSpacing: '-0.01em' },
  { tag: t.heading2, fontSize: '1.2em', fontWeight: '700', letterSpacing: '-0.005em' },
  { tag: t.heading3, fontSize: '1.06em', fontWeight: '700' },
  { tag: [t.heading4, t.heading5, t.heading6], fontWeight: '600' },
  { tag: t.strong, fontWeight: '700' },
  { tag: t.emphasis, fontStyle: 'italic' },
  { tag: t.strikethrough, textDecoration: 'line-through', color: 'var(--muted)' },
  { tag: t.link, color: 'var(--link)' },
  { tag: t.url, color: 'var(--muted)' },
  { tag: t.monospace, fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', fontSize: '0.88em' },
  { tag: t.quote, color: 'var(--text-2)', fontStyle: 'italic' },
  { tag: [t.processingInstruction, t.meta, t.contentSeparator], color: 'var(--faint)' },
])
// Ctrl/Cmd+B and +I wrap the selection, like Obsidian.
const wrap = (m: string) => (v: EditorView) => {
  v.dispatch(v.state.changeByRange((r) => ({
    changes: [{ from: r.from, insert: m }, { from: r.to, insert: m }],
    range: EditorSelection.range(r.from + m.length, r.to + m.length),
  })))
  return true
}

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    state: EditorState.create({
      doc: text.value,
      extensions: [
        history(),
        markdown({ base: markdownLanguage }),
        syntaxHighlighting(look),
        livePreview,
        EditorView.lineWrapping,
        cmPlaceholder(props.placeholder ?? ''),
        keymap.of([{ key: 'Mod-b', run: wrap('**') }, { key: 'Mod-i', run: wrap('*') }, indentWithTab, ...defaultKeymap, ...historyKeymap]),
        EditorView.updateListener.of((u) => { if (u.docChanged) text.value = u.state.doc.toString() }),
        EditorView.domEventHandlers({
          paste: (e, v) => images(e.clipboardData?.files, v, e),
          drop: (e, v) => images(e.dataTransfer?.files, v, e, v.posAtCoords({ x: e.clientX, y: e.clientY }) ?? undefined),
        }),
      ],
    }),
  })
})
onBeforeUnmount(() => view?.destroy())
// Outside changes (a reset after Cancel, a reload) replace the document.
watch(text, (v) => { if (view && v !== view.state.doc.toString()) view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } }) })

function images(list: FileList | undefined, v: EditorView, e: Event, at?: number) {
  const files = Array.from(list ?? []).filter((f) => f.type.startsWith('image/'))
  if (!files.length || !props.onImages) return false
  e.preventDefault()
  props.onImages(files).then((md) => {
    const pos = at ?? v.state.selection.main.head
    const line = v.state.doc.lineAt(pos)
    const insert = `${line.length && pos === line.to ? '\n' : ''}${md.join('\n')}\n`
    v.dispatch({ changes: { from: pos, insert }, selection: { anchor: pos + insert.length } })
  })
  return true
}
/** Puts Markdown in at the cursor, on its own line (for an "Add image" button). */
function insert(md: string) {
  if (!view) { text.value += `\n${md}\n`; return }
  const pos = view.state.selection.main.head
  const line = view.state.doc.lineAt(pos)
  const s = `${line.length ? '\n' : ''}${md}\n`
  view.dispatch({ changes: { from: line.to, insert: s }, selection: { anchor: line.to + s.length } })
  view.focus()
}
defineExpose({ insert, focus: () => view?.focus() })
</script>

<template>
  <div ref="host" class="mdcode" />
</template>

<style scoped>
.mdcode { border: 1px solid var(--border); border-radius: 10px; background: var(--surface); min-height: 220px; display: flex; }
.mdcode:focus-within { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
.mdcode :deep(.cm-editor) { flex: 1; min-width: 0; font-size: 15px; line-height: 1.65; color: var(--text); }
.mdcode :deep(.cm-editor.cm-focused) { outline: none; }
.mdcode :deep(.cm-scroller) { font-family: inherit; line-height: inherit; }
.mdcode :deep(.cm-content) { padding: 14px 16px; caret-color: var(--text); }
.mdcode :deep(.cm-line) { padding: 0; }
.mdcode :deep(.cm-placeholder) { color: var(--faint); }
.mdcode :deep(.cm-selectionBackground), .mdcode :deep(.cm-focused .cm-selectionBackground) { background: var(--accent-soft) !important; }
.mdcode :deep(.cm-img) { display: block; max-width: 100%; max-height: 420px; margin: 6px 0; border-radius: 8px; border: 1px solid var(--border); }
.mdcode :deep(.cm-box) { width: 15px; height: 15px; margin: 0 8px 0 0; vertical-align: -2px; accent-color: var(--accent); cursor: pointer; }
.mdcode :deep(.cm-quote) { border-left: 3px solid var(--accent-soft-border); padding-left: 12px !important; background: var(--surface-sunk); }
.mdcode :deep(.cm-li) { padding-left: 1.5em !important; text-indent: -1em; }
.mdcode :deep(.cm-li) + :deep(.cm-li) { margin-top: 0.25em; }
.mdcode :deep(.cm-hl) { padding-top: 0.55em !important; }
.mdcode :deep(.cm-ic) { padding: 1px 6px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-sunk); }
.mdcode :deep(.cm-cb) { background: var(--surface-sunk); border-left: 1px solid var(--border); border-right: 1px solid var(--border); padding: 0 22px !important; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.88em; }
.mdcode :deep(.cm-cb-top) { border-top: 1px solid var(--border); border-radius: 10px 10px 0 0; margin-top: 8px; }
.mdcode :deep(.cm-cb-bot) { border-bottom: 1px solid var(--border); border-radius: 0 0 10px 10px; margin-bottom: 8px; }
.mdcode :deep(.cm-tk) { background: var(--surface); border: 1px solid var(--border); border-top: 0; padding: 11px 18px !important; }
.mdcode :deep(.cm-tk-top) { border-top: 1px solid var(--border); border-radius: 10px 10px 0 0; margin-top: 6px; }
.mdcode :deep(.cm-tk-bot) { border-radius: 0 0 10px 10px; }
.mdcode :deep(.cm-tk-top.cm-tk-bot) { border-radius: 10px; }
.mdcode :deep(.cm-tk .cm-box) { width: 18px; height: 18px; margin-right: 14px; vertical-align: -3px; }
.mdcode :deep(.cm-count) { float: right; font-size: 14px; font-weight: 400; color: var(--muted); margin-top: 0.35em; }
.mdcode :deep(.cm-bullet) { display: inline-block; width: 1em; text-indent: 0; color: var(--text); }
</style>
