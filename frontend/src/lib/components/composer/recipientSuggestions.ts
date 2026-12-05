export interface SuggestionContact {
  email?: string
}

export interface SuggestionContext {
  /** The query the search ran for. */
  query: string
  /** The field's text when the results arrived. */
  currentQuery: string
  /** Whether the recipient field still has focus. */
  focused: boolean
  recipients: Array<{ address?: string; email?: string }>
}

/**
 * Contact-search results to show, or none. A search resolves after its debounce
 * and network wait, so the user may have moved on: results for an older query or
 * a field that lost focus are dropped, and addresses already added are left out.
 */
export function acceptSuggestions<T extends SuggestionContact>(results: T[] | null | undefined, ctx: SuggestionContext): T[] {
  if (!ctx.focused || ctx.query.trim() !== ctx.currentQuery.trim()) return []
  const added = new Set(ctx.recipients.map(r => (r.address || r.email || '').toLowerCase()).filter(Boolean))
  return (results || []).filter(contact => !added.has((contact.email || '').toLowerCase()))
}
