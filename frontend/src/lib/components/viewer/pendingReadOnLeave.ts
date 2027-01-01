/**
 * How long mail must be open before it counts as read, in ms; null is never.
 * The setting is a time in ms (0 is at once), -1 for only manually, or -N for
 * "when leaving, if it was open for N seconds".
 */
export function readLimit(setting: number): number | null {
  if (setting >= 0) return setting
  return setting === -1 ? null : -setting * 1000
}

/**
 * Tracks only messages that were unread when a conversation was first shown.
 * Refreshes never add IDs: a later external/manual unread choice must not be
 * overwritten when the user leaves the viewer.
 */
export class PendingReadOnLeave {
  private messageIds = new Set<string>()
  private openedAt: number | null = null

  capture(messages: ReadonlyArray<{ id: string; isRead: boolean; matched?: boolean }>) {
    this.messageIds = new Set(messages.filter(message => !message.isRead && message.matched !== false).map(message => message.id))
    // Loading the same mail again is not opening it: the time goes on.
    this.openedAt ??= performance.now()
  }

  /** How long the mail has been open, in ms. */
  openFor(): number {
    return this.openedAt === null ? 0 : performance.now() - this.openedAt
  }

  cancel(messageIds: Iterable<string>) {
    for (const id of messageIds) this.messageIds.delete(id)
  }

  take(): string[] {
    const messageIds = [...this.messageIds]
    this.clear()
    return messageIds
  }

  clear() {
    this.messageIds.clear()
    this.openedAt = null
  }
}
