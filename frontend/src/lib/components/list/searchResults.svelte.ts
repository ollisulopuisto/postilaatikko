// What the two searches of the list have in common: rows that a list action
// takes out one by one and undo puts back, without searching again.
import type { LoadFailureKind } from '$lib/list/loadFailure'
import { removeServerSearchResults, restoreSearchResults, serverSearchResultIdentity, updateServerSearchCounts, type SearchResultSnapshot } from './serverSearchResults'

type Removed = SearchResultSnapshot<any> & { query: string }

export class SearchResults {
  rows = $state<any[]>([])
  /** How many were found, shown or not. */
  total = $state(0)
  busy = $state(false)
  error = $state<LoadFailureKind | null>(null)
  // What was taken out: by message until the action has an undo, then by that.
  readonly #removed = new Map<string, Removed>()
  readonly #undoable = new Map<string, Removed[]>()

  /** The rows that hold one of these messages, or are one of these results, with their places. */
  holding(messageIds: Iterable<string>, identities: Iterable<string> = []): SearchResultSnapshot<any>[] {
    const ids = new Set(messageIds), results = new Set(identities)
    return this.rows.flatMap((result, index) =>
      result.messageIds?.some((id: string) => ids.has(id)) || results.has(serverSearchResultIdentity(result)) ? [{ result, index }] : [])
  }

  /** `query` is what the rows were found with: undo brings them back to that search only. */
  remove(query: string, messageIds: Iterable<string>, identities: Iterable<string> = []): SearchResultSnapshot<any>[] {
    const ids = [...messageIds], results = [...identities]
    const gone = this.holding(ids, results)
    if (gone.length === 0) return gone
    for (const { result, index } of gone) for (const id of result.messageIds || []) this.#removed.set(id, { query, result, index })
    const updated = removeServerSearchResults(this.rows, ids, results)
    this.total = updateServerSearchCounts(this.rows.length, this.total, updated.removed).totalCount
    this.rows = updated.results
    return gone
  }

  /** The action that took these messages can be undone, under this name. */
  undoableAs(operation: string, messageIds: Iterable<string>) {
    if (!operation) return
    const removed = this.#take(messageIds)
    if (removed.length > 0) this.#undoable.set(operation, removed)
  }

  undo(operation: string, query: string) {
    const removed = this.#undoable.get(operation) || []
    this.#undoable.delete(operation)
    this.restore(removed.filter(item => item.query === query))
  }

  /** The action failed, or was taken back before it began. */
  putBack(messageIds: Iterable<string>, query: string) {
    this.restore(this.#take(messageIds).filter(item => item.query === query))
  }

  protected restore(removed: readonly SearchResultSnapshot<any>[]) {
    if (removed.length === 0) return
    const { results, restored } = restoreSearchResults(this.rows, removed)
    this.rows = results
    this.total += restored
  }

  #take(messageIds: Iterable<string>): Removed[] {
    return [...messageIds].flatMap(id => {
      const removed = this.#removed.get(id)
      this.#removed.delete(id)
      return removed ? [removed] : []
    })
  }
}
