/**
 * Signature management utilities for the email composer
 */
// @ts-ignore - Wails generated imports
import { account } from '../../../../wailsjs/go/models'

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

/**
 * Remove signature from content using the marker, preserving quoted content (replies/forwards)
 */
export function removeSignatureFromContent(content: string): string {
  const markerIndex = content.indexOf(SIGNATURE_MARKER)
  if (markerIndex === -1) return content

  // Find the start of the element containing the marker (the <p> tag)
  const beforeMarker = content.substring(0, markerIndex)
  const sigElementStart = beforeMarker.lastIndexOf('<p')
  if (sigElementStart === -1) {
    // Fallback: remove marker to end
    return content.substring(0, markerIndex).replace(/(<br\s*\/?>)+\s*$/, '')
  }

  const afterMarker = content.substring(markerIndex)

  // Look for quoted content after the signature marker:
  // 1. Citation line ("wrote:" pattern)
  const wroteMatch = afterMarker.match(/<p[^>]*>(?:(?!<\/p>).)*wrote:\s*(<br[^>]*>)?\s*<\/p>/i)
  // 2. Blockquote
  const blockquoteMatch = afterMarker.match(/<blockquote/)

  // Find the earliest quoted content boundary
  let quotedStart = -1
  if (wroteMatch?.index !== undefined) {
    quotedStart = markerIndex + wroteMatch.index
  }
  if (blockquoteMatch?.index !== undefined) {
    const bqStart = markerIndex + blockquoteMatch.index
    if (quotedStart === -1 || bqStart < quotedStart) {
      quotedStart = bqStart
    }
  }

  if (quotedStart === -1) {
    // No quoted content found - remove from signature start to end
    let result = content.substring(0, sigElementStart)
    result = result.replace(/(<p>\s*<\/p>\s*)+$/, '')
    result = result.replace(/(<br\s*\/?>)+\s*$/, '')
    return result
  }

  // Preserve quoted content, remove only the signature between
  const beforeSig = content.substring(0, sigElementStart)
  const quotedContent = content.substring(quotedStart)

  return beforeSig + quotedContent
}

/**
 * Check if content already contains a signature marker
 */
export function hasSignatureMarker(content: string): boolean {
  return content.includes(SIGNATURE_MARKER)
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
