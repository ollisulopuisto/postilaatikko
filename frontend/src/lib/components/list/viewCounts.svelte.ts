// How many mails wait behind Unread and Later in the open folder or scope.
// Counted by the backend, so mail that is not loaded into the list counts too.
// @ts-ignore - wailsjs bindings
import { GetConversationCount, GetUnifiedFolderCount } from '../../../../wailsjs/go/app/App'

export interface CountedFolder {
  accountId: string | null
  folderId: string
  unified: boolean
}

export class ViewCounts {
  unread = $state<number | null>(null)
  readLater = $state<number | null>(null)
  #asked = ''

  /** Counts a folder anew; `null` is a view that shows no counts. */
  async refresh(folder: CountedFolder | null) {
    if (!folder) {
      this.unread = null
      this.readLater = null
      return
    }
    const { accountId, folderId, unified } = folder
    const key = `${accountId}:${folderId}`
    this.#asked = key
    const count = (filter: string) => (unified ? GetUnifiedFolderCount(folderId, filter) : GetConversationCount(accountId!, folderId, filter))
      .then((value: unknown) => (typeof value === 'number' ? value : null))
      .catch(() => null)
    const [unread, readLater] = await Promise.all([count('unread'), count('readLater')])
    // The answer for a folder that was left meanwhile is not this folder's.
    if (this.#asked !== key) return
    this.unread = unread
    this.readLater = readLater
  }
}
