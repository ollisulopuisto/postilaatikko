// Writing in Markdown (owner 2026-12-05): the plain-text part is the Markdown
// as written; the HTML part is rendered from it. Raw HTML is never passed on.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const bundled = await build({ entryPoints: [new URL('../src/lib/composer/markdown.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { renderMarkdownEmail } = await import(`data:text/javascript;base64,${Buffer.from(bundled.outputFiles[0].text).toString('base64')}`)

test('headings, emphasis, lists, links and code render', () => {
  const html = renderMarkdownEmail('# Otsikko\n\n**lihava** ja *kursiivi*\n\n- yksi\n- kaksi\n\n[linkki](https://example.test) ja `koodi`')
  assert.match(html, /<h1[^>]*>Otsikko<\/h1>/)
  assert.match(html, /<strong>lihava<\/strong>/)
  assert.match(html, /<em>kursiivi<\/em>/)
  assert.match(html, /<li>yksi<\/li>/)
  assert.match(html, /<a href="https:\/\/example.test">linkki<\/a>/)
  assert.match(html, /<code>koodi<\/code>/)
})

test('single line breaks are kept, as in an email', () => {
  assert.match(renderMarkdownEmail('Terveisin\nOlli'), /Terveisin<br>\s*Olli/)
})

test('a quoted reply ("> ") becomes a blockquote', () => {
  assert.match(renderMarkdownEmail('Kiitos!\n\n> Alkuperäinen viesti'), /<blockquote>[\s\S]*Alkuperäinen viesti[\s\S]*<\/blockquote>/)
})

test('raw HTML is shown as text, never passed to the recipient', () => {
  const html = renderMarkdownEmail('<script>alert(1)</script> <img src="https://evil.test/x"> <b onclick="x()">b</b>')
  // Escaped text may still read onclick=&quot;…; no real tag or attribute survives.
  assert.doesNotMatch(html, /<script|<img|<b |onclick="/)
  assert.match(html, /&lt;script&gt;/)
})

test('unsafe link targets are dropped', () => {
  const html = renderMarkdownEmail('[klikkaa](javascript:alert(1)) [data](data:text/html,x)')
  assert.doesNotMatch(html, /href="javascript:|href="data:/)
})

test('signature markers do not reach the HTML part', () => {
  assert.doesNotMatch(renderMarkdownEmail('Hei\n\n\u200B\u200B\u200B-- \nOlli'), /\u200B/)
})

test('the composer offers Markdown and sends source + rendered HTML', async () => {
  const composer = await read('../src/lib/components/composer/Composer.svelte')
  assert.match(composer, /renderMarkdownEmail\(/)
  assert.match(composer, /isMarkdownMode/)
  const settings = await read('../src/lib/stores/settings.svelte.ts')
  assert.match(settings, /'rich' \| 'plain' \| 'markdown'/)
})
