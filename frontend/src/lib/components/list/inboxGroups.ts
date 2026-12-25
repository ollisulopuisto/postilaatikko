// How the folder list is divided under headings: by day, or by sender into
// cards. Pure: which rows go where, in what order, and what each heading says.
import { dayGroupFor } from './dayGroup'
import { inboxCategoryOf, type CategorizedRow } from './inboxCategory'
import { getInboxCardGrouping, isInboxCardAccountVisible, type InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'

export interface GroupableRow extends CategorizedRow {
  accountId?: string
  unreadCount?: number
  latestDate?: Date | string
}

export interface InboxDisplayGroup<T extends GroupableRow = GroupableRow> {
  id: string
  label: string
  icon: string
  category: string
  recipient?: string
  conversations: T[]
}

export interface GroupingContext<T extends GroupableRow> {
  mode: InboxDisplayMode
  /** The folder's own account, for rows that do not name theirs. */
  accountId: string | null
  language: string
  text: (key: string) => string
  /** The row as it was when the order was last settled: it decides the place. */
  settledRow: (row: T) => T
  /** The address the mail came to, for cards that are split by account. */
  recipientOf: (row: T) => string
}

const CARD_ORDER = ['people', 'notifications', 'news', 'read']
const CARDS = {
  people: { label: 'inbox.people', icon: 'lucide:user' },
  notifications: { label: 'inbox.notifications', icon: 'lucide:bell' },
  news: { label: 'inbox.news', icon: 'lucide:newspaper' },
  read: { label: 'inbox.read', icon: 'lucide:eye' },
}

function cardOf(row: GroupableRow): keyof typeof CARDS {
  if ((row.unreadCount || 0) === 0) return 'read'
  const category = inboxCategoryOf(row)
  // Commercial mail is a type of notification in this compact inbox,
  // so the view intentionally has no separate commercial card.
  return category === 'commercial' ? 'notifications' : category
}

export function groupInboxRows<T extends GroupableRow>(rows: readonly T[], context: GroupingContext<T>): InboxDisplayGroup<T>[] {
  const { mode, accountId, language, text, settledRow, recipientOf } = context
  const groups = new Map<string, InboxDisplayGroup<T>>()
  const add = (group: Omit<InboxDisplayGroup<T>, 'conversations'>, row: T) => {
    const existing = groups.get(group.id)
    if (existing) existing.conversations.push(row)
    else groups.set(group.id, { ...group, conversations: [row] })
  }

  for (const row of rows) {
    // Grouping uses the settled snapshot. Indicators update live, but reading
    // cannot move a row to another card.
    const basis = settledRow(row)
    if (mode !== 'categories') {
      const day = dayGroupFor(basis.latestDate, language, { today: text('inbox.today'), yesterday: text('inbox.yesterday') })
      add({ id: day.id, label: day.label, icon: 'lucide:calendar', category: 'chronological' }, row)
      continue
    }
    const card = cardOf(basis)
    const owner = row.accountId || accountId || ''
    if (owner && !isInboxCardAccountVisible(card, owner)) continue
    const recipient = getInboxCardGrouping(card) === 'per-account' ? recipientOf(row) : undefined
    add({ id: recipient ? `${card}:${recipient.toLowerCase()}` : card, label: text(CARDS[card].label), icon: CARDS[card].icon, category: card, recipient }, row)
  }

  if (mode !== 'categories') return [...groups.values()]
  return [...groups.values()].sort((a, b) => CARD_ORDER.indexOf(a.category) - CARD_ORDER.indexOf(b.category))
}

/** Unread rows in a group; "+" while more rows can still load into it. */
export function groupUnreadLabel(group: { conversations: readonly GroupableRow[] }, moreToLoad: boolean): string {
  const unread = group.conversations.filter(row => (row.unreadCount || 0) > 0).length
  if (unread === 0) return ''
  return moreToLoad ? `${unread}+` : String(unread)
}
