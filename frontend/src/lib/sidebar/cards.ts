export interface NavigationEntry {
  id: string
  kind: 'inboxes' | 'system' | 'folder' | 'virtual'
  name: string
  accountId?: string
  folderId?: string
  path?: string
  folderType?: string
  totalCount?: number
  unreadCount?: number
  count?: number
}
export interface NavigationCard { id: string; name: string; hidden: boolean; collapsed: boolean; entries: string[] }
export interface QuickBadge { text?: string; color?: string }
export interface NavigationCards { version: 1; cards: NavigationCard[]; quick: string[]; showApps: boolean; badges: Record<string, QuickBadge> }
// A fixed palette keeps saved colours safe to put in a style attribute and
// readable with white text in both themes.
export const BADGE_COLORS = ['#b91c1c', '#c2410c', '#a16207', '#15803d', '#0f766e', '#0369a1', '#1d4ed8', '#6d28d9', '#a21caf', '#be185d', '#475569', '#57534e']
const segmenter = typeof Intl !== 'undefined' && 'Segmenter' in Intl ? new Intl.Segmenter(undefined, { granularity: 'grapheme' }) : null
/** Keeps the first two visible characters (an emoji counts as one), upper-cased. */
export function badgeText(raw: string): string {
  const value = raw.trim().replace(/\s+/g, '')
  const parts = segmenter ? Array.from(segmenter.segment(value), s => s.segment) : Array.from(value)
  return parts.slice(0, 2).join('').toLocaleUpperCase()
}
function cleanBadge(raw: unknown): QuickBadge | null {
  if (!raw || typeof raw !== 'object') return null
  const value = raw as Record<string, unknown>, badge: QuickBadge = {}
  const text = typeof value.text === 'string' ? badgeText(value.text) : ''
  if (text) badge.text = text
  if (typeof value.color === 'string' && BADGE_COLORS.includes(value.color)) badge.color = value.color
  return badge.text || badge.color ? badge : null
}
export function setQuickBadge(state: NavigationCards, id: string, badge: QuickBadge): NavigationCards {
  const badges = { ...state.badges }
  const clean = cleanBadge(badge)
  if (clean) badges[id] = clean; else delete badges[id]
  return { ...state, badges }
}
const defaults = [ ['virtual', 'Virtual folders'], ['primary', 'Mail'], ['secondary', 'More'], ['pinned', 'Pinned folders'], ['favorites', 'Starred folders'] ]
export function normalizeCards(raw: string, entries: NavigationEntry[]): NavigationCards {
  let saved: Partial<NavigationCards> = {}
  try { saved = JSON.parse(raw) || {} } catch { /* First use or stale preference. */ }
  const valid = new Set(entries.map(e => e.id)), used = new Set<string>(), cardIds = new Set<string>()
  const cards: NavigationCard[] = []
  for (const value of Array.isArray(saved.cards) ? saved.cards : []) {
    if (!value || typeof value.id !== 'string' || cardIds.has(value.id)) continue
    cardIds.add(value.id)
    const ids = (Array.isArray(value.entries) ? value.entries : []).filter(id => {
      if (!valid.has(id) || used.has(id)) return false
      used.add(id); return true
    })
    cards.push({ id: value.id, name: typeof value.name === 'string' ? value.name.slice(0, 100) : value.id, hidden: value.hidden === true, collapsed: value.collapsed === true, entries: ids })
  }
  for (const [id, name] of defaults) if (!cardIds.has(id)) cards.push({ id, name, hidden: false, collapsed: false, entries: [] })
  for (const entry of entries) if (!used.has(entry.id)) {
    const group = entry.kind === 'virtual' || entry.kind === 'inboxes' ? 'virtual' : entry.kind === 'folder' ? 'pinned' : ['archive', 'spam', 'snoozed'].includes(entry.folderType || '') ? 'secondary' : 'primary'
    cards.find(c => c.id === group)!.entries.push(entry.id)
  }
  // A missing quick list means the layout predates favorites: seed the rail
  // with the primary destinations. An explicitly saved (even empty) list is
  // respected so a user who removed every favorite keeps the rail empty.
  const fallback = ['triage', 'inboxes', 'starred', 'drafts', 'sent']
    .filter(id => valid.has(id))
    .concat(entries.filter(e => e.kind === 'folder').map(e => e.id))
  const quick = [...new Set(Array.isArray(saved.quick) ? saved.quick.filter(id => valid.has(id)) : fallback)].slice(0, 10)
  const badges: Record<string, QuickBadge> = {}
  const rawBadges = saved.badges && typeof saved.badges === 'object' ? saved.badges as Record<string, unknown> : {}
  for (const [id, raw] of Object.entries(rawBadges)) {
    const badge = valid.has(id) ? cleanBadge(raw) : null
    if (badge) badges[id] = badge
  }
  return { version: 1, cards, quick, showApps: saved.showApps === true, badges }
}
export function moveEntry(state: NavigationCards, id: string, cardId: string, index: number): NavigationCards {
  if (!state.cards.some(c => c.id === cardId) || !state.cards.some(c => c.entries.includes(id))) return state
  const cards = state.cards.map(c => ({ ...c, entries: c.entries.filter(e => e !== id) }))
  const target = cards.find(c => c.id === cardId)!
  target.entries.splice(Math.max(0, Math.min(index, target.entries.length)), 0, id)
  return { ...state, cards }
}
export function moveCard(state: NavigationCards, id: string, delta: number): NavigationCards {
  const from = state.cards.findIndex(c => c.id === id), to = from + delta
  if (from < 0 || to < 0 || to >= state.cards.length) return state
  const cards = [...state.cards]; const [card] = cards.splice(from, 1); cards.splice(to, 0, card)
  return { ...state, cards }
}
export function quickEntries(state: NavigationCards, entries: NavigationEntry[]): NavigationEntry[] {
  const byId = new Map(entries.map(entry => [entry.id, entry]))
  // The explicit favorite order is shared by the rail and Cmd/Ctrl+1…0.
  return state.quick.flatMap(id => byId.has(id) ? [byId.get(id)!] : []).slice(0, 10)
}
export function moveQuickEntry(state: NavigationCards, id: string, targetId: string, after: boolean): NavigationCards {
  const quick = [...state.quick]
  const from = quick.indexOf(id)
  if (from < 0 || !quick.includes(targetId) || id === targetId) return state
  quick.splice(from, 1)
  const target = quick.indexOf(targetId)
  quick.splice(target + (after ? 1 : 0), 0, id)
  return { ...state, quick }
}
export function shortcutIndex(event: {code?: string; key: string; metaKey?: boolean; ctrlKey?: boolean; shiftKey?: boolean; altKey?: boolean}, mac: boolean): number {
  if (!(mac ? event.metaKey : event.ctrlKey) || event.shiftKey || event.altKey) return -1
  const digit = /^Digit[0-9]$/.test(event.code || '') ? event.code!.slice(-1) : event.key
  // ⌘1–⌘9 open favourites 1–9 (#448); ⌘0 does nothing, ⌘§ toggles the folder tree.
  return /^[1-9]$/.test(digit) ? Number(digit) - 1 : -1
}

// A folder favourite whose folder no longer exists (for example after the
// helper's database was rebuilt). Only decided once the accounts and that
// account's folder catalog have loaded, so a slow start never hides one.
export function isMissingFolderEntry(entry: NavigationEntry, catalogs: Record<string, { id: string }[] | undefined>, accountIds: string[]): boolean {
  if (entry.kind !== 'folder' || !entry.accountId || !entry.folderId || accountIds.length === 0) return false
  if (!accountIds.includes(entry.accountId)) return true
  const catalog = catalogs[entry.accountId]
  return !!catalog && !catalog.some(item => item.id === entry.folderId)
}
// Puts an entry on the rail (the quick list) unless it is already there or
// the rail is full; used so a newly saved virtual folder is reachable at once.
export function addQuickEntry(state: NavigationCards, id: string): NavigationCards {
  if (state.quick.includes(id) || state.quick.length >= 10) return state
  return { ...state, quick: [...state.quick, id] }
}
/** Where an entry sits: its card, its star and its badge. Kept while a deleted
 * entry can still be undone, because any other change saves the layout without it. */
export interface EntryPlace { card: string; index: number; quick: number; badge?: QuickBadge }
export function entryPlace(state: NavigationCards, id: string): EntryPlace {
  const card = state.cards.find(c => c.entries.includes(id))
  return { card: card?.id ?? '', index: card?.entries.indexOf(id) ?? 0, quick: state.quick.indexOf(id), badge: state.badges[id] }
}
/** Puts back what was lost; the same state object means nothing was. */
export function putBackEntry(state: NavigationCards, id: string, place: EntryPlace): NavigationCards {
  let next = state
  const now = entryPlace(state, id)
  if (now.card !== place.card || now.index !== place.index) next = moveEntry(next, id, place.card, place.index)
  if (place.quick >= 0 && now.quick < 0 && next.quick.length < 10) {
    const quick = [...next.quick]
    quick.splice(place.quick, 0, id)
    next = { ...next, quick }
  }
  if (place.badge && !now.badge) next = setQuickBadge(next, id, place.badge)
  return next
}
export function matchVirtualFolders<T extends { name: string }>(folders: T[], query: string): T[] {
  const q = query.trim().toLowerCase()
  return q ? folders.filter(f => f.name.toLowerCase().includes(q)) : folders
}

/** Whether a navigation entry is the view the list shows now (the rail highlights it). */
export function isCurrentEntry(entry: NavigationEntry, current: { accountId: string | null; folderId: string | null }): boolean {
  const { accountId, folderId } = current
  if (!accountId || !folderId) return false
  if (entry.kind === 'inboxes') return accountId === 'unified' && folderId === 'inbox'
  if (entry.kind === 'system') return accountId === 'unified' && folderId === entry.folderType
  if (entry.kind === 'virtual') return accountId === 'virtual' && folderId === entry.folderId
  return accountId === entry.accountId && folderId === entry.folderId
}
