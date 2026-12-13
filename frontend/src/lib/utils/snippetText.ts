/**
 * The list preview of a message, entities already decoded. Some senders'
 * plain-text part is Markdown, so links, images, headings, emphasis and code markers are reduced to their
 * text. The stored snippet is cut at 200 characters, so a link may be cut
 * mid-URL. Ordinary text ("5 * 3", "#4521", "snake_case") is left alone.
 */
export function snippetText(value: string | undefined): string {
  if (!value) return ''
  return value
    .replace(/!\[[^\]]*\]\([^)]*(\)|$)\s*/g, '')
    .replace(/\[([^\]]+)\]\([^)]*(\)|$)/g, '$1')
    .replace(/<(https?:\/\/[^>\s]+)>/g, '$1')
    .replace(/(^|\s)#{1,6}\s+/g, '$1')
    .replace(/\*\*([^*]+)\*\*|__([^_]+)__/g, (_, a, b) => a ?? b)
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\s{2,}/g, ' ')
    .trim()
}
