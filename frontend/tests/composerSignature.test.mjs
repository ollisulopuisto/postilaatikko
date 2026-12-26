// Putting a signature into a mail that is already being written.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadSource } from './fixtures/loadSource.mjs'

// Enough of a browser to read the words of these short texts.
globalThis.DOMParser ??= class { parseFromString(html) { return { body: { textContent: html.split('<').map(part => part.slice(part.indexOf('>') + 1)).join(''), querySelectorAll: () => [] } } } }

const { hasSignatureMarker, htmlSignatureIsUntouched, insertSignatureIntoContent, isSignatureSettled, markUnsigned, removeSignatureFromContent, withoutUnsignedMark } = await loadSource('components/composer/composerSignature.ts')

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

for (const [kind, quote] of Object.entries({ ...quotes, 'forward in one paragraph': '<p>---------- Forwarded message ----------<br>From: Anna</p><p></p><p>Hello</p><blockquote><p>older</p></blockquote>', 'long name': '<p>On Monday, "Anna &lt;b&gt;" <a href="mailto:a@example.test">a@example.test</a> wrote:<br></p><blockquote><p>Hello</p></blockquote>' })) {
  test(`our signature above a quote can be taken out and replaced (${kind})`, () => {
    for (const written of ['<p>Hi</p>', '<p></p>']) {
      const signed = insertSignatureIntoContent(written + quote, SIGNATURE, 'reply', 'above')
      assert.ok(htmlSignatureIsUntouched(signed, 'Regards'))
      const bare = removeSignatureFromContent(signed)
      assert.ok(bare.endsWith(quote) && bare.startsWith(written) && !bare.includes('Regards'), bare)
      assert.equal(insertSignatureIntoContent(bare, SIGNATURE, 'reply', 'above'), signed)
      assert.ok(!htmlSignatureIsUntouched(signed.replace('Regards', 'Regards and thanks'), 'Regards'))
      assert.ok(!htmlSignatureIsUntouched(signed.replace(`${SIGNATURE}<p></p>`, `${SIGNATURE}<p>PS. Bye</p>`), 'Regards'), 'the text after it belongs to the writer')
    }
  })
}

test('without a quote, or below it, the signature goes last', () => {
  assert.equal(insertSignatureIntoContent('<p></p>', SIGNATURE, 'new'), `<p></p><p></p>${SIGNATURE}`)
  assert.equal(insertSignatureIntoContent('<p>Hi</p>', SIGNATURE, 'new'), `<p>Hi</p><p></p>${SIGNATURE}`)
  assert.equal(insertSignatureIntoContent(`<p>Hi</p>${quotes.reply}`, SIGNATURE, 'reply', 'below'), `<p>Hi</p>${quotes.reply}<p></p>${SIGNATURE}`)
})

test('a saved draft can say that its writer wants no signature, and opens as it was written', () => {
  const visible = text => text.replace(/[\u200B\u200C]/g, '')
  for (const [html, text] of [
    ['<p style="margin:0">Hi</p><p>there</p>', 'Hi\n\nthere'],
    ['<ul><li><p>one</p></li></ul>', '- one'],
    ['<pre><code>x</code></pre>', '```\nx\n```'],
    ['', ''],
  ]) {
    assert.equal(isSignatureSettled({ html_body: html, text_body: text }), false)
    const draft = { html_body: html, text_body: text }
    markUnsigned(draft)
    // Either editor can open the draft, so both texts say it.
    assert.ok(isSignatureSettled({ html_body: draft.html_body }) && isSignatureSettled({ text_body: draft.text_body }))
    assert.deepEqual([visible(draft.html_body), visible(draft.text_body)], [html, text])
    assert.ok(!hasSignatureMarker(draft.html_body + draft.text_body), 'not taken for a signature')
    assert.deepEqual([withoutUnsignedMark(draft.html_body), withoutUnsignedMark(draft.text_body)], [html, text])
  }
})
