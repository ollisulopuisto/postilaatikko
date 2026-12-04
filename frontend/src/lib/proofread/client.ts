// Talks to Punakynä through the Go app (main window: App; detached composer:
// ComposerApp, which forwards to the main app). Results are cached per
// paragraph text, and checks run one at a time so typing never queues a flood.
import type { ProofSuggestion } from './logic'

type Backend = {
  Proofread(text: string): Promise<ProofSuggestion[]>
  GetProofreaderStatus(): Promise<{ enabled: boolean; installed: boolean; running: boolean; path: string; error: string }>
}

function backend(): Backend | null {
  const app = (window as unknown as { go?: { app?: Record<string, Partial<Backend>> } }).go?.app
  for (const name of ['App', 'ComposerApp']) {
    const candidate = app?.[name]
    if (candidate?.Proofread && candidate.GetProofreaderStatus) return candidate as Backend
  }
  return null
}

const CACHE_LIMIT = 300
const cache = new Map<string, ProofSuggestion[]>()
let available: Promise<boolean> | null = null
let queue: Promise<unknown> = Promise.resolve()

export const proofreader = {
  // Whether Punakynä is on and installed. Asked once per app session; Settings
  // calls reset() after a change.
  available(): Promise<boolean> {
    if (!available) {
      const api = backend()
      available = api
        ? api.GetProofreaderStatus().then(status => status.enabled && status.installed).catch(() => false)
        : Promise.resolve(false)
    }
    return available
  },
  reset(): void {
    available = null
    cache.clear()
  },
  cached(text: string): ProofSuggestion[] | undefined {
    return cache.get(text)
  },
  check(text: string): Promise<ProofSuggestion[]> {
    const hit = cache.get(text)
    if (hit) return Promise.resolve(hit)
    const api = backend()
    if (!api) return Promise.resolve([])
    const run = queue.then(() => cache.get(text) ?? api.Proofread(text)).then(result => {
      const suggestions = Array.isArray(result) ? result : []
      if (cache.size >= CACHE_LIMIT) cache.delete(cache.keys().next().value as string)
      cache.set(text, suggestions)
      return suggestions
    })
    queue = run.catch(() => undefined)
    return run.catch(() => [])
  },
}
