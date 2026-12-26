// Which mails a list row stands for. Message ids are keys of the local store,
// so every target also names the account it belongs to: an action must be able
// to prove that before it runs.

export interface MailRef {
  accountId: string
  messageId: string
}

export interface ConversationRef {
  accountId: string
  conversationId: string
}

export function mailIds(row: any): string[] {
  return row.messageIds || row.messages?.map((message: any) => message.id) || []
}

/** `accountId` is the open account, for rows that do not name their own. */
export function mailRefs(row: any, accountId: string | null): MailRef[] {
  const owner = row.accountId || accountId || ''
  return owner ? mailIds(row).map(messageId => ({ accountId: owner, messageId })) : []
}

/** Each mail once, also when a conversation is in two lists. */
export function distinctMailIds(rows: any[]): string[] {
  return [...new Set(rows.flatMap(mailIds))]
}

export function distinctMailRefs(rows: any[], accountId: string | null): MailRef[] {
  return [...new Map(rows.flatMap(row => mailRefs(row, accountId)).map(ref => [`${ref.accountId}:${ref.messageId}`, ref] as const)).values()]
}

/** False while a server result's conversation is unknown: Later and Snooze act on whole conversations. */
export function conversationsKnown(rows: any[]): boolean {
  return !rows.some(row => row._queueCanonical === false)
}

/** The conversations of rows, each once; rows whose conversation or account is unknown are left out. */
export function distinctConversations(rows: any[], accountId: string | null): ConversationRef[] {
  const refs = new Map<string, ConversationRef>()
  for (const row of rows) {
    const owner = row.accountId || accountId || ''
    if (row._queueCanonical === false || !owner || owner === 'unified' || owner === 'virtual') continue
    const conversationId = row._canonicalConversationId || row.threadId
    refs.set(`${owner}:${conversationId}`, { accountId: owner, conversationId })
  }
  return [...refs.values()]
}

/**
 * Which of these messages are unread, from the rows already loaded (works
 * without a local store). Undefined when a row is partly read, since a row only
 * carries a count: the caller then asks the backend per message.
 */
export function unreadAmong(rows: any[], ids: string[]): string[] | undefined {
  const wanted = new Set(ids)
  const unread: string[] = []
  const covered = new Set<string>()
  for (const row of rows) {
    const own = mailIds(row)
    if (own.length === 0 || !own.every(id => wanted.has(id))) continue
    const count = row.unreadCount || 0
    if (count > 0 && count < own.length) return undefined
    for (const id of own) {
      covered.add(id)
      if (count > 0) unread.push(id)
    }
  }
  return ids.every(id => covered.has(id)) ? unread : undefined
}
