// Which signature stands in a Markdown mail while its sender and recipients
// change. The HTML composer needs a browser: see composerKeepsMail.browser.test.mjs.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { SignatureKeeper } = await load('components/composer/signatureKeeper.ts')
const { ComposerBody } = await load('components/composer/composerBody.svelte.ts')

const M = '\u200B\u200B\u200B'
const sender = (id, over = {}) => ({ id, signatureEnabled: true, signatureForNew: true, signatureForReply: true, signatureText: `Regards, ${id}`, ...over })
const one = sender('one')
const two = sender('two', { signatureRules: [{ id: 'r', enabled: true, recipients: ['@boss.test'], messageTypes: ['new'], signatureText: 'Yours faithfully' }] })
const unsigned = sender('none', { signatureEnabled: false })
const QUOTE = 'On Monday, Anna wrote:\n\n> Hello'

function mail(text = '', mode = 'new') {
  const body = new ComposerBody(true)
  body.markdown = text
  const about = { mode, recipients: [] }
  return { body, about, signature: new SignatureKeeper(body, () => about) }
}

test('a new mail is signed, and the signature follows the sender and the recipients', () => {
  const { body, about, signature } = mail('Hi')
  signature.start(one, false)
  assert.equal(body.markdown, `Hi\n\n${M}Regards, one`)
  signature.changeSender(two)
  assert.equal(body.markdown, `Hi\n\n${M}Regards, two`)
  about.recipients = [{ address: 'x@boss.test' }]
  signature.update(two)
  assert.equal(body.markdown, `Hi\n\n${M}Yours faithfully`)
  signature.changeSender(unsigned)
  assert.equal(body.markdown.trim(), 'Hi')
  signature.changeSender(one)
  assert.equal(body.markdown, `Hi\n\n${M}Regards, one`)
})

test('nothing changes while the sender and the recipients are the same', () => {
  const { body, about, signature } = mail('Hi')
  about.recipients = [{ address: 'a@example.test' }, { address: 'b@example.test' }]
  signature.start(one, false)
  body.markdown = 'Hi, and the signature is gone'
  about.recipients = [{ address: ' B@example.test ' }, { address: 'a@example.test' }]
  signature.update(one)
  assert.equal(body.markdown, 'Hi, and the signature is gone')
})

test('an answer is signed above the quote, also when the quote has a marked signature', () => {
  const quote = `${QUOTE}\n\n${M}Regards, Anna`
  const { body, signature } = mail(`Thanks\n\n${quote}`, 'reply')
  signature.start(one, false)
  assert.equal(body.markdown, `Thanks\n\n${M}Regards, one\n\n${quote}`)
  signature.changeSender(two)
  assert.equal(body.markdown, `Thanks\n\n${M}Regards, two\n\n${quote}`.replace(/\n{3,}/g, '\n\n'))
})

for (const [what, edit] of [['edited', text => text.replace('one', 'one and thanks')], ['removed', () => 'Hi']]) {
  test(`a signature the writer ${what} is left as it is`, () => {
    const { body, about, signature } = mail('Hi')
    signature.start(one, false)
    body.markdown = edit(body.markdown)
    const theirs = body.markdown
    about.recipients = [{ address: 'x@boss.test' }]
    signature.update(one)
    signature.changeSender(two)
    about.recipients = []
    signature.update(two)
    assert.equal(body.markdown, theirs)
  })
}

test('a saved draft that has a signature gets no other, wherever it stands', () => {
  for (const text of [`Hi\n\n${M}Old`, `Hi\n\n${QUOTE}\n\n${M}Old`, `Hi\n\n${M}Regards, one`]) {
    const { body, signature } = mail(text, 'reply')
    signature.start(one, true)
    signature.changeSender(two)
    assert.equal(body.markdown, text)
  }
})

test('a sender picked before the composer had started has signed the mail already', () => {
  const { body, signature } = mail('Hi')
  signature.changeSender(one)
  signature.start(one, false)
  assert.equal(body.markdown, `Hi\n\n${M}Regards, one`)
  signature.changeSender(two)
  assert.equal(body.markdown, `Hi\n\n${M}Regards, two`)
})

test('a signature that the writer took out counts as removed, and one that never was does not', () => {
  const { body, signature } = mail('Hi')
  signature.start(one, false)
  assert.equal(signature.isRemoved, false)
  const signed = body.markdown
  body.markdown = 'Hi'
  assert.equal(signature.isRemoved, true)
  signature.changeSender(two)
  assert.equal(signature.isRemoved, true)
  body.markdown = signed
  assert.equal(signature.isRemoved, false, 'undo brought it back')

  const plain = mail('Hi')
  plain.signature.start(unsigned, false)
  assert.equal(plain.signature.isRemoved, false)
  plain.signature.changeSender(one)
  assert.equal(plain.body.markdown, `Hi\n\n${M}Regards, one`)
})

test('a draft whose signature was removed is not signed again, and one from elsewhere is', () => {
  const removed = mail('Hi')
  removed.signature.start(one, true, true)
  removed.about.recipients = [{ address: 'x@boss.test' }]
  removed.signature.update(one)
  removed.signature.changeSender(two)
  assert.equal(removed.body.markdown, 'Hi')
  assert.equal(removed.signature.isRemoved, true, 'also the next time')

  const elsewhere = mail('Hi')
  elsewhere.signature.start(one, true, false)
  assert.equal(elsewhere.body.markdown, `Hi\n\n${M}Regards, one`)
})
