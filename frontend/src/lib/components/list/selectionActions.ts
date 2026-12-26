// The buttons over the list while mails are ticked, in order. The first three
// are visible, the rest are in the bar's own menu.

export interface SelectionAction {
  id: string
  label: string
  icon: string
  shortcut?: string
  disabled?: boolean
}

export interface TickedMails {
  hasUnread: boolean
  hasUnstarred: boolean
  /** Every one of them is in Later already. */
  allReadLater: boolean
  /** Which conversation each belongs to is known, so Later and Snooze can act. */
  queueReady: boolean
  queueCount: number
  folderType: string
  /** Results from every folder: what is special about the open folder is not true of them. */
  allMailSearch: boolean
}

export function selectionActions(mails: TickedMails, t: (key: string) => string): SelectionAction[] {
  const { hasUnread, hasUnstarred, allReadLater, queueReady, queueCount, folderType, allMailSearch } = mails
  const inTrash = !allMailSearch && folderType === 'trash'
  const inSpam = !allMailSearch && folderType === 'spam'
  const actions: SelectionAction[] = []
  if (inTrash) actions.push({ id: 'mail.moveToInbox', label: t('viewer.moveToInbox'), icon: 'lucide:inbox' })
  actions.push(
    {
      id: hasUnread ? 'mail.markRead' : 'mail.markUnread',
      label: t(hasUnread ? 'shortcuts.action.markRead' : 'shortcuts.action.markUnread'),
      icon: hasUnread ? 'lucide:mail-open' : 'lucide:mail',
      shortcut: hasUnread ? 'mail.markRead' : 'mail.markUnread',
    },
    {
      id: 'mail.readLater',
      label: t(allReadLater ? 'readLater.remove' : 'shortcuts.action.readLater'),
      icon: 'lucide:bookmark',
      shortcut: 'mail.readLater',
      disabled: !queueReady,
    },
    {
      id: 'mail.snooze',
      label: t('snooze.title'),
      icon: 'lucide:clock',
      shortcut: 'mail.snooze',
      disabled: queueCount === 0 || folderType === 'snoozed' || !queueReady,
    },
    {
      id: 'mail.star',
      label: t(hasUnstarred ? 'viewer.star' : 'viewer.removeStar'),
      icon: hasUnstarred ? 'lucide:star' : 'lucide:star-off',
      shortcut: 'mail.star',
    },
    { id: 'mail.moveTo', label: t('shortcuts.action.moveTo'), icon: 'lucide:folder-input', shortcut: 'mail.moveTo' },
  )
  if (folderType !== 'trash') {
    actions.push(
      { id: 'mail.archiveAndMarkRead', label: t('shortcuts.action.archiveAndMarkRead'), icon: 'lucide:package-check', shortcut: 'mail.archiveAndMarkRead' },
      {
        id: 'mail.spam',
        label: t(inSpam ? 'contextMenu.markAsNotSpam' : 'shortcuts.action.spam'),
        icon: inSpam ? 'lucide:shield-check' : 'lucide:octagon-alert',
        shortcut: 'mail.spam',
      },
    )
  }
  actions.push({
    id: 'mail.trash',
    label: t(inTrash ? 'shortcuts.action.deletePermanently' : 'viewer.delete'),
    icon: inTrash ? 'lucide:trash' : 'lucide:trash-2',
    shortcut: inTrash ? 'mail.deletePermanently' : 'mail.trash',
  })
  return actions
}
