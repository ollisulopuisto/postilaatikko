// Print layout (owner 2026-12-07). Printing is often proof, e.g. print to
// PDF, so message content is never shortened: every body prints in full with
// quotes and signature, and every address and date stays. Only the layout is
// compact: the subject once, then two header lines per message.

export interface PrintAddress { name?: string; email: string }
export interface PrintAttachment { filename: string; size: number }
export interface PrintMessage {
  from: PrintAddress
  to: PrintAddress[]
  cc: PrintAddress[]
  bcc: PrintAddress[]
  date: string
  /** Sanitized body HTML, already with remote images handled. */
  bodyHtml: string
  attachments: PrintAttachment[]
}
export interface PrintLabels { to: string; cc: string; bcc: string; attachment: string }
export interface PrintInput {
  subject: string
  span: string
  messages: PrintMessage[]
  labels: PrintLabels
  allowRemoteImages: boolean
}

export function escapePrintText(text: string): string {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function address(a: PrintAddress): string {
  const email = escapePrintText(a.email || '')
  return a.name && a.name !== a.email ? `${escapePrintText(a.name)} &lt;${email}&gt;` : email
}

function recipients(message: PrintMessage, labels: PrintLabels): string {
  const parts: string[] = []
  const add = (label: string, list: PrintAddress[]) => { if (list.length) parts.push(`<i>${escapePrintText(label)}</i> ${list.map(address).join(', ')}`) }
  add(labels.to, message.to)
  add(labels.cc, message.cc)
  add(labels.bcc, message.bcc)
  return parts.join(' · ')
}

function size(bytes: number): string {
  if (bytes < 1024) return `${bytes} t`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1).replace('.', ',')} kt`
  return `${(bytes / 1024 / 1024).toFixed(1).replace('.', ',')} Mt`
}

function messageBlock(message: PrintMessage, labels: PrintLabels): string {
  const name = message.from.name || message.from.email
  const addr = message.from.name && message.from.name !== message.from.email ? ` <span class="addr">&lt;${escapePrintText(message.from.email)}&gt;</span>` : ''
  const rcpt = recipients(message, labels)
  const atts = message.attachments.map(a => `<div class="att">${escapePrintText(labels.attachment)}: ${escapePrintText(a.filename)} (${size(a.size)})</div>`).join('')
  return `<section class="m"><div class="from"><span><b>${escapePrintText(name)}</b>${addr}</span><span class="when">${escapePrintText(message.date)}</span></div>`
    + (rcpt ? `<div class="rcpt">${rcpt}</div>` : '')
    + `<div class="body">${message.bodyHtml}</div>${atts}</section>`
}

const STYLES = `
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; color: #1a1a1a; background: #fff; margin: 0; font-size: 11.5px; line-height: 1.5; }
  a { color: #1a5fb4; }
  .subject { font-size: 15px; font-weight: 650; line-height: 1.3; margin: 0 0 2px; }
  .span { color: #5f6368; font-size: 10.5px; margin: 0 0 12px; padding-bottom: 9px; border-bottom: 1.5px solid #1a1a1a; }
  .m { padding: 12px 0; border-top: 1px solid #e1e3e6; }
  .span + .m { border-top: 0; padding-top: 0; }
  .from { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 12px; align-items: baseline; }
  .from b { font-weight: 650; }
  .addr, .when { color: #5f6368; font-weight: 400; }
  .when { font-size: 10.5px; white-space: nowrap; }
  .rcpt { color: #5f6368; font-size: 10.5px; margin: 1px 0 8px; overflow-wrap: anywhere; }
  .rcpt i { font-style: normal; color: #80868b; }
  .body { overflow-wrap: anywhere; }
  .body img { max-width: 100%; height: auto; }
  .body blockquote { margin: 8px 0 0; padding-left: 10px; border-left: 2px solid #e1e3e6; color: #5f6368; }
  .att { color: #5f6368; font-size: 10.5px; margin-top: 8px; }
  @page { margin: 14mm; }
`

/** A complete, self-contained print document. */
export function buildPrintDocument(input: PrintInput): string {
  const imgSrc = input.allowRemoteImages ? 'data: https: http:' : 'data:'
  const csp = `default-src 'none'; img-src ${imgSrc}; style-src 'unsafe-inline'`
  const span = input.span ? `<p class="span">${escapePrintText(input.span)}</p>` : ''
  return `<!DOCTYPE html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><title>${escapePrintText(input.subject)}</title><style>${STYLES}</style></head>`
    + `<body><h1 class="subject">${escapePrintText(input.subject)}</h1>${span}${input.messages.map(m => messageBlock(m, input.labels)).join('')}</body></html>`
}
