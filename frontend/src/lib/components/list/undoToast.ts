// Says what was done to mail, with a button that takes it back.
import { get } from 'svelte/store'
import { _ } from '$lib/i18n'
import { toasts } from '$lib/stores/toast'
// @ts-ignore - wailsjs bindings
import { UndoOperation } from '../../../../wailsjs/go/app/App'
import { publishUndoOperationCompleted, publishUndoOperationCreated } from './undoMutationEvents'

const inFlight = new Map<string, Promise<string>>()

/** Takes one operation back and tells the lists. Asked for twice at once, from a
 * notification and from the history, it is done once and both get the answer. */
export function undoOperation(id: string): Promise<string> {
  const running = inFlight.get(id)
  if (running) return running
  const undoing = (async () => {
    try {
      const description: string = await UndoOperation(id)
      publishUndoOperationCompleted(id)
      return description
    } finally {
      inFlight.delete(id)
    }
  })()
  inFlight.set(id, undoing)
  return undoing
}

/** Takes the operations back, the latest first, and tells how it went in the notification that offered it. */
async function undoFrom(toastId: string, operations: string[], after?: () => void): Promise<void> {
  toasts.replace(toastId, { message: get(_)('toast.undoing'), actions: [], duration: 20_000 })
  let description = '', done = 0
  try {
    for (const id of [...operations].reverse()) {
      description = await undoOperation(id)
      done += 1
    }
    if (operations.length > 1) description = `${operations.length} × ${description}`
    toasts.replace(toastId, { message: get(_)('toast.undone', { values: { description } }), type: 'success', actions: [], duration: 4000 })
  } catch (err) {
    console.error('Undo failed:', err)
    const reached = operations.length > 1 ? ` (${done}/${operations.length})` : ''
    toasts.replace(toastId, { message: get(_)('toast.undoFailed') + reached, type: 'error', actions: [], duration: 6000 })
  }
  if (done > 0) after?.()
}

/** A button that works once, also when it is pressed twice. */
function undoButton(toastId: () => string, operations: string[], after?: () => void) {
  let pressed = false
  return {
    label: get(_)('common.undo'),
    onClick: () => {
      if (pressed) return
      pressed = true
      void undoFrom(toastId(), operations, after)
    },
  }
}

interface Undoable {
  /** The mail it was done to, for the lists: they keep the rows until then. */
  messageIds?: string[]
  action?: string
  type?: 'success' | 'warning'
  /** Something was taken back. */
  after?: () => void
}

/** Says what was done. There is an Undo button only when there is an operation to take back. */
export function undoable(message: string, operation: string | string[] | undefined, { messageIds, action = '', type = 'success', after }: Undoable = {}): string {
  const operations = [operation ?? []].flat().filter(Boolean)
  if (messageIds) for (const id of operations) publishUndoOperationCreated(id, messageIds, action)
  let toastId = ''
  toastId = toasts[type](message, operations.length > 0 ? [undoButton(() => toastId, operations, after)] : [])
  return toastId
}

/** What is done several times in a row shares one notification, and one Undo. */
export class BatchedUndo {
  private last: { toastId: string; operations: string[]; at: number } | null = null

  constructor(private message: () => string, private after?: () => void, private pause = 1800) {}

  add(operation: string): void {
    if (!operation) {
      undoable(this.message(), '')
      return
    }
    const { last } = this, at = Date.now()
    if (last && at - last.at <= this.pause) {
      const operations = [...last.operations, operation]
      const message = `${this.message()} (${operations.length})`
      if (toasts.replace(last.toastId, { message, type: 'success', actions: [this.button(last.toastId, operations)], duration: 8000 })) {
        this.last = { ...last, operations, at }
        return
      }
    }
    const toastId = toasts.success(this.message(), [])
    toasts.replace(toastId, { actions: [this.button(toastId, [operation])] })
    this.last = { toastId, operations: [operation], at }
  }

  private button(toastId: string, operations: string[]) {
    const { label, onClick } = undoButton(() => toastId, operations, this.after)
    // What is done from now on is not a part of this.
    return { label, onClick: () => { if (this.last?.toastId === toastId) this.last = null; onClick() } }
  }
}
