import { get, writable } from 'svelte/store'
import {
  ArchiveAndMarkReadFromFolderWithUndo,
  ArchiveAndMarkReadWithUndo,
  ArchiveFromFolderWithUndo,
  ArchiveWithUndo,
  MoveFromFolderWithUndo,
  MoveToFolderWithUndo,
} from '../../../wailsjs/go/app/App.js'

// The account folder the user is acting from: the open conversation's
// folder, else the selected account folder ('' in unified and virtual views
// when no conversation is open). After Gmail label copies are collapsed a
// message is one row with a label per folder, and a move or archive takes
// this folder's label off (GMAIL-ONEROW-004b). The backend ignores a folder
// the message is not in.
export const actingFolderId = writable('')

// actingFolderFor picks the acting folder from a mail scope.
export function actingFolderFor(scope: { accountId?: string; folderId?: string; threadFolderId?: string }): string {
  if (scope.threadFolderId) return scope.threadFolderId
  return scope.accountId && scope.accountId !== 'unified' ? scope.folderId || '' : ''
}

export function moveWithUndo(messageIds: string[], destFolderId: string, source = get(actingFolderId)) {
  return source ? MoveFromFolderWithUndo(messageIds, source, destFolderId) : MoveToFolderWithUndo(messageIds, destFolderId)
}

export function archiveWithUndo(messageIds: string[], source = get(actingFolderId)) {
  return source ? ArchiveFromFolderWithUndo(messageIds, source) : ArchiveWithUndo(messageIds)
}

export function archiveAndMarkReadWithUndo(messageIds: string[], source = get(actingFolderId)) {
  return source ? ArchiveAndMarkReadFromFolderWithUndo(messageIds, source) : ArchiveAndMarkReadWithUndo(messageIds)
}
