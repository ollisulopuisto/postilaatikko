// Reads ahead what is likely to be opened next, so opening draws at once.
// Nothing here changes the list; a failure only means the mail is read later.
// @ts-ignore - wailsjs bindings
import { GetConversation, GetReplyContent, PrefetchMessageBodies } from '../../../../wailsjs/go/app/App'
import { warmReplyPlans } from '../viewer/replyPlans'
import { getThreadSnapshot, loadThread } from '../viewer/threadSnapshotCache'

const HOVER_DELAY_MS = 80
const MAX_BODIES_PER_ROW = 10

export interface PrefetchView {
  accountId: string | null
  folderId: string | null
  searching: boolean
}

export class RowPrefetch {
  readonly #asked = new Set<string>()
  readonly #view: () => PrefetchView
  #hoverTimer: ReturnType<typeof setTimeout> | null = null

  constructor(view: () => PrefetchView) {
    this.#view = view
  }

  /** Has the texts of a conversation downloaded, each message once. */
  bodies(row: any) {
    if (!row) return
    const view = this.#view()
    const accountId = row.accountId || view.accountId
    const folderId = row.folderId || view.folderId
    if (!accountId || !folderId || accountId === 'virtual') return
    const ids: string[] = (row.messageIds || row.messages?.map((m: any) => m.id) || []).filter((id: string) => id && !this.#asked.has(id))
    if (!ids.length) return
    for (const id of ids) this.#asked.add(id)
    void PrefetchMessageBodies(accountId, folderId, ids.slice(0, MAX_BODIES_PER_ROW)).catch(() => {})
  }

  /** The pointer rests on a row: only the last row pointed at is read. */
  hover(row: any) {
    if (this.#hoverTimer) clearTimeout(this.#hoverTimer)
    this.#hoverTimer = setTimeout(() => {
      this.#hoverTimer = null
      this.bodies(row)
      this.#thread(row)
    }, HOVER_DELAY_MS)
  }

  /** A row that is about to be opened. */
  ahead(row: any) {
    this.bodies(row)
    this.#thread(row)
  }

  // Reads the thread from the helper's own store, and how its text is split.
  // Only what is already downloaded: no new texts.
  #thread(row: any) {
    const view = this.#view()
    const accountId = row?.accountId || view.accountId, folderId = row?.folderId || view.folderId
    if (!row?.threadId || !folderId || view.searching || getThreadSnapshot(accountId, folderId, row.threadId)) return
    void loadThread(accountId, folderId, row.threadId, () => GetConversation(row.threadId, folderId))
      .then(thread => warmReplyPlans(thread?.messages, (account, id) => GetReplyContent(account, id, '', false))).catch(() => {})
  }
}
