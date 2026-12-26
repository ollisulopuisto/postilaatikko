// Search answers as list rows.
import { serverSearchResultIdentity } from './serverSearchResults'

export type SearchOrder = 'newest' | 'oldest'

// latestDate is an ISO-8601 string from Go's time.Time JSON, which drops
// the fraction when it is zero, so "...:05Z" and "...:05.123Z" both occur
// and do NOT sort chronologically as plain strings ('.' < 'Z'). Parse each
// row's date once (decorate-sort-undecorate) instead of per comparison -
// O(n) parses instead of O(n log n) on every search reload / sort toggle.
// Date.parse returns NaN on a malformed date; NaN breaks a numeric
// comparator, so unparseable rows are pinned last in both directions.
export function sortSearchRows<T extends { latestDate?: any }>(rows: T[], order: SearchOrder): T[] {
  const direction = order === 'oldest' ? 1 : -1
  return rows
    .map((row) => ({ row, ts: Date.parse(row.latestDate) }))
    .sort((a, b) => {
      const aBad = Number.isNaN(a.ts)
      const bBad = Number.isNaN(b.ts)
      if (aBad || bBad) return aBad === bBad ? 0 : aBad ? 1 : -1
      return direction * (a.ts - b.ts)
    })
    .map(({ row }) => row)
}

/** One message the mail server found, as a row. Its conversation is not known yet. */
export function serverResultRow(r: any): any {
  return {
    // Stable UI identity never becomes a bare canonical ID: those can match across accounts.
    threadId: `server-${serverSearchResultIdentity({ accountId: r.accountId, folderId: r.folderId, _uid: r.uid, threadId: r.messageId || '' })}`,
    _canonicalConversationId: '',
    subject: r.subject,
    snippet: r.isLocal ? r.snippet : '',
    messageCount: 1,
    unreadCount: r.isRead ? 0 : 1,
    hasAttachments: r.hasAttachments,
    isStarred: r.isStarred,
    latestDate: r.date,
    participants: [{ name: r.fromName, email: r.fromEmail }],
    messageIds: r.messageId ? [r.messageId] : [],
    accountId: r.accountId,
    folderId: r.folderId,
    _isLocal: r.isLocal,
    _queueCanonical: false,
    _uid: r.uid,
  }
}
