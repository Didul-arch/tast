// Small Markdown helpers for previews. Full rendering happens on the server (sanitized HTML).

export type Props = [string, string | string[]][]

/** Splits YAML frontmatter (flat keys; values, [a, b] lists or "- item" lists) from the body. */
export function parseFrontmatter(src: string): { props: Props; content: string } {
  const text = src.replace(/\r\n/g, '\n')
  if (!text.startsWith('---\n')) return { props: [], content: text }
  const end = text.indexOf('\n---', 4)
  if (end < 0) return { props: [], content: text }
  const props: Props = []
  for (const line of text.slice(4, end).split('\n')) {
    const item = line.match(/^\s+-\s+(.*)$/)
    if (item && props.length) {
      const last = props[props.length - 1]!
      last[1] = [...(Array.isArray(last[1]) ? last[1] : last[1] ? [last[1]] : []), unquote(item[1]!)]
      continue
    }
    const kv = line.match(/^([\w-]+):\s*(.*)$/)
    if (!kv) continue
    const v = kv[2]!.trim()
    props.push([kv[1]!, v.startsWith('[') && v.endsWith(']') ? v.slice(1, -1).split(',').map((x) => unquote(x.trim())).filter(Boolean) : unquote(v)])
  }
  return { props, content: text.slice(text.indexOf('\n', end + 1) + 1) }
}
const unquote = (s: string) => s.replace(/^['"]|['"]$/g, '')

export function tagsOf(props: Props): string[] {
  const t = props.find(([k]) => k === 'tags')?.[1]
  return (Array.isArray(t) ? t : t ? t.split(/[\s,]+/) : []).filter(Boolean).map((x) => x.replace(/^#/, ''))
}

/** "2 of 6 checked" counts. */
export function checkboxStats(content: string): { done: number; total: number } {
  const all = content.match(/^\s*[-*+] \[[ xX]\]/gm) ?? []
  const done = all.filter((l) => /\[[xX]\]/.test(l)).length
  return { done, total: all.length }
}

export type Segment = { text: string; link?: string }

/** First paragraph as plain text, with [[wikilinks]] kept as link segments. */
export function excerpt(content: string): Segment[] {
  const para = content
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .find((p) => p && !/^(#|>|[-*+] |\d+\. |```|\|)/.test(p))
  if (!para) return []
  const plain = para.replace(/\n/g, ' ').replace(/[*_`~]/g, '').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
  const out: Segment[] = []
  let last = 0
  for (const m of plain.matchAll(/\[\[([^\]|#]+)(?:#[^\]|]*)?(?:\|([^\]]+))?\]\]/g)) {
    if (m.index! > last) out.push({ text: plain.slice(last, m.index) })
    out.push({ text: m[2] ?? m[1]!, link: m[1]! })
    last = m.index! + m[0].length
  }
  if (last < plain.length) out.push({ text: plain.slice(last) })
  return out
}
