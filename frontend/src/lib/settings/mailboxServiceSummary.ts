// Which mail server this desktop uses: one on another computer (a remote
// helper) or the one on this computer. Shown at the top of settings.

const LOCAL_HOSTS = new Set(['127.0.0.1', 'localhost', '::1', '[::1]'])

export interface MailboxServiceSummary { where: 'local' | 'remote'; host: string; connected: boolean }

export function describeMailboxService(endpoint: string, connected: boolean): MailboxServiceSummary {
  let host: string
  try { host = new URL(endpoint.trim()).hostname } catch { host = '' }
  if (!host || LOCAL_HOSTS.has(host)) return { where: 'local', host: '', connected }
  // A tailnet or LAN name reads best as the machine's own name.
  const short = host.endsWith('.ts.net') || host.endsWith('.local') || host.endsWith('.lan') ? host.split('.')[0] : host
  return { where: 'remote', host: short, connected }
}
