// A mail and the composer's fields: how a prepared or saved mail fills them, and
// what is saved and sent from them. No component state and nothing loaded or sent
// here, so what a mail keeps can be read, and tested, in one place.
// @ts-ignore - Wails generated imports
import { smtp } from '../../../../wailsjs/go/models'
import { htmlToMarkdown } from '$lib/composer/htmlToMarkdown'
import { pendingReminder } from '$lib/composer/replyReminder'
import { withoutUnsignedMark, type ComposeMode } from './composerSignature'
import { plainTextToHtml } from './composerUtils'

/** A file that goes with the mail. */
export interface ComposerAttachment {
  filename: string
  contentType: string
  size: number
  data: string // base64 encoded
  key?: string // names the file in the undo history
}

/** A picture inside the text. */
export interface InlineImage {
  cid: string // Content-ID (e.g., "image1@aerion")
  dataUrl: string // Full data URL for display in editor
  contentType: string
  data: string // Base64 data only (without data URL prefix)
  filename: string
}

/** Everything about the mail except its text and files. */
export interface ComposerFields {
  sender: { id: string; name: string; email: string }
  to: smtp.Address[]
  cc: smtp.Address[]
  bcc: smtp.Address[]
  subject: string
  inReplyTo: string | undefined
  references: string[]
  gmailThreadId: string | undefined
  remindAt: string
  requestReadReceipt: boolean
  signMessage: boolean
  encryptMessage: boolean
  pgpSignMessage: boolean
  pgpEncryptMessage: boolean
  /** The writer turned off what the account does for every mail. */
  signRuleOff: boolean
  encryptRuleOff: boolean
}

export interface ComposerParts {
  html: string
  text: string
  files: ComposerAttachment[]
  images: InlineImage[]
}

/** Helper to ensure proper smtp.Address object (handles both 'address' and 'email' field names) */
export function toSmtpAddress(addr: any): smtp.Address {
  if (!addr) return new smtp.Address({ name: '', address: '' })
  return new smtp.Address({
    name: addr.name || '',
    address: addr.address || addr.email || ''
  })
}

/** The sender's address of a prepared mail, in lower case. */
export function openedFrom(message: smtp.ComposeMessage): string {
  const from = message.from as any
  return (from?.address || from?.email || '').toLowerCase()
}

/** Whether the mail is a new one, an answer or a forward. */
export function composeMode(message: smtp.ComposeMessage | null | undefined): ComposeMode {
  if (!message) return 'new'
  if (['reply', 'reply-all', 'forward'].includes(message.reply_mode || '')) {
    return message.reply_mode as ComposeMode
  }
  if (message.subject?.startsWith('Fwd:')) return 'forward'
  if (message.in_reply_to) {
    // reply-all if there are multiple To recipients or any Cc
    if ((message.to?.length || 0) > 1 || (message.cc?.length || 0) > 0) {
      return 'reply-all'
    }
    return 'reply'
  }
  return 'new'
}

/** Recipients, subject, threading and reminder of a prepared or saved mail. */
export function openedFields(message: smtp.ComposeMessage, now = new Date()) {
  return {
    to: (message.to || []).map(toSmtpAddress),
    cc: (message.cc || []).map(toSmtpAddress),
    bcc: (message.bcc || []).map(toSmtpAddress),
    subject: message.subject || '',
    inReplyTo: message.in_reply_to,
    references: message.references || [],
    gmailThreadId: message.gmail_thread_id,
    remindAt: pendingReminder(message.remind_at, now),
  }
}

/** The size of what a base64 text holds. */
const decodedSize = (base64: string) => Math.floor(base64.replace(/=+$/, '').length * 3 / 4)

/** Text and files of a prepared or saved mail. Its inline pictures become data
 * URLs in the text, as the editor shows them. */
export function openedParts(message: smtp.ComposeMessage): Omit<ComposerParts, 'text'> {
  const files: ComposerAttachment[] = [], images: InlineImage[] = []
  let html = withoutUnsignedMark(message.html_body) || plainTextToHtml(withoutUnsignedMark(message.text_body))
  for (const att of message.attachments || []) {
    // Go []byte is serialized as base64 string via JSON, but TS type says number[].
    // content_base64 is used for efficient Wails RPC transfer (inline images in replies/forwards)
    // An empty file has neither: a file whose content is missing never gets this far.
    const data = att.content_base64 || (att.content as unknown as string | null) || ''
    if (att.inline && att.content_id) {
      if (!data) continue
      const dataUrl = `data:${att.content_type};base64,${data}`
      images.push({ cid: att.content_id, dataUrl, contentType: att.content_type, data, filename: att.filename })
      html = html.replaceAll(`cid:${att.content_id}`, dataUrl)
    } else if (!att.inline) {
      files.push({ filename: att.filename, contentType: att.content_type, size: decodedSize(data), data })
    }
  }
  return { html, files, images }
}

/** No line to write on above the quoted or forwarded mail. */
const STARTS_WITH_QUOTE = /^(?:>|---------- Forwarded message ----------|[^\n]*wrote:\s*(?:\n|$))/

/** The Markdown composer's text: a draft reopens with its saved Markdown; a reply
 * or forward quotes the original converted from its HTML (links, emphasis and
 * lists kept, images left out), falling back to the plain-text quote. */
export function openedMarkdown(message: smtp.ComposeMessage, isSavedDraft: boolean): string {
  if (isSavedDraft) return withoutUnsignedMark(message.text_body)
  const text = (message.html_body && htmlToMarkdown(message.html_body)) || message.text_body || ''
  return STARTS_WITH_QUOTE.test(text) ? `\n\n${text}` : text
}

/** The mail that is saved as a draft or sent. */
export function buildComposeMessage(fields: ComposerFields, parts: ComposerParts, replyMode: string | undefined): smtp.ComposeMessage {
  // Use content_base64 (string) instead of content (number[]) to avoid
  // pathologically slow JSON serialization of large byte arrays through Wails RPC.
  const attachments: smtp.Attachment[] = parts.files.map(att => new smtp.Attachment({
    filename: att.filename,
    content_type: att.contentType,
    content_base64: att.data,
    content_id: '',
    inline: false,
  }))

  // Add inline images as inline attachments with Content-ID
  for (const img of parts.images) {
    attachments.push(new smtp.Attachment({
      filename: img.filename,
      content_type: img.contentType,
      content_base64: img.data,
      content_id: img.cid,
      inline: true,
    }))
  }

  return new smtp.ComposeMessage({
    from: new smtp.Address({ name: fields.sender.name, address: fields.sender.email }),
    identity_id: fields.sender.id,
    // Only an explicit mode is stored. A guessed one could label a plain reply
    // to a many-recipient message as Reply All.
    reply_mode: replyMode || '',
    to: fields.to,
    cc: fields.cc,
    bcc: fields.bcc,
    subject: fields.subject,
    html_body: parts.html,
    text_body: parts.text,
    attachments,
    in_reply_to: fields.inReplyTo,
    references: fields.references,
    gmail_thread_id: fields.gmailThreadId,
    remind_at: fields.remindAt || undefined,
    request_read_receipt: fields.requestReadReceipt,
    sign_message: fields.signMessage,
    encrypt_message: fields.encryptMessage,
    pgp_sign_message: fields.pgpSignMessage,
    pgp_encrypt_message: fields.pgpEncryptMessage,
    sign_rule_off: fields.signRuleOff,
    encrypt_rule_off: fields.encryptRuleOff,
  })
}

/** Changes when, and only when, something worth saving has changed. */
export function contentHash(fields: ComposerFields, text: { body: string; isMarkdown: boolean; attachmentRevision: number }): string {
  const address = (recipient: smtp.Address) => ({
    name: (recipient.name || '').trim(),
    address: (recipient.address || '').trim(),
  })
  return JSON.stringify({
    ...fields,
    to: fields.to.map(address),
    cc: fields.cc.map(address),
    bcc: fields.bcc.map(address),
    inReplyTo: fields.inReplyTo || '',
    gmailThreadId: fields.gmailThreadId || '',
    ...text,
  })
}
