// Find-in-message work on a mail's own document. The first two functions are
// copied into the mail's sandboxed frame as source text, so they stand alone
// and live outside .svelte files: Svelte rewrites === there to a helper the
// frame does not have.

/** Highlight literal matches without parsing mail as HTML or changing links;
 * returns how many. Runs inside the mail's frame too, so it stands alone. */
export function highlightMessageText(root: HTMLElement, query: string): number {
  for (const mark of root.querySelectorAll('mark[data-reader-find]')) mark.replaceWith(...mark.childNodes)
  root.normalize()
  if (!query || query.length > 1000) return 0
  const document = root.ownerDocument
  const walker = document.createTreeWalker(root, 4)
  const nodes: Text[] = []
  let node: Node | null
  while ((node = walker.nextNode())) {
    if (node.parentElement?.closest('script,style,input,textarea,[contenteditable="true"]')) continue
    nodes.push(node as Text)
  }
  const needle = query.toLocaleLowerCase()
  let count = 0
  for (const node of nodes) {
    const text = node.data
    const lower = text.toLocaleLowerCase()
    let start = 0, index = lower.indexOf(needle)
    if (index < 0) continue
    const fragment = document.createDocumentFragment()
    while (index >= 0 && count < 2000) {
      fragment.append(document.createTextNode(text.slice(start, index)))
      const mark = document.createElement('mark')
      mark.dataset.readerFind = ''
      mark.style.cssText = 'background:#ffe084;color:#181818'
      mark.textContent = text.slice(index, index + query.length)
      fragment.append(mark); count++
      start = index + query.length
      index = lower.indexOf(needle, start)
    }
    fragment.append(document.createTextNode(text.slice(start)))
    node.replaceWith(fragment)
    if (count >= 2000) break
  }
  return count
}

/** Mark one match as the current one; returns where it is in its own document.
 * Runs inside the mail's frame too, so it stands alone. */
export function selectMessageMatch(root: HTMLElement, index: number): { top: number; height: number } | null {
  let found: { top: number; height: number } | null = null
  root.querySelectorAll<HTMLElement>('mark[data-reader-find]').forEach((mark, i) => {
    mark.style.background = i === index ? '#ff9f43' : '#ffe084'
    if (i === index) {
      mark.dataset.findCurrent = ''
      const rect = mark.getBoundingClientRect()
      found = { top: rect.top, height: rect.height }
    } else delete mark.dataset.findCurrent
  })
  return found
}

/** Scroll the reader so a match (viewport coordinates) shows below the pinned
 * head and the find box. The mail's frame cannot scroll the reader itself. */
export function revealFindMatch(element: HTMLElement, top: number, height: number): void {
  const pane = element.closest<HTMLElement>('.spark-viewer-scroll')
  if (!pane) return
  const box = pane.getBoundingClientRect()
  const head = pane.querySelector<HTMLElement>('.conversation-thread-head')?.offsetHeight ?? 0
  const upper = box.top + Math.max(head, 56) + 8
  const lower = box.bottom - 24
  if (top >= upper && top + height <= lower) return
  pane.scrollTop += top - (upper + (lower - upper) / 3)
}
