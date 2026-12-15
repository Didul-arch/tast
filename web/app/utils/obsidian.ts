import type { ID } from '~/utils/types'

/**
 * Turns the server's sanitized Markdown HTML into Obsidian's look: > [!note] callouts, [[links]]
 * resolved to notes of the project (dashed when missing), and task-list checkboxes.
 */
export function obsidianHtml(html: string, notes: { id: ID; title: string }[], title?: string): string {
  if (!html) return ''
  const doc = new DOMParser().parseFromString(`<div>${html}</div>`, 'text/html')
  const root = doc.body.firstElementChild!
  // A leading "# Title" that repeats the page's title is shown once, as the page heading.
  const first = root.firstElementChild
  if (title && first?.tagName === 'H1' && first.textContent?.trim() === title.trim()) first.remove()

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

  const byTitle = new Map(notes.map((n) => [n.title.toLowerCase(), n.id]))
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
}
