// Owner 2026-12-07, looking at a sent reply in Gmail: "better line spacing,
// better font size, put an empty line between paragraphs ... clean it up".
// Markdown mail went out through the rich editor's styler, which zeroes every
// paragraph margin and sets line-height 1.25 with no font.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const bundled = await build({ entryPoints: [new URL('../src/lib/composer/markdown.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { renderMarkdownEmail, styleMarkdownEmail } = await import(`data:text/javascript;base64,${Buffer.from(bundled.outputFiles[0].text).toString('base64')}`)
const html = styleMarkdownEmail(renderMarkdownEmail('Moro!\n\nEnsimmäinen kappale\nja sen toinen rivi.\n\n- yksi\n- kaksi\n\n> lainaus\n\n## Otsikko'))

test('the message sets a readable font, size and line spacing', () => {
  const wrapper = html.match(/^<div style="([^"]*)">/)
  assert.ok(wrapper, html)
  assert.match(wrapper[1], /font-family:[^;]*sans-serif/)
  assert.match(wrapper[1], /font-size:15px/)
  assert.match(wrapper[1], /line-height:1\.5/)
})

test('paragraphs are a blank line apart; single newlines stay line breaks', () => {
  assert.match(html, /<p style="margin:0 0 1em">Moro!<\/p>/)
  assert.match(html, /<p style="margin:0 0 1em">Ensimmäinen kappale<br>ja sen toinen rivi\.<\/p>/)
  assert.doesNotMatch(html, /margin:0"/)
})

test('lists, quotes and headings get spacing of their own', () => {
  assert.match(html, /<ul style="[^"]*margin:0 0 1em[^"]*padding-left:/)
  assert.match(html, /<blockquote style="[^"]*border-left:/)
  assert.match(html, /<h2 style="[^"]*margin:/)
})

test('the composer styles Markdown mail with it, not the rich-text styler', async () => {
  const composer = await readFile(new URL('../src/lib/components/composer/Composer.svelte', import.meta.url), 'utf8')
  assert.match(composer, /if \(isMarkdownMode\) \{[^}]*htmlContent = styleMarkdownEmail\(renderMarkdownEmail\(/)
})

test('inline code is styled even before a code block; block code is not', () => {
  const out = styleMarkdownEmail(renderMarkdownEmail('Aja `npm ci` ensin.\n\n```\nnpm test\n```'))
  assert.match(out, /<code style="[^"]*background[^"]*">npm ci<\/code>/)
  assert.match(out, /<pre style="[^"]*"><code>npm test/)
})
