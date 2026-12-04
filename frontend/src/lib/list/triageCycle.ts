// ⌘D cycles the triage views (#448): Kaikki → Lukemattomat → Vaatii minua.
// Vaatii minua is the Later queue (read later + reply later), the owner's
// single "needs me" list; any other view starts over at Kaikki.
export type TriageView = 'all' | 'unread' | 'needsMe' | 'readLater' | 'replyLater'

const cycle: TriageView[] = ['all', 'unread', 'readLater']

export function nextTriageView(current: TriageView): TriageView {
  const index = cycle.indexOf(current)
  return index < 0 ? 'all' : cycle[(index + 1) % cycle.length]
}
