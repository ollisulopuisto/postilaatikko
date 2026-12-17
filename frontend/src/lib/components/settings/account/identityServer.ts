// An identity's outgoing server (owner 2026-12-16: Gmail ends "Send as" for
// third-party addresses in January 2027). Pure logic for the identity editor
// and list; the backend validates again.

export interface IdentitySMTPFields {
  host: string
  port: number
  security: string
  username: string
}

interface IdentityLike {
  email?: string
  smtp?: Partial<IdentitySMTPFields> | null
}

export type ServerMode = 'account' | 'own'

export type ServerChange =
  | { ok: true; smtp: IdentitySMTPFields | undefined; smtpPassword: string | undefined }
  | { ok: false; error: 'host' | 'port' | 'username' | 'security' | 'password' }

const gmailDomains = new Set(['gmail.com', 'googlemail.com'])

export function ownServer(identity: IdentityLike | null | undefined): boolean {
  return !!identity?.smtp?.host?.trim()
}

/** "host:port" for an identity with its own server, else null (account server). */
export function serverSummary(identity: IdentityLike): string | null {
  return ownServer(identity) ? `${identity.smtp!.host!.trim()}:${identity.smtp!.port}` : null
}

/** True when Gmail will stop sending this address (January 2027). */
export function gmailSendAsEnding(isGmailAccount: boolean, identity: IdentityLike): boolean {
  if (!isGmailAccount || ownServer(identity)) return false
  const domain = (identity.email || '').trim().toLowerCase().split('@').pop() || ''
  return !gmailDomains.has(domain)
}

/**
 * What the editor sends. `hadOwn` is whether the identity had its own server
 * when the editor opened. Undefined fields leave the stored value unchanged.
 */
export function identityServerChange(mode: ServerMode, fields: IdentitySMTPFields, password: string, hadOwn: boolean): ServerChange {
  if (mode === 'account') {
    return hadOwn
      ? { ok: true, smtp: { host: '', port: 0, security: '', username: '' }, smtpPassword: undefined }
      : { ok: true, smtp: undefined, smtpPassword: undefined }
  }
  const smtp = { host: fields.host.trim(), port: Number(fields.port), security: fields.security, username: fields.username.trim() }
  if (!smtp.host) return { ok: false, error: 'host' }
  if (!Number.isInteger(smtp.port) || smtp.port < 1 || smtp.port > 65535) return { ok: false, error: 'port' }
  if (smtp.security !== 'tls' && smtp.security !== 'starttls') return { ok: false, error: 'security' }
  if (!smtp.username) return { ok: false, error: 'username' }
  if (!password && !hadOwn) return { ok: false, error: 'password' }
  return { ok: true, smtp, smtpPassword: password || undefined }
}
