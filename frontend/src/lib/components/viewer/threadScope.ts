type ThreadScopedMessage = { id?: string; folderId?: string; threadId?: string; accountId?: string; matched?: boolean }

// preserveThreadMessageScope merges a downloaded body into the message the
// thread shows. The download may come from another copy of the message (the
// helper's cached body source), so the displayed message keeps its own
// identity: id, folder, thread, account and view-scope marker. Taking the
// other copy's id left the shown entry on its loading spinner until the
// thread was reopened.
const identityKeys = ['id', 'folderId', 'threadId', 'accountId'] as const

export function preserveThreadMessageScope<T extends ThreadScopedMessage>(original: T, fetched: T): T {
  const merged = { ...original, ...fetched, matched: original.matched }
  for (const key of identityKeys) if (key in original) merged[key] = original[key]
  return merged
}
