// Markdown messages (owner 2026-12-05): the plain-text part is the Markdown as
// written, the HTML part is rendered here. Raw HTML in the source is escaped,
// never passed on, and only http(s)/mailto links survive.
import { Marked, type Tokens } from 'marked'

const SAFE_LINK = /^(https?:|mailto:)/i

function escapeHtml(text: string): string {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

const marked = new Marked({
  gfm: true,
  breaks: true, // a single newline is a line break, as people write email
})

marked.use({
  renderer: {
    // Raw HTML blocks and inline tags are shown as text.
    html(token: Tokens.HTML | Tokens.Tag) {
      return escapeHtml(token.text)
    },
    link(token: Tokens.Link) {
      const text = this.parser.parseInline(token.tokens)
      if (!SAFE_LINK.test(token.href.trim())) return text
      const title = token.title ? ` title="${escapeHtml(token.title)}"` : ''
      return `<a href="${escapeHtml(token.href.trim())}"${title}>${text}</a>`
    },
    image(token: Tokens.Image) {
      // Remote images are tracking pixels in email; show the alt text instead.
      return escapeHtml(token.text || '')
    },
  },
})

export function renderMarkdownEmail(source: string): string {
  // Signature markers (zero-width spaces) belong to the plain editor only.
  const clean = source.replace(/\u200B/g, '')
  return marked.parse(clean, { async: false }) as string
}
