import type { folder } from '../../../wailsjs/go/models'

/** Every folder of every account by id, subfolders included. */
export function indexFolders(accounts: { folders?: folder.FolderTree[] | null }[]): Record<string, folder.Folder> {
  const index: Record<string, folder.Folder> = {}
  const walk = (trees: folder.FolderTree[]) => {
    for (const tree of trees) {
      if (tree.folder) index[tree.folder.id] = tree.folder
      if (tree.children) walk(tree.children)
    }
  }
  for (const account of accounts) walk(account.folders ?? [])
  return index
}
