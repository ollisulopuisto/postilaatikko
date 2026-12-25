// Putting a signature into a mail that is already being written.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { build } from 'esbuild'

const out = await build({ entryPoints: [new URL('../src/lib/components/composer/composerSignature.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { insertSignatureIntoContent } = await import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)

const SIGNATURE = '<p>\u200B\u200B\u200BRegards</p>'
const quotes = {
  reply: '<p>On Monday, Anna wrote:</p><blockquote><p>Hello</p></blockquote>',
  forward: '<p>---------- Forwarded message ----------</p><p>Hello</p>',
  'bare quote': '<blockquote><p>Hello</p></blockquote>',
}

for (const [kind, quote] of Object.entries(quotes)) {
  test(`what is written above the quote stays there when the signature comes (${kind})`, () => {
    for (const written of ['<p>Hi</p>', '<p>Hi</p><p></p>', '<p></p><p><img src="data:x"></p>', '<ul><li><p>one</p></li></ul>']) {
      const kept = written.replace(/(<p><\/p>)+$/, '')
      assert.equal(insertSignatureIntoContent(written + quote, SIGNATURE, 'reply', 'above'), `${kept}<p></p>${SIGNATURE}<p></p><p></p>${quote}`)
    }
  })
  test(`an untouched mail gets two lines to write on (${kind})`, () => {
    for (const blank of ['', '<p></p>', '<p></p><p><br></p>']) {
      assert.equal(insertSignatureIntoContent(blank + quote, SIGNATURE, 'reply', 'above'), `<p></p><p></p>${SIGNATURE}<p></p><p></p>${quote}`)
    }
  })
}

test('without a quote, or below it, the signature goes last', () => {
  assert.equal(insertSignatureIntoContent('<p></p>', SIGNATURE, 'new'), `<p></p><p></p>${SIGNATURE}`)
  assert.equal(insertSignatureIntoContent('<p>Hi</p>', SIGNATURE, 'new'), `<p>Hi</p><p></p>${SIGNATURE}`)
  assert.equal(insertSignatureIntoContent(`<p>Hi</p>${quotes.reply}`, SIGNATURE, 'reply', 'below'), `<p>Hi</p>${quotes.reply}<p></p>${SIGNATURE}`)
})
