import type { message as messageModels } from '../../../../wailsjs/go/models'

const MAX_CACHED_THREADS = 30
const MAX_CACHED_BYTES = 12 * 1024 * 1024

type CacheEntry = {
  conversation: messageModels.Conversation
  bytes: number
}

const cache = new Map<string, CacheEntry>()
let cachedBytes = 0

function snapshotKey(accountId: string | null, folderId: string | null, threadId: string): string {
  return JSON.stringify([accountId || '', folderId || '', threadId])
}

function addStringBytes(total: { value: number }, value: string | null | undefined) {
  total.value += (value?.length ?? 0) * 2
}

function addStringsBytes(total: { value: number }, values: readonly string[] | null | undefined) {
  for (const value of values ?? []) addStringBytes(total, value)
}

function estimateConversationBytes(conversation: messageModels.Conversation): number {
  const total = { value: 0 }
  addStringBytes(total, conversation.subject)
  addStringBytes(total, conversation.snippet)
  addStringsBytes(total, conversation.messageIds)
  for (const participant of conversation.participants ?? []) {
    addStringBytes(total, participant.name)
    addStringBytes(total, participant.email)
  }
  for (const message of conversation.messages ?? []) {
    addStringBytes(total, message.id)
    addStringBytes(total, message.accountId)
    addStringBytes(total, message.folderId)
    addStringBytes(total, message.messageId)
    addStringBytes(total, message.inReplyTo)
    addStringBytes(total, message.references)
    addStringBytes(total, message.threadId)
    addStringBytes(total, message.subject)
    addStringBytes(total, message.snippet)
    addStringBytes(total, message.bodyText)
    addStringBytes(total, message.bodyHtml)
    addStringBytes(total, message.fromName)
    addStringBytes(total, message.fromEmail)
    addStringBytes(total, message.toList)
    addStringBytes(total, message.ccList)
    addStringBytes(total, message.bccList)
    addStringBytes(total, message.replyTo)
  }
  return total.value
}

function touch(key: string, entry: CacheEntry) {
  cache.delete(key)
  cache.set(key, entry)
}

function evictOverflow() {
  while (cache.size > MAX_CACHED_THREADS || cachedBytes > MAX_CACHED_BYTES) {
    const oldest = cache.keys().next().value
    if (oldest === undefined) break
    const entry = cache.get(oldest)
    cache.delete(oldest)
    if (entry) cachedBytes -= entry.bytes
  }
}

/** Returns the most recent bounded snapshot for a thread, or null. */
export function getThreadSnapshot(accountId: string | null, folderId: string | null, threadId: string): messageModels.Conversation | null {
  if (!threadId) return null
  const key = snapshotKey(accountId, folderId, threadId)
  const entry = cache.get(key)
  if (!entry) return null
  touch(key, entry)
  return entry.conversation
}

/** Stores a bounded snapshot for instant remounts; oversized threads are not cached. */
export function setThreadSnapshot(accountId: string | null, folderId: string | null, threadId: string, conversation: messageModels.Conversation): void {
  if (!threadId || !conversation) return
  const bytes = estimateConversationBytes(conversation)
  if (bytes > MAX_CACHED_BYTES) return
  const key = snapshotKey(accountId, folderId, threadId)
  const previous = cache.get(key)
  if (previous) cachedBytes -= previous.bytes
  cache.delete(key)
  cache.set(key, { conversation, bytes })
  cachedBytes += bytes
  evictOverflow()
}

/** Test hook: clears all retained snapshots. */
export function clearThreadSnapshots(): void {
  cache.clear()
  cachedBytes = 0
}

const loading = new Map<string, Promise<messageModels.Conversation | null>>()

/** Loads a thread, sharing a load that is already running for it: pointing at
 * a row starts one, and opening the row then only waits for the rest of it. */
export function loadThread(accountId: string | null, folderId: string, threadId: string, fetcher: () => Promise<messageModels.Conversation | null>): Promise<messageModels.Conversation | null> {
  const key = snapshotKey(accountId, folderId, threadId)
  const running = loading.get(key)
  if (running) return running
  const request = fetcher().then(conversation => {
    if (conversation) setThreadSnapshot(accountId, folderId, threadId, conversation)
    return conversation
  }).finally(() => loading.delete(key))
  loading.set(key, request)
  return request
}
