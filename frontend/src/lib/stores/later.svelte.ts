// Presentation compatibility layer: no data migration, old clients keep working.
import { readLaterQueue } from './readLater.svelte'
import { tellLaterMark } from './laterMarks'
import { replyLaterQueue } from './replyLater.svelte'
import { ChangeLaterWithUndo } from '../../../wailsjs/go/app/App'

export type LaterRef = { accountId: string; conversationId: string; indexed?: boolean }
/** One operation takes the change back, both older marks included. */
export type LaterChange = { changed: boolean; operationId: string }
type Ref = LaterRef
const key = (ref: Ref) => JSON.stringify([ref.accountId, ref.conversationId])
let busy = $state<Set<string>>(new Set())
// What was just asked, until both queues are read again: the mark shows at once.
let asked = $state<Map<string, boolean>>(new Map())

async function load(force = false) {
  await Promise.all([readLaterQueue.load(force), replyLaterQueue.load(force)])
}

async function setWithUndo(accountId: string, conversationId: string, inQueue: boolean): Promise<LaterChange | null> {
  const id = key({ accountId, conversationId })
  if (busy.has(id)) return null
  busy = new Set([...busy, id])
  asked = new Map([...asked, [id, inQueue]])
  try {
    return await tellLaterMark(accountId, conversationId, inQueue, () => ChangeLaterWithUndo(accountId, conversationId, inQueue))
  } finally {
    busy = new Set([...busy].filter(item => item !== id))
    await load(true).catch(() => {})
    asked = new Map([...asked].filter(([item]) => item !== id))
  }
}

export const laterQueue = {
  get refs(): Ref[] {
    const refs = new Map<string, Ref>()
    for (const ref of [...readLaterQueue.refs, ...replyLaterQueue.refs]) {
      const previous = refs.get(key(ref))
      refs.set(key(ref), { ...previous, ...ref, indexed: previous?.indexed === true || ref.indexed === true ? true : ref.indexed ?? previous?.indexed })
    }
    return [...refs.values()]
  },
  get count() { return this.refs.length },
  get ready() { return readLaterQueue.ready && replyLaterQueue.ready },
  get error() { return replyLaterQueue.error },
  load,
  has(accountId: string, conversationId: string) {
    return asked.get(key({ accountId, conversationId })) ?? (readLaterQueue.has(accountId, conversationId) || replyLaterQueue.has(accountId, conversationId))
  },
  isBusy(accountId: string, conversationId: string) { return busy.has(key({ accountId, conversationId })) || readLaterQueue.isBusy(accountId, conversationId) || replyLaterQueue.isBusy(accountId, conversationId) },
  setWithUndo,
  set: setWithUndo,
}
