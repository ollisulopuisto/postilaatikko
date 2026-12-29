export interface PendingSummary {
  mode: string
  /** Everyone the mail goes to, by name or else address, To first. */
  people: string[]
  to: string
  cc: string
  bcc: string
}
interface Person { name?: string; address: string }

/**
 * Who a waiting mail goes to, read from the queued payload, so the user can see
 * who a reply-all is about to reach before it leaves.
 */
export function pendingSummary(payload: string): PendingSummary {
  let mail: { reply_mode?: string; to?: Person[]; cc?: Person[]; bcc?: Person[] } = {}
  try { mail = JSON.parse(payload) ?? {} } catch { /* unreadable payload: name nobody */ }
  const all = [mail.to, mail.cc, mail.bcc].map(list => (list || []).filter(person => person.address))
  const [to, cc, bcc] = all.map(list => list.map(p => (p.name ? `${p.name} <${p.address}>` : p.address)).join(', '))
  return { mode: mail.reply_mode || '', people: all.flat().map(p => p.name || p.address), to, cc, bcc }
}
