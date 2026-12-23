interface Attachment {
  id: string
  accountId: string
  messageId: string
  filename: string
  size: number
  date: unknown
}

export function attachmentKey(item: Attachment): string {
  return JSON.stringify([item.accountId, item.messageId, item.id, item.filename, item.size])
}

/**
 * Adds a page of attachments to those already shown, newest first. A message
 * that is already listed keeps its rows: the provider names the same files
 * again, without the ids of the downloaded ones.
 */
export function mergeAttachments<T extends Attachment>(shown: T[], page: T[]): T[] {
  const owner = (item: T) => JSON.stringify([item.accountId, item.messageId])
  const listed = new Set(shown.map(owner))
  const keys = new Set<string>()
  const merged = [...shown, ...page.filter(item => !listed.has(owner(item)))].filter(item => {
    const key = attachmentKey(item)
    return !keys.has(key) && keys.add(key)
  })
  const time = (item: T) => Date.parse(String(item.date)) || 0
  return merged.sort((a, b) => time(b) - time(a))
}

/** The file type as a short label ("PDF"), or "" when the name has none. */
export function fileTile(filename: string): string {
  return /\.([a-z0-9]{1,4})$/i.exec(filename)?.[1].toUpperCase() ?? ''
}
