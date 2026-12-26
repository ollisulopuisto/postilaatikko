// A mail opened in the composer and saved or sent again is the same mail.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadSource } from './fixtures/loadSource.mjs'

const { buildComposeMessage, composeMode, contentHash, openedFields, openedFrom, openedMarkdown, openedParts } = await loadSource('components/composer/composeMessage.ts')
const plain = value => JSON.parse(JSON.stringify(value))
const now = new Date('2026-12-25T10:00:00Z')

const mail = {
  from: { name: 'Me', address: 'Me@Example.test' }, identity_id: 'i1', reply_mode: 'reply-all',
  to: [{ name: 'Anna', address: 'anna@example.test' }], cc: [{ name: '', address: 'cc@example.test' }], bcc: [{ name: 'Hidden', address: 'bcc@example.test' }],
  subject: 'Re: Offer', html_body: '<p>Hi <img src="cid:p1"><img src="cid:p1"></p>', text_body: 'Hi',
  attachments: [
    { filename: 'a.txt', content_type: 'text/plain', content_base64: 'YQ==', content_id: '', inline: false },
    { filename: 'p.png', content_type: 'image/png', content_base64: 'cA==', content_id: 'p1', inline: true },
  ],
  in_reply_to: '<m1@example.test>', references: ['<m0@example.test>', '<m1@example.test>'], gmail_thread_id: 'g1',
  remind_at: '2026-12-30T07:00:00Z', request_read_receipt: true,
  sign_message: true, encrypt_message: true, pgp_sign_message: false, pgp_encrypt_message: false,
  sign_rule_off: false, encrypt_rule_off: true,
}
const flags = { requestReadReceipt: true, signMessage: true, encryptMessage: true, pgpSignMessage: false, pgpEncryptMessage: false, signRuleOff: false, encryptRuleOff: true }
const fieldsOf = message => ({ sender: { id: 'i1', name: 'Me', email: 'Me@Example.test' }, ...openedFields(message, now), ...flags })

test('every field, file and picture comes back', () => {
  const { html, files, images } = openedParts(mail)
  assert.equal(html, '<p>Hi <img src="data:image/png;base64,cA=="><img src="data:image/png;base64,cA=="></p>', 'the editor shows the picture')
  const again = buildComposeMessage(fieldsOf(mail), { html: html.replaceAll(images[0].dataUrl, `cid:${images[0].cid}`), text: 'Hi', files, images }, mail.reply_mode)
  assert.deepEqual(plain(again), mail)
})

test('an opened draft has its empty files too, and the size of each file', () => {
  const attachments = [
    { filename: 'empty.txt', content_type: 'text/plain', content: null, inline: false },
    { filename: 'one.txt', content_type: 'text/plain', content: 'YQ==', inline: false },
    { filename: 'four.txt', content_type: 'text/plain', content_base64: 'YWJjZA==', inline: false },
    { filename: 'p.png', content_type: 'image/png', content: '', content_id: 'p1', inline: true },
  ]
  const { files, images } = openedParts({ html_body: '<p>Hi</p>', attachments })
  assert.deepEqual(files.map(f => [f.filename, f.size, f.data]), [['empty.txt', 0, ''], ['one.txt', 1, 'YQ=='], ['four.txt', 4, 'YWJjZA==']])
  assert.deepEqual(images, [])
})

test('each protection has its own flag in the mail', () => {
  const parts = { html: '', text: '', files: [], images: [] }
  for (const [field, flag] of [['signMessage', 'sign_message'], ['encryptMessage', 'encrypt_message'], ['pgpSignMessage', 'pgp_sign_message'], ['pgpEncryptMessage', 'pgp_encrypt_message']]) {
    const off = { signMessage: false, encryptMessage: false, pgpSignMessage: false, pgpEncryptMessage: false }
    const built = buildComposeMessage({ ...fieldsOf(mail), ...off, [field]: true }, parts, '')
    assert.deepEqual(['sign_message', 'encrypt_message', 'pgp_sign_message', 'pgp_encrypt_message'].filter(name => built[name]), [flag])
  }
})

test('a stored mode wins, a guessed one is shown but never stored', () => {
  const many = { in_reply_to: '<m>', to: [{ address: 'a@x.test' }, { address: 'b@x.test' }] }
  for (const [message, mode] of [
    [null, 'new'], [{}, 'new'], [{ subject: 'Fwd: x' }, 'forward'], [{ in_reply_to: '<m>', to: [{}] }, 'reply'], [many, 'reply-all'],
    [{ in_reply_to: '<m>', to: [{}], cc: [{}] }, 'reply-all'], [{ ...many, reply_mode: 'reply' }, 'reply'], [{ ...many, reply_mode: 'odd' }, 'reply-all'],
  ]) assert.equal(composeMode(message), mode, JSON.stringify(message))
  const parts = { html: '', text: '', files: [], images: [] }
  assert.equal(buildComposeMessage(fieldsOf(many), parts, undefined).reply_mode, '')
  assert.equal(buildComposeMessage(fieldsOf(many), parts, 'reply').reply_mode, 'reply')
})

test('a mailto link with text only is shown as text, never as HTML, and keeps cc and bcc', () => {
  const body = 'Sent from Postilaatikko via a mailto link\n<img src="https://evil.example" onerror="alert(1)"><script>evil()</script>'
  const message = { to: [{ address: 'to@example.com' }], cc: [{ address: 'cc@example.com' }], bcc: [{ address: 'bcc@example.com' }], subject: 'test', text_body: body, html_body: '' }
  const { html } = openedParts(message)
  assert.match(html, /^<p>Sent from Postilaatikko via a mailto link<br>&lt;img src=/)
  assert.ok(!html.includes('<img')); assert.ok(!html.includes('<script'))
  const { to, cc, bcc } = openedFields(message)
  assert.deepEqual([to, cc, bcc].map(list => list.map(a => a.address)), [['to@example.com'], ['cc@example.com'], ['bcc@example.com']])
  assert.equal(openedMarkdown(message, false), body)
})

test('an existing HTML body stays authoritative', () => {
  assert.equal(openedParts({ html_body: '<p>rich</p>', text_body: 'plain' }).html, '<p>rich</p>')
})

// Markdown composer (owner 2026-12-05): a reply quotes the original converted
// from its HTML; a draft reopens with its saved Markdown text.
test('Markdown quotes a reply from its HTML and reopens a draft from its text', () => {
  const reply = { subject: 'Re: x', html_body: '<blockquote><p>vanha <b>viesti</b></p></blockquote>', text_body: '> vanha' }
  assert.equal(openedMarkdown(reply, false), '\n\n> vanha **viesti**', 'a line to write on')
  assert.equal(openedMarkdown({ ...reply, html_body: '' }, false), '\n\n> vanha')
  assert.equal(openedMarkdown({ ...reply, html_body: '', text_body: '\n\n> vanha' }, false), '\n\n> vanha')
  assert.equal(openedMarkdown({ subject: 'luonnos', html_body: '<p>x</p>', text_body: '**luonnos**' }, true), '**luonnos**')
})

test('an address may be called email, and a past reminder is dropped', () => {
  assert.equal(openedFields({ to: [{ email: 'a@x.test' }] }).to[0].address, 'a@x.test')
  assert.equal(openedFrom({ from: { email: 'A@X.test' } }), 'a@x.test')
  assert.equal(openedFields({ ...mail, remind_at: '2026-12-24T07:00:00Z' }, now).remindAt, '')
})

test('the hash changes with everything that is saved, and with nothing else', () => {
  const fields = fieldsOf(mail), text = { body: '<p>Hi</p>', isMarkdown: false, attachmentRevision: 1 }
  const hash = contentHash(fields, text)
  assert.equal(contentHash(fieldsOf(mail), { ...text }), hash)
  assert.equal(contentHash({ ...fields, to: [{ name: ' Anna', address: 'anna@example.test ' }] }, text), hash, 'spaces around an address')
  const changes = {
    sender: { ...fields.sender, id: 'i2' }, to: [], cc: [], bcc: [], subject: 'x', inReplyTo: '', references: [], gmailThreadId: '', remindAt: '',
    requestReadReceipt: false, signMessage: false, encryptMessage: false, pgpSignMessage: true, pgpEncryptMessage: true, signRuleOff: true, encryptRuleOff: false,
  }
  assert.deepEqual(Object.keys(changes).sort(), Object.keys(fields).sort(), 'a new field needs a line here')
  for (const [name, value] of Object.entries(changes)) assert.notEqual(contentHash({ ...fields, [name]: value }, text), hash, name)
  for (const change of [{ body: '' }, { isMarkdown: true }, { attachmentRevision: 2 }]) assert.notEqual(contentHash(fields, { ...text, ...change }), hash, JSON.stringify(change))
})
