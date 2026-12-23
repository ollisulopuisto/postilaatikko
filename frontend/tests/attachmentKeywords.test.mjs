// The composer asks "did you forget the attachment?" when the text speaks of one.
// The words must be found whole, in any case and with either apostrophe.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { textMentionsAttachment } from '../src/lib/components/composer/composerUtils.ts'

for (const [text, want] of [
  ['Please find attached the file.', true],
  ['See attached report for details.', true],
  ['I have attached the document you requested.', true],
  ["I've attached the invoice.", true],
  ['I\u2019ve attached the invoice.', true],
  ['The file is enclosed in this message.', true],
  ['Check out the attachment.', true],
  ['Multiple attachments are included.', true],
  ['PLEASE FIND ATTACHED in capitals.', true],
  ['Several lines\nplease find attached\nin the middle.', true],
  ['', false],
  ['   ', false],
  ['Hello world!', false],
  ['The box was unattached.', false],
  ['A nonattachment is a word too.', false],
  ['Numbers 123456 and symbols #$%^&*.', false],
]) {
  test(`${JSON.stringify(text)} ${want ? 'speaks' : 'does not speak'} of an attachment`, () => {
    assert.equal(textMentionsAttachment(text), want)
    assert.equal(textMentionsAttachment(text), want, 'the same answer the second time')
  })
}

test('the patterns are built once, not for every key press', () => {
  const Real = globalThis.RegExp
  let built = 0
  globalThis.RegExp = class extends Real { constructor(...args) { super(...args); built++ } }
  try { for (let i = 0; i < 50; i++) textMentionsAttachment(`draft ${i}`) } finally { globalThis.RegExp = Real }
  assert.equal(built, 0)
})
