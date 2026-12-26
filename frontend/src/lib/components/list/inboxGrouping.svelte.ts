// The user's side of the grouping: by day or by sender, which cards are folded
// and which show all their rows. Every change here is a deliberate one, so the
// list may put new and moved mail in its place at the same time.
import { nextGroupingMode } from '$lib/list/grouping'
import { getInboxCardVisibleCount, getInboxDisplayMode, initializeInboxDisplayPreferences, setInboxDisplayMode, type InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'
import { flattenVisibleInboxGroups } from './autoSelectNext'
import type { GroupableRow, InboxDisplayGroup } from './inboxGroups'

export class InboxGrouping {
  mode = $state<InboxDisplayMode>(getInboxDisplayMode())
  /** Grows when a card option changes in Settings: the cards are drawn anew. */
  optionsVersion = $state(0)
  #folded = $state<ReadonlySet<string>>(new Set())
  #full = $state<ReadonlySet<string>>(new Set())
  readonly #settleOrder: () => void

  constructor(settleOrder: () => void) {
    this.#settleOrder = settleOrder
  }

  /** Reads the stored choice and follows changes made elsewhere in the app. */
  connect(): () => void {
    initializeInboxDisplayPreferences()
    this.mode = getInboxDisplayMode()
    const modeChanged = (event: Event) => {
      const mode = (event as CustomEvent<InboxDisplayMode>).detail
      if (mode !== 'categories' && mode !== 'chronological') return
      this.mode = mode
      this.#resetCards()
      this.#settleOrder()
    }
    const optionsChanged = () => {
      // Recreate the category view after an option is changed in Settings.
      // This prevents stale grouped rows when the two panels are open together.
      this.#settleOrder()
      this.optionsVersion += 1
      this.#resetCards()
    }
    window.addEventListener('postilaatikko:inbox-display-change', modeChanged)
    window.addEventListener('postilaatikko:inbox-card-preferences-change', optionsChanged)
    return () => {
      window.removeEventListener('postilaatikko:inbox-display-change', modeChanged)
      window.removeEventListener('postilaatikko:inbox-card-preferences-change', optionsChanged)
    }
  }

  #resetCards() {
    this.#folded = new Set()
    this.#full = new Set()
  }

  /** By day ⇄ by sender, remembered for the next start. */
  switchMode() {
    this.#settleOrder()
    const mode = nextGroupingMode(this.mode)
    this.mode = mode
    setInboxDisplayMode(mode)
    this.#resetCards()
  }

  isFolded(groupId: string): boolean {
    return this.#folded.has(groupId)
  }

  toggleFolded(groupId: string) {
    this.#settleOrder()
    const next = new Set(this.#folded)
    if (next.has(groupId)) next.delete(groupId)
    else next.add(groupId)
    this.#folded = next
  }

  showAll(groupId: string) {
    this.#settleOrder()
    this.#full = new Set([...this.#full, groupId])
  }

  /** The rows a card shows when it is not folded. */
  rowsOf<T extends GroupableRow>(group: InboxDisplayGroup<T>): T[] {
    if (this.#full.has(group.id)) return group.conversations
    const limit = getInboxCardVisibleCount(group.category)
    return limit === 0 ? group.conversations : group.conversations.slice(0, limit)
  }

  hasMore(group: InboxDisplayGroup): boolean {
    return this.rowsOf(group).length < group.conversations.length
  }

  /** Exactly the rows on screen, in reading order. */
  visibleRows<T extends GroupableRow & { threadId: string }>(groups: InboxDisplayGroup<T>[]): T[] {
    return flattenVisibleInboxGroups(groups, this.#folded, this.mode === 'chronological', group => this.rowsOf(group))
  }
}
