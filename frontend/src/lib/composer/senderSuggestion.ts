// Sender from correspondence: a new message's From follows its recipients.

export interface IdentityLike { id: string; accountId: string; email: string; isDefault?: boolean }
export interface SenderSuggestionLike { email: string; accountId: string; fromEmail: string; reason: string }
export interface MessageLike { inReplyTo?: string; reply_mode?: string; identity_id?: string }

/** Identity to use for a suggestion: the exact address you last wrote from,
 * else that account's default identity, else its first; null if none fits. */
export function pickSuggestedIdentity(identities: IdentityLike[], suggestion: SenderSuggestionLike | null | undefined): IdentityLike | null {
  if (!suggestion?.accountId) return null
  if (suggestion.reason === 'sent' && suggestion.fromEmail) {
    const exact = identities.find(identity => identity.email.toLowerCase() === suggestion.fromEmail.toLowerCase())
    if (exact) return exact
  }
  const inAccount = identities.filter(identity => identity.accountId === suggestion.accountId)
  return inAccount.find(identity => identity.isDefault) || inAccount[0] || null
}

/** Only brand-new messages follow their recipients: replies and forwards keep
 * the account the original arrived in, and a saved draft keeps its sender. */
export function senderFollowsRecipients(initial: MessageLike | null | undefined): boolean {
  if (!initial) return true
  return !initial.inReplyTo && !initial.reply_mode && !initial.identity_id
}
