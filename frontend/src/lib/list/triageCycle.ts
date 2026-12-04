// ⌘D cycles the triage views (#448): Kaikki → Lukemattomat → Vaatii minua.
// Later stays outside the cycle; ⌘D from it starts over at Kaikki.
export type TriageView = 'all' | 'unread' | 'needsMe' | 'readLater' | 'replyLater'

const cycle: TriageView[] = ['all', 'unread', 'needsMe']

export function nextTriageView(current: TriageView): TriageView {
  const index = cycle.indexOf(current)
  return index < 0 ? 'all' : cycle[(index + 1) % cycle.length]
}
