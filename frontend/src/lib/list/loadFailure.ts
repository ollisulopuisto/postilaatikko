// Message-list load failures. The helper reports a transient SQLite lock (for
// example during the launch sync) as a generic internal_error, and a stalled
// load as a timeout. Both usually clear on their own, so the list retries
// quietly before bothering the user, and the banner never shows raw internal
// error chains (#392). The raw error still goes to the console.

export const MAX_TRANSIENT_LOAD_RETRIES = 2
export const TRANSIENT_LOAD_RETRY_DELAY_MS = 1500

export function isTransientLoadError(err: unknown): boolean {
  const text = (err instanceof Error ? err.message : String(err ?? '')).toLowerCase()
  return /internal_error|database is locked|database table is locked|sqlite_busy|sqlite_locked|timed out/.test(text)
}
