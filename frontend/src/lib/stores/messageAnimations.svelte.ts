export type MessageAnimationKind = 'archive' | 'trash' | 'move' | 'spam' | 'snooze' | 'destroy' | 'unlater' | 'unstar'

// The time a leaving row takes, in milliseconds: read, wiped off, gap closed.
// The highlight and the reader stay while the words are read (leavingHold).
export const MESSAGE_EXIT_ANIM_DURATION_MS = 940
/** The same for what cannot be undone: it stands longer to be read. */
export const FINAL_EXIT_ANIM_DURATION_MS = 1300

// Of that, the time its words stand still (--motion-read, --motion-read-final).
const READ_DURATION_MS = 540
const FINAL_READ_DURATION_MS = 900

/** `settled` ends every removal; `failed` follows it when the action did not go through. */
export type RemovalPhase = 'start' | 'settled' | 'failed'
export type RemovalListener = (phase: RemovalPhase, messageIds: string[]) => void

class MessageAnimationsStore {
  private listeners = new Set<RemovalListener>()

  /** Lets a list drop rows at once instead of after the server's answer. */
  onRemoval(listener: RemovalListener) {
    this.listeners.add(listener)
    return () => { this.listeners.delete(listener) }
  }

  private departures = new Set<(messageIds: string[]) => void>()

  /** Hears of mail that is on its way out, however it goes. */
  onDeparture(listener: (messageIds: string[]) => void) {
    this.departures.add(listener)
    return () => { this.departures.delete(listener) }
  }

  /** Says that mail is on its way out. startRemoval does it too: this is for a
   *  move that shows nothing on the rows, such as a drag to a folder. */
  depart(messageIds: Iterable<string>) {
    const ids = [...messageIds]
    for (const listener of this.departures) listener(ids)
  }

  private notify(phase: RemovalPhase, messageIds: Iterable<string>) {
    const ids = [...messageIds].filter(Boolean)
    for (const listener of this.listeners) listener(phase, ids)
  }

  // Svelte 5 reactive map tracking active animations by message ID
  private animating = $state<Map<string, MessageAnimationKind>>(new Map())

  isAnimating(messageId: string): MessageAnimationKind | undefined {
    return this.animating.get(messageId)
  }

  hasAnimating(messageIds: Iterable<string>): MessageAnimationKind | undefined {
    for (const id of messageIds) {
      const kind = this.animating.get(id)
      if (kind) return kind
    }
    return undefined
  }

  /** How long the rows of these messages take to leave. */
  exitDuration(messageIds: Iterable<string>): number {
    return this.hasAnimating(messageIds) === 'destroy' ? FINAL_EXIT_ANIM_DURATION_MS : MESSAGE_EXIT_ANIM_DURATION_MS
  }

  /** How long the words on those rows stand still before the rows leave. */
  readDuration(messageIds: Iterable<string>): number {
    return this.hasAnimating(messageIds) === 'destroy' ? FINAL_READ_DURATION_MS : READ_DURATION_MS
  }

  isAnyAnimating(): boolean {
    return this.animating.size > 0
  }

  private holds = new Map<number, number>()
  private generations = new Map<string, number>()
  private nextGeneration = 0

  // Each callback owns only the captured generation, never a newer operation.
  holdActive() {
    const captured = new Map(this.generations)
    for (const generation of captured.values()) this.holds.set(generation, (this.holds.get(generation) || 0) + 1)
    return () => {
      for (const [id, generation] of captured) {
        const remaining = Math.max(0, (this.holds.get(generation) || 1) - 1)
        if (remaining) this.holds.set(generation, remaining)
        if (!remaining) this.holds.delete(generation)
        if (!remaining && this.generations.get(id) === generation) this.end([id])
      }
    }
  }

  settleRemoval(messageIds: Iterable<string>) {
    const ids = [...messageIds]
    this.notify('settled', ids)
    const captured = ids.map(id => [id, this.generations.get(id)] as const)
    setTimeout(() => {
      for (const [id, generation] of captured) {
        if ((generation === undefined || !this.holds.get(generation)) && this.generations.get(id) === generation) {
          this.end([id])
        }
      }
    }, this.exitDuration(ids))
  }

  startRemoval(messageIds: Iterable<string>, kind: MessageAnimationKind) {
    const next = new Map(this.animating)
    for (const id of messageIds) {
      if (id) {
        next.set(id, kind)
        this.generations.set(id, ++this.nextGeneration)
      }
    }
    this.animating = next
    // Mail that only loses a mark stays where it is.
    if (kind !== 'unlater' && kind !== 'unstar') this.depart(messageIds)
    this.notify('start', messageIds)
  }

  /** The action failed or was called off: the rows come back. */
  finishRemoval(messageIds: Iterable<string>) {
    this.end(messageIds)
    this.notify('failed', messageIds)
  }

  private end(messageIds: Iterable<string>) {
    const next = new Map(this.animating)
    let changed = false
    for (const id of messageIds) {
      if (next.delete(id)) {
        this.generations.delete(id)
        changed = true
      }
    }
    if (changed) {
      this.animating = next
    }
  }

  clear() {
    if (this.animating.size > 0) {
      this.animating = new Map()
      this.generations.clear()
      this.holds.clear()
    }
  }
}

export const messageAnimations = new MessageAnimationsStore()
