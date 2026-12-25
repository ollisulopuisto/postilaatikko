// Remote content in mail (images, CSS backgrounds) doubles as tracking. The
// reader and the printout block it the same way until the user allows it.

// Handles all quote styles: raw ' or ", decimal &#39;/&#34;, hex &#x27;/&#x22;, named &apos;/&quot;
const CSS_QUOTE = `(?:['"]|&#(?:39|x27|34|x22);|&(?:apos|quot);)?`
const CSS_REMOTE_URL_PATTERN = `url\\(\\s*${CSS_QUOTE}\\s*https?://[^)]*?${CSS_QUOTE}\\s*\\)`
const CSS_REMOTE_URL_GLOBAL_RE = new RegExp(CSS_REMOTE_URL_PATTERN, 'gi')
const BLOCK_IMG_RE = /(<img[^>]*\s)src=["'](https?:\/\/[^"']+)["']([^>]*>)/gi
const BG_ATTR_GLOBAL_RE = /\bbackground\s*=\s*["'](https?:\/\/[^"']+)["']/gi

export const BLOCKED_IMAGE_PLACEHOLDER = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='100' height='60' viewBox='0 0 100 60'%3E%3Crect fill='%23e5e7eb' width='100' height='60'/%3E%3Ctext x='50' y='35' text-anchor='middle' fill='%239ca3af' font-size='10' font-family='sans-serif'%3EImage blocked%3C/text%3E%3C/svg%3E`

/** Replace remote images and CSS/attribute backgrounds; data: and cid: stay. */
export function blockRemoteImages(html: string): string {
  BLOCK_IMG_RE.lastIndex = 0
  let out = html.replace(BLOCK_IMG_RE, (_match, before, src, after) =>
    `${before}src="${BLOCKED_IMAGE_PLACEHOLDER}" data-blocked-src="${encodeURIComponent(src)}"${after}`)
  CSS_REMOTE_URL_GLOBAL_RE.lastIndex = 0
  out = out.replace(CSS_REMOTE_URL_GLOBAL_RE, 'url()')
  BG_ATTR_GLOBAL_RE.lastIndex = 0
  out = out.replace(BG_ATTR_GLOBAL_RE, 'background=""')
  return out
}

const REMOTE_IMG_RE = /<img[^>]+src=["'](https?:\/\/[^"']+)["']/i
const CSS_REMOTE_URL_RE = new RegExp(CSS_REMOTE_URL_PATTERN, 'i')
const BG_ATTR_RE = /\bbackground\s*=\s*["'](https?:\/\/[^"']+)["']/i

/** Whether the mail would load something remote: then the reader offers to. */
export function hasRemoteImages(html: string): boolean {
  if (!html) return false
  return REMOTE_IMG_RE.test(html) || CSS_REMOTE_URL_RE.test(html) || BG_ATTR_RE.test(html)
}

const CID_IMG_RE = /src=["']cid:([^"']+)["']/gi

/** Show a placeholder for images attached to the mail until they are loaded. */
export function placeholdCidImages(html: string, placeholder: string): string {
  if (!html) return html
  return html.replace(CID_IMG_RE, (_match, contentId) => `src="${placeholder}" data-cid="${contentId}"`)
}
