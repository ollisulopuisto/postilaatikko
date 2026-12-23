/** Commands of the reading pane that are always visible: no more than this. */
export const TOOLBAR_LIMIT = 9

export interface ToolbarAction {
  id: string
  label: string
  /** Says more than the label in the tooltip. */
  hint?: string
  icon: string
  run: () => unknown
  /** Id in the shortcut registry; its key shows in the tooltip and the menu. */
  shortcut?: string
  /** Id in the native menu catalogue. */
  native?: string
  disabled?: boolean
  busy?: boolean
  /** Filled icon, as a star that is set. */
  on?: boolean
  /** The current one of several choices in the menu. */
  checked?: boolean
}

const BUTTON = 36, GAP = 4, GROUP_GAP = 16

/** Ids that move into the menu so that the buttons stay on one row. The menu's
 *  own button and the `tail` buttons beside it always keep their room. */
export function toolbarOverflow(groups: readonly (readonly { id: string }[])[], dropOrder: readonly string[], width: number, tail = 0): Set<string> {
  const dropped = new Set<string>()
  if (width <= 0) return dropped // not measured yet
  const end = (tail + 1) * BUTTON + tail * GAP
  const needed = () => groups
    .map(group => group.filter(action => !dropped.has(action.id)).length)
    .filter(Boolean)
    .reduce((sum, count) => sum + count * BUTTON + (count - 1) * GAP + GROUP_GAP, end)
  for (const id of dropOrder) {
    if (needed() <= width) break
    dropped.add(id)
  }
  return dropped
}
