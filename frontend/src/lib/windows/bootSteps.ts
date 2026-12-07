// Window startup steps with a deadline and a name, so a call that never
// answers shows which step hung instead of a blank "Opening mail…" window.

export interface BootStepOptions<T = unknown> {
  timeoutMs?: number
  onStep?: (name: string) => void
  // Steps with sensible defaults open the window with those instead of
  // stopping it; onFallback hears why.
  fallback?: () => T
  onFallback?: (error: Error) => void
}

export async function bootStep<T>(name: string, run: () => Promise<T>, options: BootStepOptions<T> = {}): Promise<T> {
  const { timeoutMs = 15_000, onStep, fallback, onFallback } = options
  onStep?.(name)
  let timer: ReturnType<typeof setTimeout> | undefined
  const deadline = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(`${name} timed out after ${Math.round(timeoutMs / 1000)} s`)), timeoutMs)
  })
  try {
    return await Promise.race([run(), deadline])
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    const named = message.startsWith(`${name} timed out`) ? error as Error : new Error(`${name}: ${message}`, { cause: error })
    if (!fallback) throw named
    onFallback?.(named)
    return fallback()
  } finally {
    clearTimeout(timer)
  }
}
