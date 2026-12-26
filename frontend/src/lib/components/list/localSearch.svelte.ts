// The search in what this computer knows of the mail, and in all mail at the
// providers: a page at a time, of which only the latest question is answered.
import { loadFailureKind } from '$lib/list/loadFailure'
import { SearchResults } from './searchResults.svelte'
import { sortSearchRows, type SearchOrder } from './searchRows'
import { isExpectedSearchCancellation } from './virtualFolderRefresh'

export interface SearchPage {
  rows: any[]
  /** How many there are in all, when the source tells it. */
  total?: number
  /** From a source that goes on by a cursor instead of a place; '' at the end. */
  cursor?: string
  /** Called if the page is shown, not if it came too late. */
  shown?: () => void
}

/** Asks for the page from `offset`, or after `cursor`. Null when there is none. */
export type AskPage = (query: string, offset: number, cursor: string) => Promise<SearchPage | null>

export class LocalSearch extends SearchResults {
  order = $state<SearchOrder>('newest')
  cursor = $state('')
  #offset = 0
  #generation = 0
  #typedAt = 0
  readonly #pageSize: number
  readonly #ask: AskPage
  readonly #withoutRemoved: (rows: any[]) => any[]
  readonly #select: (rows: any[]) => void

  constructor(pageSize: number, ask: AskPage, withoutRemoved: (rows: any[]) => any[], select: (rows: any[]) => void) {
    super()
    this.#pageSize = pageSize
    this.#ask = ask
    this.#withoutRemoved = withoutRemoved
    this.#select = select
  }

  async run(query: string, keepSelection = false) {
    this.busy = true
    this.error = null
    this.#offset = 0
    const generation = ++this.#generation
    const started = performance.now()
    try {
      const page = await this.#ask(query, 0, '')
      if (generation !== this.#generation) return
      const received = page?.rows ?? []
      const rows = this.#withoutRemoved(received)
      this.rows = sortSearchRows(rows, this.order)
      if (page?.cursor !== undefined) {
        this.cursor = page.cursor
        this.#countToCursor()
      } else {
        this.total = Math.max(rows.length, (page?.total ?? 0) - (received.length - rows.length))
      }
      page?.shown?.()
      if (import.meta.env.DEV && page?.cursor !== undefined) console.debug('[search timing]', { phase: 'list-first-page', query, requestMs: Math.round(performance.now() - started), inputToResultsMs: Math.round(performance.now() - this.#typedAt), count: rows.length })
      if (!keepSelection && rows.length > 0) this.#select(this.rows)
    } catch (err) {
      this.#fail(err, generation)
    } finally {
      if (generation === this.#generation) this.busy = false
    }
  }

  async more(query: string) {
    if (this.busy) return
    this.busy = true
    const generation = ++this.#generation
    const offset = this.#offset + this.#pageSize
    try {
      const page = await this.#ask(query, offset, this.cursor)
      if (generation !== this.#generation || !page) return
      // An empty page ends the list even if mail left it meanwhile.
      if (page.total !== undefined) this.total = page.rows.length ? page.total : this.rows.length
      const rows = this.#withoutRemoved(page.rows)
      if (rows.length > 0) {
        const seen = new Set(this.rows.map(row => `${row.accountId}:${row.threadId}`))
        this.rows = sortSearchRows([...this.rows, ...rows.filter(row => !seen.has(`${row.accountId}:${row.threadId}`))], this.order)
        this.#offset = offset
      }
      if (page.cursor !== undefined) {
        this.cursor = page.cursor
        this.#countToCursor()
      }
      page.shown?.()
    } catch (err) {
      this.#fail(err, generation)
    } finally {
      if (generation === this.#generation) this.busy = false
    }
  }

  arrange() {
    this.rows = sortSearchRows(this.rows, this.order)
  }

  /** The question is being changed: what was asked is no longer wanted, and the next one follows. */
  supersede() {
    this.#generation += 1
    this.#typedAt = performance.now()
  }

  /** What was found is kept. */
  stop() {
    this.#generation += 1
    this.busy = false
  }

  clear() {
    this.stop()
    this.rows = []
    this.total = 0
    this.error = null
    this.cursor = ''
    this.#offset = 0
  }

  // A cursor says that there is more, not how much.
  #countToCursor() {
    this.total = this.rows.length + (this.cursor ? 1 : 0)
  }

  #fail(err: unknown, generation: number) {
    if (generation !== this.#generation || isExpectedSearchCancellation(err)) return
    console.error('Search failed:', err)
    this.error = loadFailureKind(err)
  }
}
