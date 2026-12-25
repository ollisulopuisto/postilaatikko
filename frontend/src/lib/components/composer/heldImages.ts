// The composer stands in the app's own window, where a picture loads as soon as
// it is in the text. So the pictures of a quoted mail wait there with a
// placeholder, and their address in data-original-src, until the user loads
// them. The backend does this for a new reply; a saved draft has the real
// addresses again, because they are put back for sending.
import { BLOCKED_IMAGE_PLACEHOLDER } from '$lib/utils/remoteImages'

const INSIDE = /^\s*(?:data|cid|blob|webkit-fake-url):/i
const TAG = /<img\b(?:[^>"']|"[^"]*"|'[^']*')*>/gi
const HELD = /\sdata-original-src="([^"]*)"/i

/** An HTML document that loads nothing and runs nothing. */
function parse(html: string): Document {
  return new DOMParser().parseFromString(html, 'text/html')
}

export function plainTextOf(html: string): string {
  return parse(html).body.textContent || ''
}

/** The addresses of the pictures in the user's own signatures. */
export function signatureImages(signatures: (string | undefined)[]): Set<string> {
  return new Set(signatures.filter(html => html?.includes('<img'))
    .flatMap(html => Array.from(parse(html!).images, img => img.getAttribute('src') ?? '')))
}

/** Put a placeholder for every picture outside the mail, except the user's own. */
export function holdImages(html: string, own: Set<string>): string {
  if (!/<im(?:g|age)\b/i.test(html)) return html
  const doc = parse(html)
  let held = false
  for (const img of Array.from(doc.images)) {
    const src = img.getAttribute('src')
    if (!src || INSIDE.test(src) || own.has(src)) continue
    img.setAttribute('data-original-src', src)
    img.setAttribute('src', BLOCKED_IMAGE_PLACEHOLDER)
    held = true
  }
  return held ? doc.body.innerHTML : html
}

/** Put the real addresses back, for sending and for the saved draft. */
export function releaseImages(html: string): string {
  return html.replace(TAG, tag => {
    const original = HELD.exec(tag)
    if (!original) return tag
    return tag.replace(HELD, '').replace(/\ssrc="[^"]*"/i, () => ` src="${original[1]}"`)
  })
}
