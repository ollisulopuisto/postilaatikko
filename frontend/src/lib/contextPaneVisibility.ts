// Whether the folder/message column is shown. Auto-hide exists to give an open
// conversation more room; it must never hide the column in a wide window when
// no conversation is open, because that leaves only the empty
// "select a conversation" state with nothing to click (looks like the app
// fell back to a blank view on its own, for example right after launch).
export function contextPaneVisible(opts: {
  autoHide: boolean
  revealed: boolean
  narrow: boolean
}): boolean {
  if (!opts.autoHide || opts.revealed) return true
  return !opts.narrow
}
