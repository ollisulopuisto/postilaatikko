// Tells the lists when mail is put on the Later list or taken off it, as soon as
// the user asks and again when it is done or refused.
import type { MarkPhase } from './stars.svelte'

export type LaterListener = (phase: MarkPhase, accountId: string, conversationId: string, inQueue: boolean) => void
const listeners = new Set<LaterListener>()

export function onLaterMark(listener: LaterListener) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export async function tellLaterMark<T>(accountId: string, conversationId: string, inQueue: boolean, change: () => Promise<T>): Promise<T> {
  const tell = (phase: MarkPhase) => { for (const listener of listeners) listener(phase, accountId, conversationId, inQueue) }
  tell('asked')
  try {
    const result = await change()
    tell('done')
    return result
  } catch (error) {
    tell('refused')
    throw error
  }
}
