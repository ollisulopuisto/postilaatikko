// Feedback for a manual "sync all". SyncAllComplete resolves once folders and
// core messages are fetched, but body downloads keep running in the background
// and clear each account's `syncing` flag only when their folder:synced events
// arrive. So "done" means every account has stopped syncing, not that the call
// returned.

export interface SyncStateLike {
  id: string
  syncing: boolean
  error: string | null
}

// Background folder failures arrive as folder:syncError events. The store keeps
// them in syncErrors (keyed by account id) and clears `syncing` without setting
// the account's own `error`, so both places count as failures.
export type SyncErrorsLike = Record<string, { error: string } | undefined>

export type ManualSyncOutcome =
  | { kind: 'pending' }
  | { kind: 'success' }
  | { kind: 'error'; message: string }

export function manualSyncOutcome(accounts: readonly SyncStateLike[], syncErrors: SyncErrorsLike = {}): ManualSyncOutcome {
  if (accounts.some(a => a.syncing)) return { kind: 'pending' }
  for (const a of accounts) {
    const message = a.error || syncErrors[a.id]?.error
    if (message) return { kind: 'error', message }
  }
  return { kind: 'success' }
}

export function formatLastSyncTime(date: Date): string {
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}
