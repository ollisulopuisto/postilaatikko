// Session-only reader find state. Never stored with mail or preferences.
// `focus` asks the find box to take the cursor when it next appears.
export const messageFind = $state({ open: false, query: '', focus: false })

/** One rendered mail body and how many matches it holds. */
export interface FindBody { key: object; element: HTMLElement; count: number }

let bodies = $state.raw<FindBody[]>([])
let current = $state(0)

/** Mail bodies in reading order. A body in a hidden tab does not count. */
function visibleBodies(): FindBody[] {
  return bodies.filter(body => body.element.isConnected && body.element.getClientRects().length > 0)
    .sort((a, b) => a.element.compareDocumentPosition(b.element) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1)
}

export function openMessageFind(): void {
  messageFind.open = true
  messageFind.focus = true
}

export function setFindQuery(query: string): void {
  messageFind.query = query
  current = 0
}

export function reportFindMatches(key: object, element: HTMLElement, count: number): void {
  bodies = [...bodies.filter(body => body.key !== key), { key, element, count }]
}

export function forgetFindBody(key: object): void {
  if (bodies.some(body => body.key === key)) bodies = bodies.filter(body => body.key !== key)
}

export function findTotal(): number {
  return visibleBodies().reduce((sum, body) => sum + body.count, 0)
}

/** The current match counted over the whole thread, from 1; 0 with no match. */
export function findPosition(): number {
  const total = findTotal()
  return total ? Math.min(current, total - 1) + 1 : 0
}

/** Which match in this body is the current one, or -1. */
export function findIndexIn(key: object): number {
  let index = findPosition() - 1
  if (index < 0) return -1
  for (const body of visibleBodies()) {
    if (body.key === key) return index < body.count ? index : -1
    index -= body.count
    if (index < 0) return -1
  }
  return -1
}

/** Move to the next (1) or previous (-1) match, round the ends. */
export function stepFind(step: 1 | -1): void {
  const total = findTotal()
  if (total) current = (findPosition() - 1 + step + total) % total
}
