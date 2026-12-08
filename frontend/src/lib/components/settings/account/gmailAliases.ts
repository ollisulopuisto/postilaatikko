/** One Gmail "Send mail as" address, as GetGmailAliases returns it. */
export interface GmailSendAs {
  sendAsEmail: string
  displayName?: string
  isPrimary?: boolean
  verificationStatus?: string
}

/**
 * The Gmail aliases to add as identities: verified ones that are not already
 * identities (compared case-insensitively). The primary address is the account
 * itself. An alias without a display name gets the account's name.
 */
export function aliasesToImport(aliases: GmailSendAs[], existingEmails: string[], fallbackName: string): { email: string; name: string }[] {
  const have = new Set(existingEmails.map(email => email.trim().toLowerCase()))
  const result: { email: string; name: string }[] = []
  for (const alias of aliases) {
    const email = (alias.sendAsEmail || '').trim()
    const key = email.toLowerCase()
    if (!email || alias.isPrimary || alias.verificationStatus === 'pending' || have.has(key)) continue
    have.add(key)
    result.push({ email, name: (alias.displayName || '').trim() || fallbackName })
  }
  return result
}
