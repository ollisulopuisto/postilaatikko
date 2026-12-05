// Markdown composer by default (owner 2026-12-05): HTML is the second choice,
// chosen in Settings only; replies quote the original as Markdown.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const read = path => readFile(new URL(path, import.meta.url), 'utf8')
async function load(rel) {
  const out = await build({ entryPoints: [new URL(rel, import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'] })
  return import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)
}
const { htmlToMarkdown, effectiveComposerFormat } = await load('../src/lib/composer/htmlToMarkdown.ts')

test('the editor is Markdown unless HTML was chosen; the old plain choice is Markdown', () => {
  assert.equal(effectiveComposerFormat(''), 'markdown')
  assert.equal(effectiveComposerFormat(undefined), 'markdown')
  assert.equal(effectiveComposerFormat('plain'), 'markdown')
  assert.equal(effectiveComposerFormat('markdown'), 'markdown')
  assert.equal(effectiveComposerFormat('rich'), 'rich')
})

test('a quoted original keeps links, emphasis and lists as Markdown; images are left out', () => {
  const md = htmlToMarkdown('<p>Hei <strong>Olli</strong>, katso <a href="https://example.test">tämä</a>.</p><ul><li>yksi</li><li>kaksi</li></ul><p><img src="data:image/png;base64,AAAA" alt="kuva"></p><blockquote><p>vanha viesti</p></blockquote>')
  assert.match(md, /\*\*Olli\*\*/)
  assert.match(md, /\[tämä\]\(https:\/\/example\.test\)/)
  assert.match(md, /^-\s+yksi$/m)
  assert.match(md, /^> vanha viesti$/m)
  assert.doesNotMatch(md, /data:image|!\[/)
})

test('the composer has no format menu; Settings offers Markdown and HTML only', async () => {
  const toolbar = await read('../src/lib/components/composer/EditorToolbar.svelte')
  assert.doesNotMatch(toolbar, /onSetFormat/)
  const settings = await read('../src/lib/components/settings/ComposerTab.svelte')
  assert.doesNotMatch(settings, /value: 'plain'/)
  assert.match(settings, /value: 'markdown'/)
  assert.match(settings, /value: 'rich'/)
})
