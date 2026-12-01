/** Refresh only the captured virtual view; a later navigation owns its own state. */
export async function refreshVirtualView(steps: {
  refreshCache: () => Promise<unknown>
  isCurrent: () => boolean
  reset: () => void
  reload: () => Promise<unknown>
}): Promise<void> {
  try {
    await steps.refreshCache()
  } catch (error) {
    if (!steps.isCurrent() || isExpectedSearchCancellation(error)) return
    throw error
  }
  if (!steps.isCurrent()) return
  steps.reset()
  await steps.reload()
}

/** Cancellation is expected when a newer search replaces a provider request. */
export function isExpectedSearchCancellation(error: unknown): boolean {
  if (error instanceof Error && error.name === 'AbortError') return true
  return /\bcontext cancel(?:ed|led)\b|\bsearch superseded\b/i.test(String(error))
}

export type SearchFailureKind = 'timeout' | 'unreachable' | 'other'

// Classifies a failed search so the list can say what happened (#408):
// a search that ran out of time, a helper that could not be reached or
// dropped the connection, or anything else. Never shows the raw error.
export function searchFailureKind(error: unknown): SearchFailureKind {
  const text = String(error instanceof Error ? error.message : error)
  if (/deadline exceeded|Client\.Timeout|timed? ?out/i.test(text)) return 'timeout'
  if (/\bEOF\b|connection (?:refused|reset)|no such host|network is unreachable|broken pipe/i.test(text)) return 'unreachable'
  return 'other'
}
