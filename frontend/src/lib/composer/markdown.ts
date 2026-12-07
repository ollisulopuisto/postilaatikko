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

// Inline styles, because many mail clients drop <style> blocks. Owner
// 2026-12-07: readable size and line spacing, a blank line between paragraphs.
const FONT = "-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif"
const BLOCK_STYLES: Record<string, string> = {
  p: 'margin:0 0 1em',
  ul: 'margin:0 0 1em;padding-left:1.5em',
  ol: 'margin:0 0 1em;padding-left:1.5em',
  li: 'margin:0 0 0.25em',
  blockquote: 'margin:0 0 1em;padding:0 0 0 0.75em;border-left:3px solid #d0d7de;color:#57606a',
  h1: 'margin:0 0 0.5em;font-size:1.5em;line-height:1.25',
  h2: 'margin:0 0 0.5em;font-size:1.3em;line-height:1.25',
  h3: 'margin:0 0 0.5em;font-size:1.15em;line-height:1.25',
  pre: 'margin:0 0 1em;padding:0.75em;background:#f6f8fa;border-radius:6px;overflow:auto;font-size:13px;line-height:1.45',
  hr: 'margin:1em 0;border:0;border-top:1px solid #d0d7de',
}

/** Wrap rendered Markdown in email-safe inline styles. */
export function styleMarkdownEmail(html: string): string {
  const styled = html
    .replace(/<(p|ul|ol|li|blockquote|h1|h2|h3|pre|hr)(?=[\s>/])/g, (tag, name: string) => `${tag} style="${BLOCK_STYLES[name]}"`)
    .replace(/<code>/g, '<code style="font-size:0.9em;background:#f6f8fa;padding:0.1em 0.3em;border-radius:4px">')
    // Code inside <pre> keeps the block's look.
    .replace(/(<pre [^>]*>)<code style="[^"]*">/g, '$1<code>')
    .replace(/\n(?=<|$)/g, '')
  return `<div style="font-family:${FONT};font-size:15px;line-height:1.5">${styled}</div>`
}
