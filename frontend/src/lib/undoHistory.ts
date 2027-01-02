// What the history shows of the operations done to mail: under which day, which
// ones share a row, and why one cannot be undone.

export type HistoryMail = { subject: string; from: string }
export type HistoryEntry = {
  operationId: string
  action: string
  description: string
  createdAt: string
  expiresAt: string
  messageCount: number
  state: string
  undoState: string
  undoAvailable: boolean
  blocked?: string
  destination?: string
  mails?: HistoryMail[] | null
}

export type HistoryStatus = 'undoable' | 'undone' | 'changed' | 'expired' | 'unknown' | 'unavailable'

export function historyStatus(entry: HistoryEntry): HistoryStatus {
  if (entry.undoState === 'undone') return 'undone'
  if (entry.undoState === 'outcome_unknown' || entry.state === 'outcome_unknown') return entry.undoAvailable ? 'undoable' : 'unknown'
  if (entry.undoAvailable) return 'undoable'
  if (entry.blocked === 'changed') return 'changed'
  return entry.undoState === 'expired' ? 'expired' : 'unavailable'
}

/** What was done, as a text of its own and the icon of the same command elsewhere. */
export function historyAction(entry: HistoryEntry): { icon: string; key: string; folder?: string; inbox?: boolean } {
  switch (entry.action.replaceAll('-', '_')) {
    case 'archive':
    case 'archive_read': return { icon: 'lucide:archive', key: 'toast.archived' }
    case 'mark_read': return { icon: 'lucide:mail-open', key: 'toast.markedAsRead' }
    case 'mark_unread': return { icon: 'lucide:mail', key: 'toast.markedAsUnread' }
    case 'star': return { icon: 'lucide:star', key: 'toast.starred' }
    case 'unstar': return { icon: 'lucide:star-off', key: 'toast.starRemoved' }
    case 'trash': return { icon: 'lucide:trash-2', key: 'toast.movedToTrash' }
    case 'move':
    case 'move_to_folder':
      return entry.destination
        ? { icon: 'lucide:folder-input', key: 'toast.movedTo', folder: entry.destination }
        : { icon: 'lucide:folder-input', key: 'toast.moved' }
    case 'move_to_inbox': return { icon: 'lucide:inbox', key: 'toast.movedTo', inbox: true }
    case 'move_to_spam':
    case 'mark_as_spam': return { icon: 'lucide:shield-alert', key: 'toast.markedAsSpam' }
    case 'mark_as_not_spam': return { icon: 'lucide:shield-check', key: 'toast.markedAsNotSpam' }
    case 'reply_later_add': return { icon: 'lucide:clock', key: 'replyLater.added' }
    case 'reply_later_remove': return { icon: 'lucide:clock', key: 'replyLater.removed' }
    case 'read_later_add': return { icon: 'lucide:clock', key: 'readLater.added' }
    case 'read_later_remove': return { icon: 'lucide:clock', key: 'readLater.removed' }
    case 'snooze': return { icon: 'lucide:alarm-clock', key: 'snooze.done' }
    case 'unsnooze': return { icon: 'lucide:alarm-clock', key: 'snooze.restored' }
    default: return { icon: 'lucide:history', key: '' }
  }
}

export type HistoryRow =
  | { kind: 'entry'; id: string; entry: HistoryEntry }
  | { kind: 'run'; id: string; entries: HistoryEntry[] }
export type HistoryDay = { key: string; date: Date; rows: HistoryRow[] }

/** Mail is marked read as it is read, one operation each: that many in a row are one row. */
const RUN_ACTIONS = new Set(['mark_read', 'mark_unread'])
const RUN_MIN = 3

/** The operations by day, newest first as they come. */
export function historyDays(entries: HistoryEntry[]): HistoryDay[] {
  const days: HistoryDay[] = []
  let run: HistoryEntry[] = []
  const endRun = () => {
    if (run.length === 0) return
    const rows = days[days.length - 1].rows
    // The oldest names the run: new ones come on top, and an open run stays open.
    if (run.length >= RUN_MIN) rows.push({ kind: 'run', id: `run:${run[run.length - 1].operationId}`, entries: run })
    else for (const entry of run) rows.push({ kind: 'entry', id: entry.operationId, entry })
    run = []
  }
  for (const entry of entries) {
    const date = new Date(entry.createdAt)
    const key = `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`
    if (days[days.length - 1]?.key !== key) {
      endRun()
      days.push({ key, date, rows: [] })
    }
    if (run.length > 0 && run[0].action !== entry.action) endRun()
    if (RUN_ACTIONS.has(entry.action)) run.push(entry)
    else days[days.length - 1].rows.push({ kind: 'entry', id: entry.operationId, entry })
  }
  endRun()
  return days
}
