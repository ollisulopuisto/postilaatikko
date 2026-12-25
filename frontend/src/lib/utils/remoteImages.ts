// Remote content in mail (images, CSS backgrounds) doubles as tracking. The
// reader and the printout block it the same way until the user allows it.

// Handles all quote styles: raw ' or ", decimal &#39;/&#34;, hex &#x27;/&#x22;, named &apos;/&quot;
const CSS_QUOTE = `(?:['"]|&#(?:39|x27|34|x22);|&(?:apos|quot);)?`
// A browser also takes "https:host" and "http:/host" for a whole address.
const CSS_REMOTE_URL_PATTERN = `url\\(\\s*${CSS_QUOTE}\\s*https?:[^)]*?${CSS_QUOTE}\\s*\\)`
const CSS_REMOTE_URL_GLOBAL_RE = new RegExp(CSS_REMOTE_URL_PATTERN, 'gi')
// Only what is inside the mail stays, however the rest is written.
const BLOCK_IMG_RE = /(<img[^>]*\s)src=["'](?!\s*(?:data|cid):)([^"']+)["']([^>]*>)/gi
const BG_ATTR_GLOBAL_RE = /\bbackground\s*=\s*["'](?!\s*(?:data|cid):)[^"']+["']/gi
const STYLE_ATTR_RE = /\sstyle\s*=\s*(?:"([^"]*)"|'([^']*)')/gi

/** Whether a style loads something that is not in the mail itself. */
function loadsFromOutside(style: string): boolean {
  if (!style.includes('(')) return false
  const css = style
    .replace(/&(?:#0*39|#x0*27|apos|#0*34|#x0*22|quot);/gi, "'")
    .replace(/\\(?:([0-9a-f]{1,6})\s?|(.))/gi, (_escape, hex, char) =>
      hex ? String.fromCodePoint(Math.min(parseInt(hex, 16), 0x10ffff)) : char)
  return /image-set\(|cross-fade\(|\b(?:image|src)\(|url\(\s*['"]?\s*(?!['"\s)#]|data:|cid:)/i.test(css)
}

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
  // Any other way of naming an outside picture is rare: the whole style goes.
  return out.replace(STYLE_ATTR_RE, (attribute, double, single) => loadsFromOutside(double ?? single) ? '' : attribute)
}

const REMOTE_IMG_RE = /<img[^>]+src=["'](\s*https?:[^"']+)["']/i
const CSS_REMOTE_URL_RE = new RegExp(CSS_REMOTE_URL_PATTERN, 'i')
const BG_ATTR_RE = /\bbackground\s*=\s*["'](\s*https?:[^"']+)["']/i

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
