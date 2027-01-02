// Open state of the history of what was done to mail (UndoHistoryPanel), for the
// Edit menu, the command palette and the button in the top bar.

let open = $state(false)

export const undoHistory = {
  get open(): boolean {
    return open
  },
  set open(value: boolean) {
    open = value
  },
}
