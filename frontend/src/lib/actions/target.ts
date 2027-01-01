import type { ListTarget, ListTargetSource } from './types'

/**
 * The one statement of the message-action target hierarchy from
 * docs/KEYBOARD_SHORTCUTS.md: checked messages if any are checked, otherwise
 * the open mail, otherwise nothing. The row under the mouse or the arrows is
 * never a target by itself. The key handlers, the command
 * panel and any contextual surface call this instead of repeating it.
 */
export function resolveListTarget(source: ListTargetSource): ListTarget {
  if (source.hasChecked()) {
    const refs = source.checkedRefs?.() ?? []
    return {
      kind: 'checked',
      messageIds: source.checkedIds(),
      actionTarget: refs.length ? { kind: 'matched_messages', messages: refs } : null,
      star: source.checkedHasUnstarred(),
      read: source.checkedHasUnread(),
    }
  }
  const open = source.openIds()
  if (open.length > 0) {
    const refs = source.openRefs?.() ?? []
    return {
      kind: 'open',
      messageIds: open,
      actionTarget: refs.length ? { kind: 'matched_messages', messages: refs } : null,
      star: !source.openStarred(),
      read: source.openUnread(),
    }
  }
  return { kind: 'none', messageIds: [], actionTarget: null, star: true, read: false }
}
