<script setup lang="ts">
import { EditorSelection, EditorState, type Range, StateEffect, StateField } from '@codemirror/state'
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate, WidgetType, keymap, placeholder as cmPlaceholder } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { HighlightStyle, syntaxHighlighting, syntaxTree } from '@codemirror/language'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import { languages } from '@codemirror/language-data'
import { tags as t } from '@lezer/highlight'

// A Markdown editor in the style of Obsidian's live preview: text shows formatted as you type, and
// the markup (#, **, `, - [ ]) hides except on the lines being edited. Images show inline, tables
// show as tables, callouts as boxes, code blocks with colours.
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
class Label extends WidgetType {
  constructor(readonly text: string) { super() }
  override eq(o: Label) { return o.text === this.text }
  toDOM() { const s = document.createElement('span'); s.className = 'cm-callout-label'; s.textContent = this.text; return s }
}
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
      if (n.name === 'Blockquote') {
        // > [!note] Title: a callout box, its first line the title; plain quotes keep a bar.
        const head = s.doc.line(first).text.match(/^>\s*\[!(\w+)\][+-]?\s*(.*)$/)
        for (let l = first; l <= last; l++) {
          out.push(Decoration.line({ class: head ? `cm-callout cm-callout-${head[1]!.toLowerCase()}${l === first ? ' cm-callout-top' : ''}${l === last ? ' cm-callout-bot' : ''}` : 'cm-quote' }).range(s.doc.line(l).from))
        }
        if (head && !active.has(first)) {
          const line = s.doc.line(first)
          const at = line.from + line.text.indexOf('[!')
          const end = at + line.text.slice(line.text.indexOf('[!')).search(/\]/) + 1
          const named = head[2]!.trim()
          out.push(Decoration.replace({ widget: new Label(named ? '' : head[1]!.charAt(0).toUpperCase() + head[1]!.slice(1)) }).range(at, Math.min(line.to, end + (named ? 1 : 0))))
        }
      }
      if (n.name === 'HorizontalRule') {
        out.push(Decoration.line({ class: 'cm-hr' }).range(s.doc.line(first).from))
        if (!active.has(first)) out.push(hide.range(n.from, n.to))
      }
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
// ---- Tables: a whole table becomes one rendered block while the cursor is outside it. ----
// Block widgets that span lines must come from a StateField, not a view plugin.
const focusEffect = StateEffect.define<boolean>()
const focused = StateField.define<boolean>({
  create: () => false,
  update: (v, tr) => tr.effects.reduce((f, e) => (e.is(focusEffect) ? e.value : f), v),
})
const esc = (x: string) => x.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
/** Inline Markdown in a table cell: `code`, **bold**, *italic*, ~~strike~~, [text](https://…). Escaped first. */
function inlineHtml(src: string): string {
  const codes: string[] = []
  let h = esc(src).replace(/`([^`]+)`/g, (_, c) => `\u0000${codes.push(c) - 1}\u0000`)
  h = h.replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>').replace(/(^|[^*])\*(?!\s)(.+?)\*/g, '$1<em>$2</em>')
    .replace(/~~(.+?)~~/g, '<s>$1</s>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)\s]+|\/[^)\s]*)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>')
  return h.replace(/\u0000(\d+)\u0000/g, (_, i) => `<code>${codes[Number(i)]}</code>`)
}
const cells = (line: string) => line.trim().replace(/^\|/, '').replace(/\|$/, '').split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, '|'))
class Table extends WidgetType {
  constructor(readonly src: string, readonly from: number) { super() }
  override eq(o: Table) { return o.src === this.src && o.from === this.from }
  toDOM(v: EditorView) {
    const lines = this.src.split('\n').filter((l) => l.trim())
    const align = cells(lines[1] ?? '').map((c) => (/^:-+:$/.test(c) ? 'center' : /-+:$/.test(c) ? 'right' : 'left'))
    const row = (l: string, tag: string) => `<tr>${cells(l).map((c, i) => `<${tag} style="text-align:${align[i] ?? 'left'}">${inlineHtml(c)}</${tag}>`).join('')}</tr>`
    const wrap = document.createElement('div')
    wrap.className = 'cm-table'
    wrap.innerHTML = `<table><thead>${row(lines[0]!, 'th')}</thead><tbody>${lines.slice(2).map((l) => row(l, 'td')).join('')}</tbody></table>`
    // Clicking a table (not a link in it) opens its Markdown for editing.
    wrap.onmousedown = (e) => {
      if ((e.target as HTMLElement).closest('a')) return
      e.preventDefault()
      v.dispatch({ selection: { anchor: this.from } })
      v.focus()
    }
    return wrap
  }
  override ignoreEvent() { return true }
}
const tables = StateField.define<DecorationSet>({
  create: (s) => tableDecos(s),
  update: (d, tr) => (tr.docChanged || tr.selection || tr.effects.some((e) => e.is(focusEffect)) || syntaxTree(tr.state) !== syntaxTree(tr.startState) ? tableDecos(tr.state) : d),
  provide: (f) => EditorView.decorations.from(f),
})
function tableDecos(s: EditorState): DecorationSet {
  const out: Range<Decoration>[] = []
  const editing = s.field(focused, false)
  syntaxTree(s).iterate({ enter: (n) => {
    if (n.name !== 'Table') return
    const from = s.doc.lineAt(n.from).from, to = s.doc.lineAt(n.to).to
    const inside = editing && s.selection.ranges.some((r) => r.to >= from && r.from <= to)
    if (!inside) out.push(Decoration.replace({ widget: new Table(s.sliceDoc(from, to), from), block: true }).range(from, to))
    return false
  } })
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
  // Inside fenced code (languages from @codemirror/language-data, loaded when used).
  { tag: [t.keyword, t.operatorKeyword, t.modifier], color: 'var(--code-keyword)' },
  { tag: [t.string, t.special(t.string), t.regexp], color: 'var(--code-string)' },
  { tag: [t.number, t.bool, t.null, t.atom], color: 'var(--code-number)' },
  { tag: [t.comment, t.lineComment, t.blockComment], color: 'var(--muted)', fontStyle: 'italic' },
  { tag: [t.propertyName, t.attributeName], color: 'var(--code-prop)' },
  { tag: [t.function(t.variableName), t.typeName, t.className, t.tagName], color: 'var(--code-func)' },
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
        markdown({ base: markdownLanguage, codeLanguages: languages }),
        focused,
        tables,
        EditorView.focusChangeEffect.of((_, f) => focusEffect.of(f)),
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
.mdcode :deep(.cm-table) { margin: 6px 0; overflow-x: auto; cursor: text; }
.mdcode :deep(.cm-table table) { border-collapse: separate; border-spacing: 0; width: 100%; font-size: 0.92em; line-height: 1.55; border: 1px solid var(--border); border-radius: 10px; overflow: hidden; }
.mdcode :deep(.cm-table th) { background: var(--surface-sunk); font-weight: 600; color: var(--text); white-space: nowrap; }
.mdcode :deep(.cm-table th), .mdcode :deep(.cm-table td) { padding: 9px 14px; vertical-align: top; border-bottom: 1px solid var(--divider); }
.mdcode :deep(.cm-table th + th), .mdcode :deep(.cm-table td + td) { border-left: 1px solid var(--divider); }
.mdcode :deep(.cm-table tbody tr:last-child td) { border-bottom: 0; }
.mdcode :deep(.cm-table code) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.9em; padding: 1px 5px; border: 1px solid var(--border); border-radius: 5px; background: var(--surface-sunk); }
.mdcode :deep(.cm-table a) { color: var(--link); }
.mdcode :deep(.cm-hr) { position: relative; }
.mdcode :deep(.cm-hr)::after { content: ''; position: absolute; left: 0; right: 0; top: 50%; border-top: 1px solid var(--border); }
.mdcode :deep(.cm-callout) { background: var(--callout-bg); padding: 0 16px !important; font-style: normal; }
.mdcode :deep(.cm-callout-top) { border-radius: 10px 10px 0 0; padding-top: 10px !important; font-weight: 600; color: var(--callout-text); }
.mdcode :deep(.cm-callout-bot) { border-radius: 0 0 10px 10px; padding-bottom: 10px !important; }
.mdcode :deep(.cm-callout-top.cm-callout-bot) { border-radius: 10px; }
.mdcode :deep(.cm-callout-warning), .mdcode :deep(.cm-callout-caution), .mdcode :deep(.cm-callout-danger) { background: var(--warn-bg); }
.mdcode :deep(.cm-callout-warning.cm-callout-top), .mdcode :deep(.cm-callout-caution.cm-callout-top), .mdcode :deep(.cm-callout-danger.cm-callout-top) { color: var(--warn-text); }
.mdcode :deep(.cm-callout .tok-emphasis), .mdcode :deep(.cm-callout span) { font-style: normal; }
.mdcode :deep(.cm-li) { padding-left: 1.5em !important; text-indent: -1em; }
.mdcode :deep(.cm-li) + :deep(.cm-li) { margin-top: 0.25em; }
.mdcode :deep(.cm-hl) { padding-top: 0.55em !important; }
.mdcode :deep(.cm-ic) { padding: 1px 6px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-sunk); }
.mdcode :deep(.cm-cb) { background: var(--surface-sunk); border-left: 1px solid var(--border); border-right: 1px solid var(--border); padding: 0 22px !important; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 0.88em; }
.mdcode :deep(.cm-cb-top) { border-top: 1px solid var(--border); border-radius: 10px 10px 0 0; margin-top: 8px; }
/* The ``` lines are empty off the cursor: keep them as thin padding, not a full line each. */
.mdcode :deep(.cm-cb-top:not(.cm-cb-bot)), .mdcode :deep(.cm-cb-bot:not(.cm-cb-top)) { line-height: 1.1; }
.mdcode :deep(.cm-cb-bot) { border-bottom: 1px solid var(--border); border-radius: 0 0 10px 10px; margin-bottom: 8px; }
.mdcode :deep(.cm-tk) { background: var(--surface); border: 1px solid var(--border); border-top: 0; padding: 11px 18px !important; }
.mdcode :deep(.cm-tk-top) { border-top: 1px solid var(--border); border-radius: 10px 10px 0 0; margin-top: 6px; }
.mdcode :deep(.cm-tk-bot) { border-radius: 0 0 10px 10px; }
.mdcode :deep(.cm-tk-top.cm-tk-bot) { border-radius: 10px; }
.mdcode :deep(.cm-tk .cm-box) { width: 18px; height: 18px; margin-right: 14px; vertical-align: -3px; }
.mdcode :deep(.cm-count) { float: right; font-size: 14px; font-weight: 400; color: var(--muted); margin-top: 0.35em; }
.mdcode :deep(.cm-bullet) { display: inline-block; width: 1em; text-indent: 0; color: var(--text); }
</style>
