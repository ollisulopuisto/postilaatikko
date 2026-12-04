// Spellcheck and Punakynä in the Markdown composer (phase 2): Markdown syntax
// is masked with spaces before checking, so positions stay exact and markers,
// link addresses, code and quoted text are never checked.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { build } from 'esbuild'

const bundled = await build({
  entryPoints: [new URL('../src/lib/composer/markdownEditor/masking.ts', import.meta.url).pathname],
  bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'],
})
const { maskedParagraphs } = await import(`data:text/javascript;base64,${Buffer.from(bundled.outputFiles[0].text).toString('base64')}`)

test('markers become spaces of the same length; words keep their positions', () => {
  const doc = '# Otsikko\n\nTämä on **lihava** ja *kursiivi*.'
  const paragraphs = maskedParagraphs(doc)
  assert.equal(paragraphs.length, 2)
  const [heading, body] = paragraphs
  assert.equal(heading.text, '  Otsikko')
  assert.equal(heading.from, 0)
  assert.equal(body.text, 'Tämä on   lihava   ja  kursiivi .')
  assert.equal(body.text.length, doc.length - body.from)
  // Same positions as in the document.
  assert.equal(doc.slice(body.from + body.text.indexOf('lihava'), body.from + body.text.indexOf('lihava') + 6), 'lihava')
})

test('link addresses and code are not checked; link text is', () => {
  const [p] = maskedParagraphs('Katso [sivua](https://exampel.test/virhe) ja `koodii` tästä.')
  assert.ok(p.text.includes('sivua'))
  assert.ok(!p.text.includes('exampel') && !p.text.includes('koodii'))
  assert.equal(p.text.length, 'Katso [sivua](https://exampel.test/virhe) ja `koodii` tästä.'.length)
})

test('quoted text (a reply\'s original message) is not checked', () => {
  const paragraphs = maskedParagraphs('Kiitos viestistä.\n\n> Alkuperäinen viestii tässä\n> toinen rivi')
  assert.deepEqual(paragraphs.map(p => p.text), ['Kiitos viestistä.'])
})

test('a paragraph spans lines until a blank line; list items are their own', () => {
  const paragraphs = maskedParagraphs('rivi yksi\nrivi kaksi\n\n- kohta yksi\n- kohta kaksi')
  assert.deepEqual(paragraphs.map(p => p.text), ['rivi yksi\nrivi kaksi', '  kohta yksi', '  kohta kaksi'])
})
