// Markdown composer (owner 2026-12-05): replies and forwards quote the original
// as Markdown, converted from its HTML with turndown. Images are left out (a
// quoted data: image would bury the message); links, emphasis and lists stay.
import TurndownService from 'turndown'

const turndown = new TurndownService({
  headingStyle: 'atx',
  bulletListMarker: '-',
  codeBlockStyle: 'fenced',
  emDelimiter: '*',
  strongDelimiter: '**',
})
turndown.remove(['style', 'script', 'head', 'title', 'meta'])
turndown.addRule('noImages', { filter: 'img', replacement: () => '' })

export function htmlToMarkdown(html: string): string {
  return turndown.turndown(html).replace(/\n{3,}/g, '\n\n').trim()
}

// The composer's editor: HTML only when chosen; everything else (unset, the
// old plain-text choice, markdown) is the Markdown composer.
export function effectiveComposerFormat(raw: string | null | undefined): 'markdown' | 'rich' {
  return raw === 'rich' ? 'rich' : 'markdown'
}
