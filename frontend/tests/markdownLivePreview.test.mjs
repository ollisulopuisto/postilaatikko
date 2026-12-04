// Markdown composer, Obsidian-style live preview (owner 2026-12-05): Markdown
// renders as you write; its markers show again only where the cursor is.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { build } from 'esbuild'

const bundled = await build({
  entryPoints: [new URL('../src/lib/composer/markdownEditor/livePreview.ts', import.meta.url).pathname],
  bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'],
})
const { previewFor, stateFor } = await import(`data:text/javascript;base64,${Buffer.from(bundled.outputFiles[0].text).toString('base64')}`)

const hiddenText = (doc, preview) => preview.hidden.map(([from, to]) => doc.slice(from, to))
const marked = (doc, preview, cls) => preview.marks.filter(m => m.class === cls).map(m => doc.slice(m.from, m.to))

test('bold renders and its markers hide when the cursor is elsewhere', () => {
  const doc = 'Tämä on **lihava** sana.'
  const away = previewFor(stateFor(doc, doc.length))
  assert.deepEqual(hiddenText(doc, away), ['**', '**'])
  assert.deepEqual(marked(doc, away, 'cm-md-strong'), ['**lihava**'])
  // Cursor inside the bold text: its markers are shown, still styled.
  const inside = previewFor(stateFor(doc, doc.indexOf('lihava') + 2))
  assert.deepEqual(hiddenText(doc, inside), [])
  assert.deepEqual(marked(doc, inside, 'cm-md-strong'), ['**lihava**'])
})

test('italic, strikethrough and inline code', () => {
  const doc = '*kursiivi* ~~poistettu~~ `koodi`\n'
  const p = previewFor(stateFor(doc, doc.length))
  assert.deepEqual(hiddenText(doc, p), ['*', '*', '~~', '~~', '`', '`'])
  assert.deepEqual(marked(doc, p, 'cm-md-em'), ['*kursiivi*'])
  assert.deepEqual(marked(doc, p, 'cm-md-strike'), ['~~poistettu~~'])
  assert.deepEqual(marked(doc, p, 'cm-md-code'), ['`koodi`'])
})

test('a heading hides "# " away from its line and styles the line', () => {
  const doc = '# Otsikko\nteksti'
  const p = previewFor(stateFor(doc, doc.length))
  assert.deepEqual(hiddenText(doc, p), ['# '])
  assert.deepEqual(p.lines, [{ pos: 0, class: 'cm-md-h1' }])
  // On the heading line the marker shows.
  assert.deepEqual(hiddenText(doc, previewFor(stateFor(doc, 3))), [])
})

test('a link shows only its text away from the cursor', () => {
  const doc = 'Katso [sivu](https://example.test) nyt'
  const p = previewFor(stateFor(doc, doc.length))
  assert.deepEqual(hiddenText(doc, p), ['[', '](https://example.test)'])
  assert.deepEqual(marked(doc, p, 'cm-md-link'), ['sivu'])
})

test('a quote hides "> " and is styled as a quote; list markers stay', () => {
  const doc = '> lainaus\n- yksi\n- kaksi\nloppu'
  const p = previewFor(stateFor(doc, doc.length))
  assert.deepEqual(hiddenText(doc, p), ['> '])
  assert.ok(p.lines.some(l => l.class === 'cm-md-quote' && l.pos === 0))
  assert.deepEqual(marked(doc, p, 'cm-md-list-mark'), ['-', '-'])
})

test('a selection spanning a construct reveals its markers', () => {
  const doc = 'a **b** c'
  assert.deepEqual(hiddenText(doc, previewFor(stateFor(doc, 0, doc.length))), [])
})
