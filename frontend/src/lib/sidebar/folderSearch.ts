// Search over the folder checklist in the virtual folder dialog (P-036).

export interface SearchableFolder {
  id: string
  label: string
}

// Lowercases and composes the text, so Finnish letters match whether the
// input or the label stores them as one character or as base letter plus accent.
function normalizeText(text: string): string {
  return text.normalize('NFC').toLowerCase()
}

// Returns the folders whose label contains every word of the query, in any
// order and position. Case and extra spaces are ignored. A blank query returns
// the input unchanged. The input array is never modified.
export function filterFolders<T extends SearchableFolder>(items: T[], query: string): T[] {
  const words = normalizeText(query).split(/\s+/).filter(word => word !== '')
  if (words.length === 0) return items
  return items.filter(item => {
    const label = normalizeText(item.label)
    return words.every(word => label.includes(word))
  })
}

export interface FolderSearchNode {
  folder?: { id: string; name: string; path: string; type: string; unreadCount?: number } | null
  children?: FolderSearchNode[]
}
export interface FolderChoice extends SearchableFolder {
  accountId: string
  accountName: string
  accountEmail: string
  name: string
  path: string
  type: string
  unreadCount?: number
}

/** Flatten cached trees so search reaches folders inside collapsed branches. */
export function folderChoices(accountId: string, accountName: string, accountEmail: string, trees: FolderSearchNode[]): FolderChoice[] {
  const result: FolderChoice[] = []
  const visit = (nodes: FolderSearchNode[]) => {
    for (const node of nodes) {
      const item = node.folder
      if (item) result.push({ id: item.id, accountId, accountName, accountEmail, name: item.name, path: item.path, type: item.type, unreadCount: item.unreadCount, label: `${accountName} ${accountEmail} ${item.path} ${item.name}` })
      if (node.children?.length) visit(node.children)
    }
  }
  visit(trees)
  return result
}

interface AccountFolders { account: { id: string }; folders?: FolderSearchNode[] | null }

// Every folder of one account, nested ones included: the same set an
// account-wide search covers. Used to save such a search as a virtual folder.
export function accountFolderIds(accounts: AccountFolders[], accountId: string): string[] {
  const ids: string[] = []
  const visit = (nodes: FolderSearchNode[] | null | undefined) => {
    for (const node of nodes || []) {
      if (node.folder) ids.push(node.folder.id)
      visit(node.children)
    }
  }
  visit(accounts.find(item => item.account.id === accountId)?.folders)
  return ids
}
