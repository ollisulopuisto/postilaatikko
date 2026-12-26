// How far the search index of the open folder is. Local search finds only what
// is indexed, so the list says so while the index is being built.
// @ts-ignore - wailsjs bindings
import { GetFTSIndexStatus, IsFTSIndexing } from '../../../../wailsjs/go/app/App'
import type { BackendEvents } from './backendEvents'

export class SearchIndexStatus {
  complete = $state(true)
  running = $state(false)
  /** Percent. */
  progress = $state(0)
  readonly #folderId: () => string | null

  /** `folderId` is the open real folder, or null when the view has no index. */
  constructor(folderId: () => string | null) {
    this.#folderId = folderId
  }

  listen(events: BackendEvents) {
    events.on('fts:progress', (data: { folderId: string; indexed: number; total: number; percentage: number }) => {
      if (!this.#isOpen(data.folderId)) return
      this.progress = data.percentage
      this.complete = false
      this.running = true
    })
    events.on('fts:complete', (data: { folderId: string }) => {
      if (!this.#isOpen(data.folderId)) return
      this.complete = true
      this.running = false
      this.progress = 100
    })
    events.on('fts:indexing', (data: { status: string }) => {
      if (data.status === 'completed') {
        this.complete = true
        this.running = false
      }
      if (data.status === 'started') this.running = true
    })
  }

  #isOpen(folderId: string): boolean {
    const open = this.#folderId()
    return !!open && folderId === open
  }

  /** Asks for the state of the folder that is open now. */
  async check() {
    const folderId = this.#folderId()
    if (!folderId) return
    try {
      const status = await GetFTSIndexStatus(folderId)
      if (status) {
        this.complete = status.isComplete
        if (status.totalCount > 0) this.progress = Math.round((status.indexedCount / status.totalCount) * 100)
      }
      this.running = await IsFTSIndexing()
    } catch (err) {
      console.error('Failed to check FTS index status:', err)
    }
  }
}
