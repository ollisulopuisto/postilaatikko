/** Temporary display state only. Backend/cache rows remain intact for rollback. */
export class ArchiveTombstones {
  private entries = new Map<string, { expires: number; settled: boolean; reconciled?: boolean; operation?: string }>()
  start(ids: string[], now = Date.now()) {
    for (const id of ids) this.entries.set(id, { expires: now + 30_000, settled: false })
  }
  settle(ids: string[]) {
    for (const id of ids) { const entry = this.entries.get(id); if (entry) entry.settled = true }
  }
  associate(operation: string, ids: string[]) {
    for (const id of ids) { const entry = this.entries.get(id); if (entry) entry.operation = operation }
  }
  fail(ids: string[]) { for (const id of ids) this.entries.delete(id) }
  undo(operation: string) {
    for (const [id, entry] of this.entries) if (entry.operation === operation) this.entries.delete(id)
  }
  reconciled(ids: string[]) {
    for (const id of ids) { const entry = this.entries.get(id); if (entry) entry.reconciled = true }
  }
  // Do not let an intermediate/stale provider reload end optimistic removal.
  // Once the settled result omits an id, the real state owns its absence.
  reconcile(present: Set<string>) {
    for (const [id, entry] of this.entries) if (entry.settled && entry.reconciled && !present.has(id)) this.entries.delete(id)
  }
  ids(now = Date.now()) {
    for (const [id, entry] of this.entries) if (entry.expires <= now) this.entries.delete(id)
    return new Set(this.entries.keys())
  }
  clear() { this.entries.clear() }
}
