// The rows of the open folder, as the user sees them.
//
// Mail that arrives does not move what is on the screen: the order is frozen
// until the user acts or asks for the new mail. Rows the user removed leave at
// once, though the server's answer takes up to seconds, and come back if the
// action fails or the mail stays in this view.
//
// The rows say nothing about which one is selected or open; the list decides
// that after a removal.
import { message } from '../../../../wailsjs/go/models'
import { appendFrozenRows, dropFrozenRows, freezeOrder, frozenRows, restoreFrozenRows, updateFrozenOrder, type FrozenOrder, type FrozenRules } from './frozenOrder'
import { applyReadDelta, applyStars } from './readCounts'
import { mailRowKey } from './scrollAnchor'

type Row = message.Conversation

/**
 * How an answer meets the rows on the screen: `passive` keeps them in place,
 * `replace` shows the answer as it is, `append` adds older mail to the end.
 */
export type LoadMode = 'passive' | 'replace' | 'append'

export interface RowsView {
  accountId: string | null
  folderId: string | null
  filterMode: string
  isVirtual: boolean
  /** Cards by sender keep read mail apart. */
  bySender: boolean
}

/** Mail the user archived, binned or moved, from the key press until the server's answer is in the list. */
export interface Removal {
  readonly ids: ReadonlySet<string>
  /** Every removed row, also of search results. */
  readonly threads: ReadonlySet<string>
  /** The search the rows were removed from, if any. */
  readonly search: string
  /** The provider has the change. */
  reconciled: boolean
  operation: string
}

interface OpenRemoval extends Removal {
  readonly view: string
  readonly keys: ReadonlySet<string>
  rows: { row: Row; index: number }[]
  started: number
  settled: boolean
  timer: ReturnType<typeof setTimeout> | null
  drop: () => void
}

// A virtual folder asks the provider, which can go on returning a removed row
// after the action. Such an answer counts only when this has passed.
const REMOVAL_EXPIRY_MS = 30_000

// Snapshot only header fields. Never recursively copy any hydrated message bodies.
const cloneHeader = (row: Row): Row => new message.Conversation({
  ...row, messages: undefined, messageIds: [...(row.messageIds ?? [])],
  participants: (row.participants ?? []).map(person => ({ ...person })),
})

export class FolderRows {
  rows = $state<Row[]>([])
  /** How many the folder holds, loaded or not. */
  total = $state(0)
  #order = $state<FrozenOrder<Row> | null>(null)
  readonly newMailCount = $derived(this.#order?.fresh.length ?? 0)
  readonly orderChanged = $derived((this.#order?.changed.length ?? 0) > 0)
  readonly #settled = $derived(new Map((this.#order?.baseline ?? []).map(row => [this.key(row), row])))
  #removals: OpenRemoval[] = []
  /** Those the running load can already know about. */
  #answerable: OpenRemoval[] = []
  readonly #view: () => RowsView
  readonly #reload: () => void
  readonly #rules: FrozenRules<Row> = {
    place: row => JSON.stringify([row.latestDate, this.#view().bySender && (row.unreadCount || 0) > 0]),
    newer: (row, before) => Date.parse(String(row.latestDate)) > Date.parse(String(before.latestDate)),
    expected: row => this.#removals.some(item => item.keys.has(this.key(row))) || ['unread', 'needsMe'].includes(this.#view().filterMode) && (row.unreadCount || 0) === 0,
    clone: cloneHeader,
  }

  /** `reload` is called when the folder should be read again. */
  constructor(view: () => RowsView, reload: () => void) {
    this.#view = view
    this.#reload = reload
  }

  key = (row: Row): string => mailRowKey(row, this.#view().accountId)

  /** The rows of the latest answer, also those not shown yet. */
  get latest(): Row[] {
    return this.#order?.latest ?? this.rows
  }

  inLatest(row: Row): boolean {
    return !!this.#order?.latest.some(item => this.key(item) === this.key(row))
  }

  /** The row as it was when it took its place, so reading it does not move it. */
  settledRow = (row: Row): Row => this.#settled.get(this.key(row)) ?? row

  // --- what is shown ---

  /** Shows these rows before any answer is in. The frozen order stays as it was. */
  show(rows: Row[], total = rows.length) {
    this.rows = rows
    this.total = total
  }

  clear() {
    this.show([])
    this.#order = null
  }

  /**
   * Shows the latest answer in its own order. A deliberate action releases the
   * whole view, never merely the selected thread; reading and moving with the
   * keys do not.
   */
  settleOrder() {
    if (this.#order) this.rows = this.#order.latest
    this.#order = freezeOrder(this.rows, cloneHeader)
  }

  /** A row that is only kept in its place: the latest answer no longer has it. */
  isRetained(row: Row): boolean {
    return !!this.#order && !this.inLatest(row)
  }

  /** Takes out a row that turned out to be gone. */
  forget(row: Row) {
    if (!this.#order) return
    this.#order = dropFrozenRows(this.#order, new Set([this.key(row)]), this.key)
    this.rows = frozenRows(this.#order, this.key)
  }

  /** Moves the unread counts. False when no row holds any of the messages. `seen` as in applyReadDelta. */
  countRead(messageIds: readonly string[], isRead: boolean, seen: Set<object> = new Set()): boolean {
    if (!applyReadDelta(this.rows, messageIds, isRead, seen)) return false
    if (this.#order) {
      // Svelte state gives the latest answer its own copy of each row. Without
      // this the mark would come back with the next deliberate action.
      applyReadDelta(this.#order.latest, messageIds, isRead, seen)
      this.#order = updateFrozenOrder(this.#order, this.#order.latest, this.key, this.#rules)
    }
    return true
  }

  /** Sets or takes the star of the rows of these messages. */
  markStarred(messageIds: readonly string[], isStarred: boolean) {
    applyStars(this.rows, messageIds, isStarred)
    if (this.#order) applyStars(this.#order.latest, messageIds, isStarred)
  }

  // --- answers of the backend ---

  /** Call when a load starts: only removals that were answered by then can be in its result. */
  loadStarted() {
    this.#answerable = this.#removals.filter(item => item.settled && !item.timer)
  }

  receive(received: Row[], mode: LoadMode) {
    // An unchanged row keeps its object, so it is not drawn again.
    const shown = new Map(this.rows.map(row => [this.key(row), row]))
    const answered = this.#answeredBy(received, mode)
    const next = received
      .filter(row => !this.#removals.some(item => !answered.includes(item) && this.#holds(row, item.ids)))
      .map(row => {
        const same = shown.get(this.key(row))
        return same && JSON.stringify(same) === JSON.stringify(row) ? same : row
      })
    this.#answerable = []
    // A virtual folder can hold the rest of a conversation whose message left.
    const returning = this.#view().isVirtual ? this.#removals : answered
    this.#removals = this.#removals.filter(item => !answered.includes(item))
    if (this.#order && mode !== 'replace') {
      // Still here after the action, as archived mail is in All Mail.
      const keys = new Set(next.map(this.key))
      const staying = returning.filter(item => this.#isOpen(item)).flatMap(item => item.rows.filter(({ row }) => keys.has(this.key(row))))
      if (staying.length) this.#order = restoreFrozenRows(this.#order, staying, this.key, cloneHeader)
    }
    if (!this.#order || mode === 'replace') this.#order = freezeOrder(next, cloneHeader)
    else if (mode === 'append') this.#order = appendFrozenRows(this.#order, next, this.key, cloneHeader)
    else this.#order = updateFrozenOrder(this.#order, next, this.key, this.#rules)
    this.rows = frozenRows(this.#order, this.key)
  }

  /** The removals this answer settles; the others keep hiding their rows. */
  #answeredBy(received: Row[], mode: LoadMode): OpenRemoval[] {
    if (!this.#view().isVirtual) return this.#answerable
    return this.#answerable.filter(item => !this.#isOpen(item) || Date.now() - item.started >= REMOVAL_EXPIRY_MS ||
      (mode !== 'append' && item.reconciled && !received.some(row => this.#holds(row, item.ids))))
  }

  // --- rows the user removed ---

  get removals(): readonly Removal[] {
    return this.#removals
  }

  removalsOf(messageIds: readonly string[]): readonly Removal[] {
    return this.#removalsOf(messageIds)
  }

  #removalsOf(messageIds: readonly string[]): OpenRemoval[] {
    return this.#removals.filter(item => messageIds.some(id => item.ids.has(id)))
  }

  /** True when the list has moved on from these rows, or from any without `threadIds`. */
  removing(threadIds?: readonly string[]): boolean {
    return this.#removals.some(item => (!item.settled || item.timer) && (!threadIds?.length || threadIds.some(id => item.threads.has(id))))
  }

  /** A search answered while an action runs can still hold the rows it removes. */
  withoutRemoved<T extends Row>(rows: T[]): T[] {
    return rows.filter(row => !this.#removals.some(item => !item.settled && this.#holds(row, item.ids, true)))
  }

  /**
   * Starts a removal of messages. After `delay`, the time of the exit
   * animation, `gone` runs; it calls takeOut and moves the selection. `search`
   * names the search on the screen and `results` its rows. Does nothing when no
   * row on the screen holds the messages.
   */
  remove(messageIds: string[], delay: number, search: string, results: Row[], gone: (removal: Removal) => void) {
    const ids = new Set(messageIds)
    const pending = this.#removals.filter(item => !item.settled)
    if (!this.#order && this.rows.length) this.#order = freezeOrder(this.rows, cloneHeader)
    const rows = this.rows.filter(row => this.#holds(row, ids) && !pending.some(item => item.keys.has(this.key(row))))
    const found = search ? results.filter(row => this.#holds(row, ids, true) && !pending.some(item => item.search === search && item.threads.has(row.threadId))) : []
    if (!rows.length && !found.length) return
    const keys = new Set(rows.map(this.key))
    const removal: OpenRemoval = {
      ids, view: this.#viewId(), rows: this.#withPlaces(keys), keys, threads: new Set([...rows, ...found].map(row => row.threadId)),
      search: found.length ? search : '', started: Date.now(), settled: false, reconciled: false, operation: '', timer: null,
      drop: () => { removal.timer = null; gone(removal); if (removal.settled) this.#reload() },
    }
    this.#removals = [...this.#removals, removal]
    if (delay) removal.timer = setTimeout(removal.drop, delay)
    else removal.drop()
  }

  /** The messages whose rows are not on their way out. The others leave when
   * their exit animation ends, however quick the answer: it says what was done. */
  notLeaving(messageIds: readonly string[]): string[] {
    const leaving = this.#removalsOf(messageIds).filter(removal => removal.timer)
    return messageIds.filter(id => !leaving.some(removal => removal.ids.has(id)))
  }

  /** True while a row shows what was done to it, on its way out. */
  isLeaving(row: Row): boolean {
    return this.#removals.some(item => item.timer && (item.keys.has(this.key(row)) || !!item.search && item.threads.has(row.threadId)))
  }

  /** Takes the rows of a removal off the folder's list. */
  takeOut(removal: Removal) {
    const own = removal as OpenRemoval
    if (!this.#order || !this.#isOpen(own)) return
    // A load that landed during the animation has left them out already.
    const present = this.#withPlaces(own.keys)
    if (present.length) own.rows = present
    this.#order = dropFrozenRows(this.#order, own.keys, this.key)
    this.rows = frozenRows(this.#order, this.key)
    this.total = Math.max(this.rows.length, this.total - present.length)
  }

  /** True for a row of the folder that this removal takes out. */
  takesOut(removal: Removal, row: Row): boolean {
    return (removal as OpenRemoval).keys.has(this.key(row))
  }

  /** The same for a search result, where one message decides. */
  takesOutResult(removal: Removal, row: Row): boolean {
    return this.#holds(row, removal.ids, true)
  }

  /** True while the folder and filter the rows were removed from are still open. */
  isOpen(removal: Removal): boolean {
    return this.#isOpen(removal as OpenRemoval)
  }

  /** The server answered. The next load shows whether the mail really left this view. */
  settle(messageIds: readonly string[]) {
    for (const removal of this.#removalsOf(messageIds)) {
      if (removal.settled) continue
      removal.settled = true
      // A load now could not count for a row that is still on its way out.
      if (!removal.timer) this.#reload()
      if (this.#view().isVirtual) setTimeout(() => { if (this.#removals.includes(removal)) this.#reload() }, Math.max(0, removal.started + REMOVAL_EXPIRY_MS - Date.now()))
    }
  }

  /** The action failed or was undone: the rows go back to their places. */
  cancel(removal: Removal) {
    const own = removal as OpenRemoval
    if (own.timer) clearTimeout(own.timer)
    this.#removals = this.#removals.filter(item => item !== own)
    if (this.#order && own.rows.length && this.#isOpen(own)) {
      this.#order = restoreFrozenRows(this.#order, own.rows, this.key, cloneHeader)
      this.rows = frozenRows(this.#order, this.key)
      this.total += own.rows.length
    }
    this.#reload()
  }

  #viewId(): string {
    const { accountId, folderId, filterMode } = this.#view()
    return `${accountId}:${folderId}:${filterMode}`
  }

  #isOpen(removal: OpenRemoval): boolean {
    return removal.view === this.#viewId()
  }

  // The rows of virtual folders and searches can name messages the action did not
  // touch, such as the user's own replies, so there one message decides.
  #holds(row: Row, ids: ReadonlySet<string>, loose = this.#view().isVirtual): boolean {
    return !!row.messageIds?.length && (loose ? row.messageIds.some(id => ids.has(id)) : row.messageIds.every(id => ids.has(id)))
  }

  #withPlaces(keys: ReadonlySet<string>): OpenRemoval['rows'] {
    const shown = new Map(this.rows.map(row => [this.key(row), row]))
    return (this.#order?.baseline ?? []).flatMap((row, index) => keys.has(this.key(row)) ? [{ row: shown.get(this.key(row)) ?? row, index }] : [])
  }
}
