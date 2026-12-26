// The search a mail server does in a folder. Its answers are slow, and hold
// mail that is not on this computer or that has left the folder meanwhile.
// @ts-ignore - wailsjs bindings
import { FetchServerMessage, GetMessage, IMAPSearchFolder, IMAPSearchUnifiedInbox } from '../../../../wailsjs/go/app/App'
import { loadFailureKind } from '$lib/list/loadFailure'
import { SearchResults } from './searchResults.svelte'
import { serverResultRow } from './searchRows'
import { serverSearchResultIdentity, ServerSearchRequestState, type SearchResultSnapshot } from './serverSearchResults'
import type { OpenView } from './viewScope'

/** The most results that are shown before the user asks for all. */
const LIMIT = 200

export class ServerSearch extends SearchResults {
  readonly #requests = new ServerSearchRequestState()
  // An action on a result chooses the next row itself.
  #rowChosen = false
  #opening = 0
  readonly #withoutRemoved: (rows: any[]) => any[]
  readonly #select: (row: any) => void

  constructor(withoutRemoved: (rows: any[]) => any[], select: (row: any) => void) {
    super()
    this.#withoutRemoved = withoutRemoved
    this.#select = select
  }

  async run(query: string, view: Pick<OpenView, 'accountId' | 'folderId' | 'isUnified'>, all = false) {
    const limit = all ? 0 : LIMIT
    this.busy = true
    this.error = null
    const request = this.#requests.begin(query)
    try {
      const response = view.isUnified
        ? await IMAPSearchUnifiedInbox(query, limit)
        : await IMAPSearchFolder(view.accountId!, view.folderId!, query, limit)
      if (!this.#requests.accepts(request, query)) return
      const received = (response?.results || []).map(serverResultRow)
      const { results, suppressed } = this.#requests.filter(this.#withoutRemoved(received))
      this.rows = results
      this.total = Math.max(results.length, (response?.totalCount ?? received.length) - suppressed)
      if (!this.#rowChosen && results.length > 0) this.#select(this.rows[0])
    } catch (err) {
      if (!this.#requests.accepts(request, query)) return
      console.error('Server search failed:', err)
      this.error = loadFailureKind(err)
    } finally {
      if (this.#requests.accepts(request, query)) this.busy = false
    }
  }

  /** The question is being changed: what was asked is no longer wanted, and the next one follows. */
  supersede() {
    this.#requests.cancel()
  }

  /** Leaves the server alone. What it found is kept. */
  stop() {
    this.supersede()
    this.forgetOpening()
    this.busy = false
    this.#rowChosen = false
  }

  clear() {
    this.stop()
    this.rows = []
    this.total = 0
    this.error = null
  }

  override remove(query: string, messageIds: Iterable<string>, identities: Iterable<string> = []): SearchResultSnapshot<any>[] {
    const ids = [...messageIds], results = [...identities]
    const gone = super.remove(query, ids, results)
    if (gone.length === 0 && results.length === 0) {
      // Mail that is not among the results. A search under way goes on.
      this.#requests.messagesLeft(ids)
      return gone
    }
    this.#requests.invalidate([...results, ...gone.map(item => serverSearchResultIdentity(item.result))])
    this.stop()
    this.#rowChosen = true
    return gone
  }

  protected override restore(removed: readonly SearchResultSnapshot<any>[]) {
    if (removed.length === 0) return
    this.#requests.restore(removed.map(item => serverSearchResultIdentity(item.result)))
    this.busy = false // The request under way is from before the undo; its answer is dropped.
    super.restore(removed)
  }

  /** Another row is opened: a result still being looked up must not replace it. */
  forgetOpening() {
    this.#opening += 1
  }

  /**
   * The conversation a result belongs to, fetched from the server when it is
   * not on this computer. Null when it is not wanted any more or is not the
   * mail that was asked for; a failure throws only while it is wanted.
   */
  async locate(result: any, folderId: string, accountId: string, wanted: () => boolean): Promise<{ id: string; subject?: string } | null> {
    this.forgetOpening()
    const opening = this.#opening
    const current = () => opening === this.#opening && wanted()
    return result._isLocal === false
      ? this.#fetch(result, folderId, accountId, current)
      : this.#lookUp(result, accountId, current)
  }

  async #lookUp(result: any, accountId: string, current: () => boolean) {
    let message
    try {
      message = await GetMessage(result.messageIds?.[0] || '')
    } catch (err) {
      if (current()) throw err
      return null
    }
    if (!current() || !this.rows.includes(result) || message?.accountId !== accountId || !message.id) return null
    const id = message.threadId || message.id
    this.rows = this.rows.map(row => row === result ? { ...row, _canonicalConversationId: id, _queueCanonical: true } : row)
    return { id, subject: result.subject }
  }

  async #fetch(result: any, folderId: string, accountId: string, current: () => boolean) {
    const identity = serverSearchResultIdentity(result)
    let message
    try {
      message = await FetchServerMessage(accountId, folderId, result._uid)
    } catch (err) {
      if (current()) throw err
      return null
    }
    const index = this.rows.findIndex(row => serverSearchResultIdentity(row) === identity)
    if (!current() || index < 0 || message?.accountId !== accountId || !message.id) return null
    const id = message.threadId || message.id
    this.rows[index] = {
      ...this.rows[index],
      _canonicalConversationId: id,
      messageIds: [message.id],
      snippet: message.snippet || '',
      _isLocal: true,
      _queueCanonical: true,
      _uid: result._uid,
    }
    return { id, subject: message.subject }
  }
}
