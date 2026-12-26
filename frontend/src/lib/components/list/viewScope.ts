// Whether news from the backend concerns the open list. A list is one real
// folder, a shared folder over all accounts ("unified"), or a virtual folder.
import { isTriageScopeId } from '$lib/list/triageScope'

export interface OpenView {
  accountId: string | null
  folderId: string | null
  isUnified: boolean
  isVirtual: boolean
  filterMode: string
}

export interface FolderRef {
  accountId: string
  folderId: string
}

/** What is known of accounts and folders, by id. */
export interface KnownFolders {
  account: (id: string) => Record<string, any> | undefined
  folder: (id: string) => { accountId: string; type: string; path: string } | undefined
  virtualFolder: (id: string) => { folderMode: string; folderIds: string[] } | undefined
}

// The user can point these at any folder of the account.
const CONFIGURED_PATH: Record<string, string> = {
  archive: 'archiveFolderPath',
  spam: 'spamFolderPath',
  all: 'allMailFolderPath',
  starred: 'starredFolderPath',
  sent: 'sentFolderPath',
  drafts: 'draftsFolderPath',
  trash: 'trashFolderPath',
}

function sharedFolderHolds(sharedId: string, changed: FolderRef, known: KnownFolders): boolean {
  const account = known.account(changed.accountId)
  if (!account) return false
  if (isTriageScopeId(sharedId)) return true // reads every folder of the account
  const folder = known.folder(changed.folderId)
  if (folder?.accountId !== changed.accountId) return false
  return folder.type === sharedId || folder.path === account[CONFIGURED_PATH[sharedId]]
}

/** True when mail in this real folder can be in the open list. */
export function viewHoldsFolder(view: OpenView, changed: FolderRef, known: KnownFolders): boolean {
  const { accountId, folderId } = view
  if (!folderId) return false
  if (view.isUnified && sharedFolderHolds(folderId, changed, known)) return true
  if (view.isVirtual) {
    const virtual = known.virtualFolder(folderId)
    return !!virtual && virtual.folderIds.includes(changed.folderId) === (virtual.folderMode !== 'exclude')
  }
  return !view.isUnified && accountId === changed.accountId && folderId === changed.folderId
}

/** True when putting a conversation in Later, or taking it out, changes the open list. */
export function viewDependsOnLater(view: OpenView): boolean {
  return ['needsMe', 'readLater', 'replyLater'].includes(view.filterMode) ||
    (view.isUnified && ['readLater', 'replyLater'].includes(view.folderId || ''))
}
