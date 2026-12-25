// Message-list load failures. The helper reports a transient SQLite lock (for
// example during the launch sync) as a generic internal_error, and a stalled
// load as a timeout. Both usually clear on their own, so the list retries
// quietly before bothering the user, and the banner never shows raw internal
// error chains (#392). The raw error still goes to the console.

export const MAX_TRANSIENT_LOAD_RETRIES = 2
export const TRANSIENT_LOAD_RETRY_DELAY_MS = 1500

export function isTransientLoadError(err: unknown): boolean {
  const text = (err instanceof Error ? err.message : String(err ?? '')).toLowerCase()
  return /internal_error|database is locked|database table is locked|sqlite_busy|sqlite_locked|timed out|deadline exceeded|client\.timeout|\beof\b|connection (?:refused|reset)|broken pipe/.test(text)
}

export type LoadFailureKind = 'timeout' | 'unreachable' | 'other'

// Classifies a failed load so the fail state can say what happened: the
// mailbox service ran out of time, could not be reached (or dropped the
// connection), or something else. Never shows the raw error (#408).
export function loadFailureKind(error: unknown): LoadFailureKind {
  const text = String(error instanceof Error ? error.message : error)
  if (/deadline exceeded|Client\.Timeout|timed? ?out/i.test(text)) return 'timeout'
  if (/\bEOF\b|connection (?:refused|reset)|no such host|network is unreachable|broken pipe/i.test(text)) return 'unreachable'
  return 'other'
}

// After the quick quiet retries, the list keeps trying on its own: 10 s,
// 30 s, then once a minute until it loads or the view changes.
export function autoRetryDelaySeconds(attempt: number): number {
  return [10, 30][attempt] ?? 60
}

// A bound backend call can occasionally stall while SQLite is recovering a
// lock after a hot reload. Never leave the message pane in a permanent loading
// state: fail instead, as a timeout the rules above recognise.
export async function withLoadTimeout<T>(operation: Promise<T>, label: string, timeoutMs = 12_000): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([
      operation,
      new Promise<T>((_resolve, reject) => {
        timer = setTimeout(() => reject(new Error(`${label} timed out`)), timeoutMs)
      }),
    ])
  } finally {
    clearTimeout(timer)
  }
}
