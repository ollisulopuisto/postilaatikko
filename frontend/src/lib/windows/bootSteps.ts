// Window startup steps with a deadline and a name, so a call that never
// answers shows which step hung instead of a blank "Opening mail…" window.

export interface BootStepOptions {
  timeoutMs?: number
  onStep?: (name: string) => void
}

export async function bootStep<T>(name: string, run: () => Promise<T>, options: BootStepOptions = {}): Promise<T> {
  const { timeoutMs = 15_000, onStep } = options
  onStep?.(name)
  let timer: ReturnType<typeof setTimeout> | undefined
  const deadline = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(`${name} timed out after ${Math.round(timeoutMs / 1000)} s`)), timeoutMs)
  })
  try {
    return await Promise.race([run(), deadline])
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    if (message.startsWith(`${name} timed out`)) throw error
    throw new Error(`${name}: ${message}`, { cause: error })
  } finally {
    clearTimeout(timer)
  }
}
