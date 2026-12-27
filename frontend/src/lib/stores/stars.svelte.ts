// Stars as the user sets them: the row shows the star at once, and takes it
// back if the server says no.
import { Star, Unstar } from '../../../wailsjs/go/app/App'

/** `asked` comes at once, then `done` or `refused`. */
export type MarkPhase = 'asked' | 'done' | 'refused'
export type StarListener = (phase: MarkPhase, messageIds: readonly string[], isStarred: boolean) => void

class Stars {
  #pending = $state<Map<string, boolean>>(new Map())
  #listeners = new Set<StarListener>()

  /** For lists: they change the rows they have, or let them leave. */
  onChange(listener: StarListener) {
    this.#listeners.add(listener)
    return () => { this.#listeners.delete(listener) }
  }

  /** What was just asked for one of these messages, until it is done. */
  asked(messageIds: readonly string[]): boolean | undefined {
    if (!this.#pending.size) return undefined
    for (const id of messageIds) {
      const isStarred = this.#pending.get(id)
      if (isStarred !== undefined) return isStarred
    }
    return undefined
  }

  #tell(phase: MarkPhase, messageIds: readonly string[], isStarred: boolean) {
    for (const listener of this.#listeners) listener(phase, messageIds, isStarred)
  }

  /** `whole` gives all the messages of a row that knows only some of them. The
   * star shows before it answers. */
  async set(messageIds: string[], isStarred: boolean, whole?: () => Promise<string[]>) {
    this.#pending = new Map([...this.#pending, ...messageIds.map(id => [id, isStarred] as const)])
    this.#tell('asked', messageIds, isStarred)
    try {
      const all = whole ? await whole() : messageIds
      await (isStarred ? Star : Unstar)(all)
      this.#tell('done', [...new Set([...messageIds, ...all])], isStarred)
    } catch (error) {
      this.#tell('refused', messageIds, isStarred)
      throw error
    } finally {
      this.#pending = new Map([...this.#pending].filter(([id]) => !messageIds.includes(id)))
    }
  }
}

export const stars = new Stars()
