// What the spellcheckers see in the Markdown composer (phase 2): paragraphs
// with Markdown syntax replaced by spaces of the same length, so every word
// keeps its document position. Markers, link addresses, code and quoted text
// (a reply's original message) are never checked.
import { GFM, parser as baseParser } from '@lezer/markdown'
import type { SyntaxNode } from '@lezer/common'

const parser = baseParser.configure(GFM)

export interface MaskedParagraph {
  from: number // document offset of text[0]
  text: string
}

// Removed entirely (replaced by spaces).
const MASK = new Set([
  'EmphasisMark', 'HeaderMark', 'StrikethroughMark', 'CodeMark', 'InlineCode',
  'LinkMark', 'URL', 'LinkTitle', 'LinkLabel', 'ListMark', 'Escape', 'HTMLTag',
  'Image', 'Autolink', 'TaskMarker', 'Comment',
])
// Blocks whose text is never checked.
const SKIP = new Set(['Blockquote', 'FencedCode', 'CodeBlock', 'HTMLBlock', 'Table', 'CommentBlock', 'ProcessingInstructionBlock'])
const UNITS = /^(Paragraph|ATXHeading\d|SetextHeading\d)$/

function masked(doc: string, from: number, to: number, node: SyntaxNode): string {
  const chars = doc.slice(from, to).split('')
  const cursor = node.cursor()
  const walk = () => {
    do {
      if (cursor.from >= to || cursor.to <= from) continue
      if (MASK.has(cursor.name)) {
        for (let i = Math.max(cursor.from, from); i < Math.min(cursor.to, to); i++) {
          if (chars[i - from] !== '\n') chars[i - from] = ' '
        }
        continue
      }
      if (cursor.firstChild()) {
        walk()
        cursor.parent()
      }
    } while (cursor.nextSibling())
  }
  if (cursor.firstChild()) {
    walk()
  }
  return chars.join('')
}

export function maskedParagraphs(doc: string): MaskedParagraph[] {
  const tree = parser.parse(doc)
  const out: MaskedParagraph[] = []
  tree.iterate({
    enter: ref => {
      if (SKIP.has(ref.name)) return false
      if (!UNITS.test(ref.name)) return
      const node = ref.node
      // A list item's first paragraph starts at its marker, so the marker
      // (masked) keeps the paragraph aligned with the line.
      let from = node.from
      const item = node.parent
      if (node.name === 'Paragraph' && item?.name === 'ListItem' && item.firstChild?.name === 'ListMark' && item.firstChild.nextSibling?.from === node.from) {
        from = item.from
        out.push({ from, text: masked(doc, from, node.to, item) })
        return false
      }
      out.push({ from, text: masked(doc, from, node.to, node) })
      return false
    },
  })
  return out
}
