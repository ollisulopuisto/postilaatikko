// Which conversations the shared Snooze dialog is open for. The dialog itself
// (SnoozeDialog.svelte) performs the snooze; callers only supply targets.

export interface SnoozeTarget {
  accountId: string
  conversationId: string
}

/** Told when conversations were put to sleep. A list takes their rows out and
 * returns the messages in them, so an undo can bring the rows back. */
export type SnoozedListener = (snoozed: SnoozeTarget[]) => string[]
const listeners = new Set<SnoozedListener>()
export function onSnoozed(listener: SnoozedListener) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}
export const announceSnoozed = (snoozed: SnoozeTarget[]) => [...new Set([...listeners].flatMap(listener => listener(snoozed)))]

function createSnoozeDialog() {
  let targets = $state<SnoozeTarget[]>([])
  let open = $state(false)
  return {
    get targets() { return targets },
    get open() { return open },
    set open(value: boolean) { open = value },
    /** Open the dialog for real, account-qualified conversations; unified/virtual placeholders are dropped. */
    show(next: SnoozeTarget[]) {
      const usable = next.filter(t => t.accountId && t.accountId !== 'unified' && t.accountId !== 'virtual' && t.conversationId)
      if (usable.length === 0) return false
      targets = usable
      open = true
      return true
    },
  }
}

export const snoozeDialog = createSnoozeDialog()
