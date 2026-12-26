// Where the user was in each folder: how far they had loaded and scrolled and
// which row was active, with the first rows so the folder draws at once on
// return. For the life of the app session only; it outlives the component, and
// nothing of it is stored.
import type { message } from '../../../../wailsjs/go/models'

const MAX_FOLDERS = 8
const MAX_ROWS = 50

export interface FolderVisit {
  loadedCount: number
  scrollTop: number
  selectedThreadId: string | null
  focusedRowIdentity: string | null
  /** The first rows only. */
  conversations: message.Conversation[]
  totalCount: number
  filter: string
}

const visits = new Map<string, FolderVisit>()

/** `key` is "accountId:folderId", or "unified:inbox" for a shared folder. */
export function rememberFolder(key: string, visit: Omit<FolderVisit, 'loadedCount'>) {
  visits.set(key, { ...visit, loadedCount: visit.conversations.length, conversations: visit.conversations.slice(0, MAX_ROWS) })
  while (visits.size > MAX_FOLDERS) {
    const oldest = visits.keys().next().value
    if (oldest === undefined) break
    visits.delete(oldest)
  }
}

/** The last visit, if it was with the same filter. Recalling keeps it longest. */
export function recallFolder(key: string, filter: string): FolderVisit | undefined {
  const visit = visits.get(key)
  if (visit?.filter !== filter) return undefined
  visits.delete(key)
  visits.set(key, visit)
  return visit
}
