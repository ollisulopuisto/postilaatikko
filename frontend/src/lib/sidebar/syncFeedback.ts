// Feedback for a manual "sync all". SyncAllComplete resolves once folders and
// core messages are fetched, but body downloads keep running in the background
// and clear each account's `syncing` flag only when their folder:synced events
// arrive. So "done" means every account has stopped syncing, not that the call
// returned.

export interface SyncStateLike {
  syncing: boolean
  error: string | null
}

export type ManualSyncOutcome =
  | { kind: 'pending' }
  | { kind: 'success' }
  | { kind: 'error'; message: string }

export function manualSyncOutcome(accounts: readonly SyncStateLike[]): ManualSyncOutcome {
  if (accounts.some(a => a.syncing)) return { kind: 'pending' }
  const failed = accounts.find(a => a.error)
  if (failed) return { kind: 'error', message: failed.error as string }
  return { kind: 'success' }
}

export function formatLastSyncTime(date: Date): string {
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}
