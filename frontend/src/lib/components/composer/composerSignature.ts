/**
 * Signature management utilities for the email composer
 */
// @ts-ignore - Wails generated imports
import { account } from '../../../../wailsjs/go/models'
import { htmlToMarkdown } from '$lib/composer/htmlToMarkdown'
import { plainTextToHtml } from './composerUtils'
import { resolveSignatureRule, type SignatureRecipient } from './contextualSignature'
import { plainTextOf } from './heldImages'

// Re-export the Identity type for use in other files
export type Identity = account.Identity

export type ComposeMode = 'new' | 'reply' | 'reply-all' | 'forward'

/**
 * Signature marker - used to identify where signature starts for removal/swapping
 * Using three zero-width spaces as an invisible marker that TipTap preserves in text nodes
 */
export const SIGNATURE_MARKER = '\u200B\u200B\u200B'

/**
 * Build signature HTML from identity settings
 */
export function buildSignatureHtml(identity: Identity): string {
  if (!identity.signatureEnabled) return ''
  if (!identity.signatureHtml) return ''

  let html: string

  // Add separator line if enabled (with marker at the start)
  if (identity.signatureSeparator) {
    html = `<p>${SIGNATURE_MARKER}-- </p>`
  } else {
    // Inject marker into the first element of the signature
    // This ensures TipTap preserves it as text content
    html = identity.signatureHtml.replace(/^(<p[^>]*>)/, `$1${SIGNATURE_MARKER}`)
    // If signature doesn't start with <p>, wrap the marker
    if (!html.includes(SIGNATURE_MARKER)) {
      html = `<p>${SIGNATURE_MARKER}</p>` + identity.signatureHtml
    }
  }

  // If we added separator, append the rest of the signature
  if (identity.signatureSeparator) {
    html += identity.signatureHtml
  }

  return html
}

/**
 * Check if signature should be appended for the given compose mode
 */
export function shouldAppendSignature(identity: Identity, mode: ComposeMode): boolean {
  if (!identity.signatureEnabled) return false

  switch (mode) {
    case 'new':
      return identity.signatureForNew
    case 'reply':
    case 'reply-all':
      return identity.signatureForReply
    case 'forward':
      return identity.signatureForForward
    default:
      return false
  }
}

/** Only empty paragraphs and line breaks: nothing written yet. */
const BLANK = /^(?:<p[^>]*>(?:\s|<br[^>]*>)*<\/p>|<br[^>]*>|\s)*$/i

/** The signature between the writer's own text and the quoted mail. */
function signatureAboveQuote(written: string, signatureHtml: string, quoted: string): string {
  // typing area + blank line below content + signature + 2 blank lines before citation
  const above = BLANK.test(written) ? '<p></p>' : written.replace(/(<p>\s*<\/p>\s*)+$/, '')
  return above + '<p></p>' + signatureHtml + '<p></p><p></p>' + quoted
}

/**
 * Insert signature into editor content based on compose mode and placement settings
 */
export function insertSignatureIntoContent(
  content: string,
  signatureHtml: string,
  mode: ComposeMode,
  placement: string = 'above'
): string {
  if (placement === 'above') {
    // Look for a citation line ("On DATE, SENDER wrote:") to insert signature above it.
    // Search for "wrote:" followed by optional <br> and closing </p> tag.
    // This works regardless of compose mode or whether TipTap preserves blockquotes.
    const wroteMatch = content.match(/wrote:\s*(<br[^>]*>)?\s*<\/p>/i)
    if (wroteMatch && wroteMatch.index !== undefined) {
      const before = content.substring(0, wroteMatch.index)
      const pStart = before.lastIndexOf('<p')
      if (pStart > -1) {
        return signatureAboveQuote(content.substring(0, pStart), signatureHtml, content.substring(pStart))
      }
    }

    // Check for forwarded message header
    const fwdMatch = content.match(/---------- Forwarded message ----------/)
    if (fwdMatch && fwdMatch.index !== undefined) {
      const fwdBefore = content.substring(0, fwdMatch.index)
      const fwdPStart = fwdBefore.lastIndexOf('<p')
      if (fwdPStart > -1) {
        return signatureAboveQuote(content.substring(0, fwdPStart), signatureHtml, content.substring(fwdPStart))
      }
    }

    // Fallback: try blockquote
    const blockquoteIndex = content.indexOf('<blockquote')
    if (blockquoteIndex > -1) {
      return signatureAboveQuote(content.substring(0, blockquoteIndex), signatureHtml, content.substring(blockquoteIndex))
    }
  }

  // New message or no quoted content found
  const isEmpty = content === '<p></p>' || content === '' || content === '<p><br></p>'
  if (isEmpty) {
    // typing area + blank line below content + signature
    return '<p></p><p></p>' + signatureHtml
  }
  return content + '<p></p>' + signatureHtml
}

/** The line above a quoted or forwarded mail. */
const CITATION = /wrote:\s*(<br[^>]*>)?\s*<\/p>|---------- Forwarded message ----------/i

/** Where the quoted or forwarded mail starts after `from`, its citation line
 * included, or the end of the text. */
function quotedFrom(content: string, from: number): number {
  const rest = content.slice(from)
  const starts = [rest.indexOf('<blockquote')]
  const citation = rest.search(CITATION)
  // The paragraph that the citation is in.
  if (citation > -1) starts.push(rest.lastIndexOf('<p', citation))
  const found = starts.filter(index => index > -1)
  return found.length > 0 ? from + Math.min(...found) : content.length
}

/**
 * Remove signature from content using the marker, preserving quoted content (replies/forwards)
 */
export function removeSignatureFromContent(content: string): string {
  const markerIndex = content.indexOf(SIGNATURE_MARKER)
  if (markerIndex === -1) return content

  const quoted = content.slice(quotedFrom(content, markerIndex))
  // The paragraph that the marker is in.
  const start = content.lastIndexOf('<p', markerIndex)
  const before = content.slice(0, start > -1 ? start : markerIndex)
  if (quoted) return before + quoted
  return before.replace(/(<p>\s*<\/p>\s*)+$/, '').replace(/(<br\s*\/?>)+\s*$/, '')
}

/**
 * Check if content already contains a signature marker
 */
export function hasSignatureMarker(content: string): boolean {
  return content.includes(SIGNATURE_MARKER)
}

/**
 * In a saved draft: its writer took the signature out, so it gets none when it
 * is opened again. Only a stored draft has this invisible text. It is taken out
 * when the draft is opened, and is never sent.
 */
const UNSIGNED_MARK = '\u200B\u200C\u200B'

export function markUnsigned(draft: { html_body: string; text_body: string }): void {
  // Inside the first paragraph it adds no empty line for other mail apps.
  const paragraph = /<p\b[^>]*>/.exec(draft.html_body)
  const at = paragraph ? paragraph.index + paragraph[0].length : 0
  draft.html_body = draft.html_body.slice(0, at) + UNSIGNED_MARK + draft.html_body.slice(at)
  draft.text_body += UNSIGNED_MARK
}

/**
 * Whether a saved draft was signed, or left unsigned, when it was written. Both
 * of its texts count: only the text part of a Markdown draft has the marks, and
 * the draft can be opened in the HTML editor.
 */
export function isSignatureSettled(draft: { html_body?: string; text_body?: string }): boolean {
  return [draft.html_body, draft.text_body].some(text => text && (text.includes(UNSIGNED_MARK) || hasSignatureMarker(text)))
}

export function withoutUnsignedMark(text = ''): string {
  return text.replaceAll(UNSIGNED_MARK, '')
}

/** Where the quoted or forwarded mail starts, or the end of the text. */
function quoteStart(content: string): number {
  const starts = [
    content.indexOf('<blockquote'),
    content.search(/wrote:\s*(<br[^>]*>)?\s*<\/p>/i),
    content.search(/^.*wrote:\s*$/m),
    content.indexOf('---------- Forwarded message ----------'),
  ].filter(index => index > -1)
  return starts.length > 0 ? Math.min(...starts) : content.length
}

/**
 * Whether the mail already has the writer's signature. In a new answer only the
 * part above the quote counts: the quoted mail can have a marked signature of its
 * own. A draft opened again was signed when it was written, also below the quote.
 */
export function hasOwnSignature(content: string, isSavedDraft: boolean): boolean {
  return hasSignatureMarker(isSavedDraft ? content : content.slice(0, quoteStart(content)))
}

/** The sender's signature for this mail: that of the best matching rule, or else
 * the sender's usual one. */
export function signatureFor(identity: Identity, mode: ComposeMode, recipients: SignatureRecipient[]): { profile: Identity; ruleId: string } {
  const rule = resolveSignatureRule(identity.signatureRules as any, mode, recipients)
  if (!rule) return { profile: identity, ruleId: '' }

  const signatureHtml = rule.signatureHtml || plainTextToHtml(rule.signatureText || '')
  const profile = {
    ...identity,
    signatureHtml,
    signatureText: rule.signatureText || '',
    signatureEnabled: Boolean(signatureHtml),
    signatureForNew: true,
    signatureForReply: true,
    signatureForForward: true,
    signaturePlacement: rule.signaturePlacement || identity.signaturePlacement,
    signatureSeparator: Boolean(rule.signatureSeparator),
  } as Identity
  return { profile, ruleId: rule.id }
}

/** The words of an HTML signature, to tell later whether it was edited. */
export function signatureText(html: string): string {
  return plainTextOf(html).replace(/\s+/g, ' ').trim()
}

/** Whether the marked signature in the HTML text still reads as we put it in. */
export function htmlSignatureIsUntouched(content: string, inserted: string): boolean {
  const markerIndex = content.indexOf(SIGNATURE_MARKER)
  if (!inserted || markerIndex < 0) return false
  const visible = signatureText(content.slice(markerIndex, quotedFrom(content, markerIndex)))
    .replace(/\u200B/g, '').replace(/^--\s*/, '').trim()
  return visible === inserted
}

/** Where a quoted or forwarded mail can start in Markdown text. */
const markdownQuotes = (content: string): number[] =>
  [content.search(/^.*wrote:\s*$/m), content.indexOf('---------- Forwarded message ----------')]

/** The signature as it is written in Markdown text; empty for none. */
export function markdownSignature(profile: Identity): string {
  return (profile.signatureText || (profile.signatureHtml ? htmlToMarkdown(profile.signatureHtml) : '')).trim()
}

/** Whether the marked signature in the Markdown text still reads as we put it in. */
export function markdownSignatureIsUntouched(content: string, inserted: string): boolean {
  const markerIndex = content.indexOf(SIGNATURE_MARKER)
  if (!inserted || markerIndex < 0) return false
  const quoteIndexes = markdownQuotes(content).filter(index => index > markerIndex)
  const quoteBoundary = quoteIndexes.length ? Math.min(...quoteIndexes) : content.length
  const actual = content.slice(markerIndex + SIGNATURE_MARKER.length, quoteBoundary).replace(/\r\n/g, '\n').trim()
  return actual === inserted.replace(/\r\n/g, '\n').trim()
}

/** Put a signature above the quoted mail, or last when there is none. */
export function addMarkdownSignature(content: string, text: string, placement?: string): string {
  const signature = SIGNATURE_MARKER + text
  const quotes = markdownQuotes(content).filter(index => index >= 0)
  if (placement !== 'below' && quotes.length) {
    const boundary = Math.min(...quotes)
    return `${content.slice(0, boundary).replace(/\s*$/, '')}\n\n${signature}\n\n${content.slice(boundary)}`
  }
  return `${content.replace(/\s*$/, '')}\n\n${signature}`
}

/** Take out a signature that is still as we put it in. */
export function removeMarkdownSignature(content: string, inserted: string): string {
  const start = content.indexOf(SIGNATURE_MARKER)
  return (content.slice(0, start) + content.slice(start + SIGNATURE_MARKER.length + inserted.length)).replace(/\n{3,}/g, '\n\n')
}
