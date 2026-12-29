// What the composer must never lose, whichever file the code lives in: the
// text, recipients, attachments, encryption and signing of a draft and of a
// sent mail, also when saving, sending and closing overlap. Synthetic mail only.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { readFileSync } from 'node:fs'

const en = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'))
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const M = '\u200B\u200B\u200B'
const PIXEL = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

const me = { id: 'i1', accountId: 'one', email: 'me@one.test', name: 'Me One', isDefault: true, signatureEnabled: true, signatureForNew: true, signatureForReply: true, signatureHtml: '<p>Regards, One</p>' }
const alias = { ...me, id: 'i2', isDefault: false, email: 'alias@one.test', name: 'Alias', signatureHtml: '<p>Regards, Alias</p>', signatureRules: [{ id: 'r1', enabled: true, recipients: ['@boss.test'], messageTypes: ['new'], signatureHtml: '<p>Yours faithfully</p>' }] }
const other = { ...me, id: 'i3', accountId: 'two', email: 'me@two.test', name: 'Me Two', signatureHtml: '<p>Regards, Two</p>' }
const groups = [
  { account: { id: 'one', name: 'One', email: 'me@one.test' }, identities: [me, alias] },
  { account: { id: 'two', name: 'Two', email: 'me@two.test', readReceiptRequestPolicy: 'always' }, identities: [other] },
]
const plainGroups = groups.map(g => ({ ...g, identities: g.identities.map(i => ({ ...i, signatureEnabled: false })) }))
const newTo = (address = 'anna@example.test') => ({ to: [{ name: '', address }], cc: [], bcc: [], subject: 'Hello', text_body: '', html_body: '', attachments: [] })

test('the composer keeps what is written, attached and marked', { skip: !browserModule, timeout: 300000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/composerKeepsMail`, import.meta.url)),
    root,
    plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount, unmount} from 'svelte'` : null }],
    server: { host: '127.0.0.1', port: 5525, strictPort: true },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })

  const open = async ({ format = 'rich', props = {}, backend = {}, before = '', late = '', settled = true } = {}) => {
    const page = await browser.newPage({ viewport: { width: 1100, height: 900 } })
    page.setDefaultTimeout(5000)
    page.errors = []; page.on('pageerror', err => page.errors.push(err.message))
    await page.clock.install()
    await page.route('**/keeps-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body class="bg-background text-foreground"><div id="fixture" style="height:850px"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5525/keeps-fixture')
    await page.evaluate(async ({ format, props, backend, before, late }) => {
      window.runtime = { EventsOnMultiple: (name, fn) => { (window.events ??= {})[name] = fn; return () => {} }, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat(format)
      window.toasts = []
      ;(await import('/src/lib/stores/toast.ts')).toasts.subscribe(list => { for (const item of list) if (!window.toasts.some(x => x.id === item.id)) window.toasts.push({ id: item.id, type: item.type, message: item.message }) })
      window.be = (await import('/tests/fixtures/composerBackend.js')).composerBackend(backend)
      if (before) window.be.hold(before)
      if (late) window.be.holdReply(late)
      window.done = []
      const { mount } = await import('/test-mount.js')
      const Composer = (await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer, { target: document.querySelector('#fixture'), props: { accountId: 'one', api: window.be.api, onClose: () => window.done.push('close'), onCloseHandled: () => window.done.push('handled'), onTitleChange: (...title) => { window.title = title }, ...props } })
    }, { format, props, backend: { groups: plainGroups, ...backend }, before, late })
    await page.locator('[data-composer-root]').waitFor()
    if (settled) {
      await page.locator('[data-native-action="composer.identity"]').filter({ hasText: /@(one|two)\.test/ }).waitFor()
      await page.waitForTimeout(200)
    }
    return page
  }
  const of = (page, name) => page.evaluate(name => window.be.of(name), name)
  const count = async (page, name, n) => { await page.waitForFunction(([name, n]) => window.be.of(name).length >= n, [name, n], { timeout: 5000 }); return of(page, name) }
  const debounce = page => page.clock.runFor(10_500)
  const body = page => page.locator('.composer-editor')
  const caret = (page, end = false) => page.evaluate(end => {
    const surface = document.querySelector('.composer-editor:not(.hidden *)') || document.querySelector('.cm-content')
    surface.focus()
    const range = document.createRange()
    range.selectNodeContents(surface); range.collapse(!end)
    getSelection().removeAllRanges(); getSelection().addRange(range)
  }, end)
  const write = async (page, text) => { await caret(page); await page.waitForTimeout(30); await page.keyboard.type(text) }
  const button = (page, name) => page.getByRole('button', { name, exact: true })
  const close = page => button(page, 'Close').click()
  const pickSender = async (page, email) => { await page.locator('[data-native-action="composer.identity"]').click(); await page.getByRole('option', { name: new RegExp(email.replace('.', '\\.')) }).click() }
  const done = page => page.evaluate(() => window.done)
  const check = async (name, run) => t.test(name, async () => {
    const pages = []
    await run(async options => { const page = await open(options); pages.push(page); return page })
    for (const page of pages) { assert.deepEqual(page.errors, []); await page.close() }
  })

  // A draft with everything a mail can carry.
  const full = {
    from: { name: 'Alias', address: 'alias@one.test' }, identity_id: 'i2', reply_mode: 'reply-all',
    to: [{ name: 'Anna', address: 'anna@example.test' }], cc: [{ name: '', address: 'cc@example.test' }], bcc: [{ name: 'Hidden', address: 'bcc@example.test' }],
    subject: 'Re: Everything', in_reply_to: '<m1@example.test>', references: ['<m0@example.test>', '<m1@example.test>'], gmail_thread_id: 'g-1',
    html_body: '<p>Written text</p><p><img src="cid:pic-1" alt="pic"></p>', text_body: 'Written text',
    attachments: [
      { filename: 'notes.txt', content_type: 'text/plain', content_base64: 'aGVp', content_id: '', inline: false },
      { filename: 'pic.png', content_type: 'image/png', content_base64: PIXEL, content_id: 'pic-1', inline: true },
    ],
    sign_message: true, encrypt_message: true,
  }
  const certs = { getSMIMECertificateForEmail: { fingerprint: 'abcdef0123', isExpired: false }, getPGPKeyForEmail: { fingerprint: '00001234abcd', isExpired: false } }
  const kept = ({ html_body, text_body, attachments, ...rest }) => ({ ...rest, text: text_body.trim(), picture: /<img[^>]*src="cid:pic-1"/.test(html_body), files: attachments.map(a => [a.filename, a.content_type, a.content_base64, a.content_id, a.inline]) })
  const wanted = {
    from: full.from, identity_id: 'i2', reply_mode: 'reply-all', to: full.to, cc: full.cc, bcc: full.bcc, subject: full.subject,
    in_reply_to: full.in_reply_to, references: full.references, gmail_thread_id: 'g-1', request_read_receipt: false,
    sign_message: true, encrypt_message: true, pgp_sign_message: false, pgp_encrypt_message: false, sign_rule_off: false, encrypt_rule_off: false,
    text: 'More. Written text', picture: true,
    files: [['notes.txt', 'text/plain', 'aGVp', '', false], ['pic.png', 'image/png', PIXEL, 'pic-1', true]],
  }

  try {
    await check('a reopened draft is saved again with every field it had', async open => {
      const page = await open({ props: { draftId: 'd1', initialMessage: full }, backend: { drafts: { d1: full }, answers: certs } })
      for (const row of ['cc', 'bcc']) assert.match(await page.locator(`[data-recipient-row="${row}"]`).innerText(), row === 'cc' ? /cc@example\.test/ : /Hidden/)
      await write(page, 'More. ')
      await debounce(page)
      const [[account, message, id]] = await count(page, 'saveDraft', 1)
      assert.equal(account, 'one'); assert.equal(id, 'd1')
      assert.deepEqual(kept(message), wanted)
    })

    await check('Undo Send gets the same mail, and only after it is safe as a draft', async open => {
      const page = await open({ props: { draftId: 'd1', initialMessage: full }, backend: { drafts: { d1: full }, answers: certs } })
      await write(page, 'More. ')
      await button(page, 'Send').click()
      const [[account, id, payload]] = await count(page, 'queuePendingSend', 1)
      assert.equal(account, 'one'); assert.equal(id, 'd1')
      assert.deepEqual(kept(JSON.parse(payload)), wanted)
      const names = await page.evaluate(() => window.be.calls.map(c => c[0]).filter(n => ['saveDraft', 'queuePendingSend', 'deleteDraft'].includes(n)))
      assert.deepEqual(names, ['saveDraft', 'queuePendingSend'])
      assert.deepEqual(kept((await of(page, 'saveDraft'))[0][1]), wanted)
      await page.waitForFunction(() => window.done.length > 0)
      assert.deepEqual(await done(page), ['close'])
    })

    await check('a mail the service could not queue stays open, whole, with the reason', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'Keep me')
      await page.evaluate(() => window.be.fail('queuePendingSend', 'the service is away'))
      await button(page, 'Send').click()
      await count(page, 'queuePendingSend', 1)
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('the service is away')))
      assert.deepEqual(await done(page), [])
      assert.match(await body(page).innerText(), /Keep me/)
      await button(page, 'Send').click()
      await page.waitForFunction(() => window.done.length > 0)
      assert.deepEqual((await of(page, 'queuePendingSend')).map(c => c[1]), ['d1', 'd1'], 'the same draft')
    })

    await check('a draft that is already waiting to be sent is refused in words', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await page.evaluate(() => window.be.fail('queuePendingSend', 'pendingSend.error.queued'))
      await button(page, 'Send').click()
      await page.waitForFunction(() => window.toasts.length > 0)
      assert.deepEqual(await page.evaluate(() => window.toasts.map(x => x.message)), [en.pendingSend.error.queued])
      assert.deepEqual(await done(page), [])
    })

    await check('a draft that cannot be saved stops the sending and says why', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'Keep me')
      await page.evaluate(() => window.be.fail('saveDraft', 'the disk is full'))
      await button(page, 'Send').click()
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('the disk is full')))
      assert.deepEqual(await of(page, 'queuePendingSend'), [])
      assert.deepEqual(await done(page), [])
    })

    await check('Send Later keeps the draft and passes the time and the mailing-list choice', async open => {
      const page = await open({ props: { initialMessage: { ...newTo(), cc: [{ name: '', address: 'cc@example.test' }] } } })
      await write(page, 'Later')
      await button(page, 'Send Later').click()
      await page.locator('#list-mode').selectOption('bcc')
      await page.locator('#scheduled-time').fill('2099-01-02T10:30')
      await button(page, 'Schedule message').click()
      const [[account, message, id, due, repeat]] = await count(page, 'scheduleMessage', 1)
      assert.equal(account, 'one'); assert.equal(id, 'd1')
      assert.equal(new Date(due).getTime(), await page.evaluate(() => new Date('2099-01-02T10:30').getTime()))
      assert.deepEqual(repeat, { unit: '', every: 0, zone: '' })
      assert.deepEqual([message.to, message.cc, message.bcc].map(list => list.map(a => a.address)), [['me@one.test'], [], ['anna@example.test', 'cc@example.test']])
      const [[, draft]] = await of(page, 'saveDraft')
      assert.deepEqual([draft.to, draft.cc, draft.bcc].map(list => list.map(a => a.address)), [['anna@example.test'], ['cc@example.test'], []], 'the draft keeps the fields as written')
      await page.waitForFunction(() => window.done.length > 0)
      assert.deepEqual(await of(page, 'deleteDraft'), [])
      assert.deepEqual(await of(page, 'queuePendingSend'), [])
    })

    await check('an unconfirmed schedule keeps the composer open, and the next Send is a plain send', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'Later')
      await page.evaluate(() => { window.be.answer('scheduleMessage', { error: 'no answer yet', job: { state: 'awaiting_ack' } }); window.be.hold('scheduleMessage') })
      await button(page, 'Send Later').click()
      await page.locator('#scheduled-time').fill('2099-01-02T10:30')
      await button(page, 'Schedule message').click()
      await count(page, 'scheduleMessage', 1)
      await page.waitForTimeout(300)
      await page.evaluate(() => window.be.release('scheduleMessage'))
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('no answer yet')))
      assert.deepEqual(await done(page), [])
      await page.getByRole('alertdialog').getByRole('button', { name: 'Close', exact: true }).click()
      await button(page, 'Send').click()
      await count(page, 'queuePendingSend', 1)
      assert.equal((await of(page, 'scheduleMessage')).length, 1)
    })

    await check('an empty subject and a missing attachment are asked about, one at a time', async open => {
      const page = await open({ props: { initialMessage: { ...newTo(), subject: '' } } })
      await write(page, 'See attached')
      await button(page, 'Send').click()
      await page.getByText('Attachment missing?').waitFor()
      await button(page, 'Cancel').click()
      assert.deepEqual(await of(page, 'queuePendingSend'), [])
      await body(page).click(); await page.keyboard.press('ControlOrMeta+a'); await page.keyboard.type('Hi')
      await button(page, 'Send').click()
      await page.getByText('Send without subject?').waitFor()
      await button(page, 'Send anyway').click()
      await count(page, 'queuePendingSend', 1)
    })

    await check('text written while a save is running is saved on Save & Close, on the same draft', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'first')
      await page.evaluate(() => window.be.hold('saveDraft'))
      await debounce(page)
      await count(page, 'saveDraft', 1)
      await page.keyboard.type(' second')
      await close(page)
      await button(page, 'Save & Close').click()
      await page.waitForTimeout(150)
      assert.equal((await of(page, 'saveDraft')).length, 1, 'the running save is waited for')
      assert.deepEqual(await done(page), [])
      await page.evaluate(() => window.be.release('saveDraft'))
      const saves = await count(page, 'saveDraft', 2)
      await page.waitForFunction(() => window.done.length > 0)
      assert.deepEqual(saves.map(c => [c[1].text_body.trim(), c[2]]), [['first', ''], ['first second', 'd1']])
      assert.deepEqual(await done(page), ['handled', 'close'])
    })

    await check('a failed Save & Close keeps the composer open and can be tried again', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'Keep me')
      await page.evaluate(() => window.be.fail('saveDraft', 'the disk is full'))
      await close(page)
      await button(page, 'Save & Close').click()
      await page.waitForFunction(() => window.toasts.some(x => x.message === 'Save failed'))
      assert.deepEqual(await done(page), ['handled'])
      await button(page, 'Save & Close').click()
      await page.waitForFunction(() => window.done.includes('close'))
      assert.equal((await page.evaluate(() => window.be.store.drafts.d1.text_body)).trim(), 'Keep me')
    })

    await check('Discard waits for a running save, removes its draft and saves nothing more', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'unwanted')
      await page.evaluate(() => window.be.hold('saveDraft'))
      await debounce(page)
      await count(page, 'saveDraft', 1)
      await close(page)
      await button(page, 'Discard').click()
      await page.waitForTimeout(100)
      assert.deepEqual(await done(page), [])
      await page.evaluate(() => window.be.release('saveDraft'))
      await page.waitForFunction(() => window.done.includes('close'))
      await debounce(page)
      assert.deepEqual(await page.evaluate(() => window.be.store.drafts), {})
      assert.equal((await of(page, 'saveDraft')).length, 1)
      assert.ok((await of(page, 'clearDraftHistory')).length > 0)
    })

    await check('a scheduled draft cannot be discarded', async open => {
      const page = await open({ props: { draftId: 'd1', initialMessage: full }, backend: { drafts: { d1: full }, answers: { listScheduledMessages: [{ id: 'j1', draftId: 'd1', state: 'queued', dueAt: '2099-01-01T00:00:00Z' }] } } })
      await page.getByText('This draft has a scheduled Studio copy', { exact: false }).waitFor()
      await close(page)
      await button(page, 'Discard').click()
      await page.waitForFunction(() => window.toasts.some(x => x.message.startsWith('Confirm cancellation')))
      assert.deepEqual(await of(page, 'deleteDraft'), [])
      assert.deepEqual(await done(page), [])
    })

    await check('a draft emptied by the user is saved empty, so its old text does not come back', async open => {
      const draft = { ...newTo(), to: [], subject: '', text_body: 'old', html_body: '<p>old</p>' }
      const page = await open({ props: { draftId: 'd1', initialMessage: draft }, backend: { drafts: { d1: draft } } })
      await body(page).click(); await page.keyboard.press('ControlOrMeta+a'); await page.keyboard.press('Backspace')
      await close(page)
      await button(page, 'Save & Close').click()
      const [[, message, id]] = await count(page, 'saveDraft', 1)
      assert.equal(id, 'd1'); assert.equal(message.text_body.trim(), '')
    })

    await check('an unchanged draft is not saved again', async open => {
      const page = await open({ props: { draftId: 'd1', initialMessage: full }, backend: { drafts: { d1: full }, answers: certs } })
      await debounce(page)
      await close(page)
      await button(page, 'Save & Close').click()
      await page.waitForFunction(() => window.done.includes('close'))
      assert.deepEqual(await of(page, 'saveDraft'), [])
    })

    await check('a sender from another account moves the draft there', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'Moving')
      await debounce(page)
      await count(page, 'saveDraft', 1)
      await pickSender(page, 'me@two.test')
      await debounce(page)
      const saves = await count(page, 'saveDraft', 2)
      assert.deepEqual(saves.map(c => [c[0], c[1].from.address, c[2]]), [['one', 'me@one.test', ''], ['two', 'me@two.test', '']])
      assert.deepEqual(await of(page, 'deleteDraft'), [['d1']])
      assert.equal(saves[1][1].request_read_receipt, true, "the other account's own choice")
      assert.equal(saves[1][1].text_body.trim(), 'Moving')
    })

    await check('keys send, close, and pop out; the window title follows the mail', async open => {
      const page = await open({ props: { initialMessage: newTo(), messageId: 'm1' } })
      await write(page, 'Hi')
      assert.deepEqual(await page.evaluate(() => window.title), ['anna@example.test', 'Hello'])
      await page.locator('#composer-subject').press('Escape')
      await page.getByText('Close this message?').waitFor()
      await button(page, 'Keep Editing').click()
      await page.waitForTimeout(100)
      assert.deepEqual(await done(page), ['handled'])
      await body(page).click()
      await page.keyboard.press('ControlOrMeta+Shift+o')
      assert.deepEqual(await count(page, 'openComposerWindow', 1), [['one', 'new', 'm1', 'd1']])
      await page.waitForFunction(() => window.done.length === 2)
      const second = await open({ props: { initialMessage: newTo() } })
      await write(second, 'Hi')
      await second.keyboard.press('ControlOrMeta+Enter')
      await count(second, 'queuePendingSend', 1)
    })

    for (const format of ['rich', 'markdown']) {
      await check(`Cmd+Enter in the text sends it as it was written (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() } })
        await write(page, 'First line')
        await page.keyboard.press('ControlOrMeta+Enter')
        const [[, , json]] = await count(page, 'queuePendingSend', 1)
        assert.equal(JSON.parse(json).text_body, 'First line')
        for (const [, message] of await of(page, 'saveDraft')) assert.equal(message.text_body, 'First line')
      })
    }

    await check('the status of a save follows its synchronising', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'x')
      await debounce(page)
      await page.getByText('Saved locally', { exact: true }).waitFor()
      await page.evaluate(() => window.events['draft:syncStatusChanged']({ draftId: 'other', syncStatus: 'failed' }))
      await page.getByText('Saved locally', { exact: true }).waitFor()
      await page.evaluate(() => window.events['draft:syncStatusChanged']({ draftId: 'd1', syncStatus: 'synced' }))
      await page.getByText('Synced', { exact: true }).waitFor()
      await page.keyboard.type('y')
      await page.getByText('Synced', { exact: true }).waitFor({ state: 'detached' })
    })

    await check('senders that failed to load are loaded again when a draft is saved', async open => {
      const page = await open({ props: { initialMessage: newTo() }, before: 'getAllAccountIdentities', settled: false })
      await page.evaluate(() => { window.be.fail('getAllAccountIdentities', 'helper away'); window.be.release('getAllAccountIdentities') })
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('helper away')))
      await page.waitForTimeout(200)
      await write(page, 'x')
      await debounce(page)
      const [[account, message]] = await count(page, 'saveDraft', 1)
      assert.equal(account, 'one'); assert.equal(message.from.address, 'me@one.test')
    })

    // The senders did not load when the composer opened, and load slowly now.
    const openWaiting = async open => {
      const page = await open({ props: { initialMessage: newTo() }, before: 'getAllAccountIdentities', settled: false })
      await page.evaluate(() => { window.be.fail('getAllAccountIdentities', 'helper away'); window.be.release('getAllAccountIdentities') })
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('helper away')))
      await page.waitForTimeout(200)
      await write(page, 'x')
      await page.evaluate(() => window.be.hold('getAllAccountIdentities'))
      await debounce(page)
      await page.waitForFunction(() => window.be.waiting('getAllAccountIdentities') === 1)
      return page
    }

    await check('a save that waits for the senders does not make a second draft on Save & Close', async open => {
      const page = await openWaiting(open)
      await close(page)
      await button(page, 'Save & Close').click()
      await page.waitForTimeout(100)
      await page.evaluate(() => window.be.release('getAllAccountIdentities'))
      await page.waitForFunction(() => window.done.includes('close'))
      assert.deepEqual((await of(page, 'saveDraft')).map(c => c[2]), [''])
    })

    await check('a save that waits for the senders does not bring back a discarded mail', async open => {
      const page = await openWaiting(open)
      await close(page)
      await button(page, 'Discard').click()
      await page.waitForTimeout(100)
      await page.evaluate(() => window.be.release('getAllAccountIdentities'))
      await page.waitForFunction(() => window.done.includes('close'))
      await page.waitForTimeout(100)
      assert.deepEqual(await page.evaluate(() => window.be.store.drafts), {})
    })

    // The mail is whole, and its encryption known, only once the composer has opened it.
    const saveAndClose = async page => { await close(page); await page.getByRole('button', { name: /^Save/ }).last().click() }
    for (const before of ['getAllAccountIdentities', 'getAccount', 'getSMIMECertificateForEmail', 'getPGPKeyForEmail']) {
      const reopened = { props: { draftId: 'd1', initialMessage: full }, backend: { drafts: { d1: full }, answers: certs }, before, settled: false }
      const { text: _text, ...rest } = wanted
      const whole = message => { const { text: got, ...mail } = kept(message); assert.deepEqual(mail, rest); assert.match(got, /Written text/) }
      const release = async page => { await page.waitForTimeout(150); await page.evaluate(name => window.be.release(name), before) }

      await check(`a draft that is still opening is sent whole or not at all (${before} late)`, async open => {
        const page = await open(reopened)
        await page.locator('#composer-subject').click(); await page.keyboard.press('Control+Enter')
        await release(page)
        const [[, , json]] = await count(page, 'queuePendingSend', 1)
        whole(JSON.parse(json))
        for (const [, message] of await of(page, 'saveDraft')) whole(message)

        const discarded = await open(reopened)
        await discarded.locator('#composer-subject').click(); await discarded.keyboard.press('Control+Enter')
        await close(discarded); await discarded.getByRole('button', { name: /^Discard/ }).last().click()
        await release(discarded); await discarded.waitForTimeout(300)
        assert.deepEqual([await of(discarded, 'queuePendingSend'), await of(discarded, 'saveDraft')], [[], []])
      })
      await check(`a draft that is still opening is saved and handed over whole (${before} late)`, async open => {
        const saved = await open(reopened)
        await saveAndClose(saved); await release(saved)
        await saved.waitForFunction(() => window.done.includes('close'))
        for (const [, message] of await of(saved, 'saveDraft')) whole(message)

        const popped = await open(reopened)
        await popped.locator('#composer-subject').click(); await popped.keyboard.press('Control+Shift+O')
        await release(popped)
        await count(popped, 'openComposerWindow', 1)
        const saves = await of(popped, 'saveDraft')
        assert.equal(saves.length, 1); whole(saves[0][1])
      })
    }

    for (const format of ['rich', 'markdown']) for (const history of [false, true]) await check(`a reopened draft shows at once, and what is written while it opens stays (${format}${history ? ', with history' : ''})`, async open => {
      const text = page => format === 'rich' ? body(page).innerText() : page.locator('.cm-content').innerText()
      const own = 'https://pictures.example.test/logo.png'
      const draft = { ...full, html_body: `${full.html_body}<p>${M}Me <img src="${own}"></p><blockquote><p>Quoted <img src="https://t.example.test/1.png"></p></blockquote>`, text_body: `Written text\n\n${M}Me` }
      const older = { v: 1, html: { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Older text' }] }] }, plain: 'Older text', subject: 'Older', to: full.to, cc: [], bcc: [], atts: [] }
      const nodes = history ? [{ nodeId: 'n1', parentId: '', preferredChildId: '', label: 'typing', createdAt: '2026-12-25T10:00:00Z', payload: JSON.stringify({ ...older, [format === 'rich' ? 'plain' : 'html']: null }) }] : []
      const signed = groups.map(g => ({ ...g, identities: g.identities.map(i => ({ ...i, signatureHtml: `<p>Me <img src="${own}"></p>` })) }))
      const page = await open({ format, props: { draftId: 'd1', initialMessage: draft }, backend: { groups: signed, drafts: { d1: draft }, answers: certs, nodes, currentNodeId: history ? 'n1' : '' }, before: 'getAllAccountIdentities', settled: false })
      await page.waitForTimeout(200)
      assert.match(await text(page), /Written text/); assert.equal(await page.locator('#composer-subject').inputValue(), 'Re: Everything')
      await write(page, 'Early. '); await page.locator('#composer-subject').fill('Changed early')
      await page.evaluate(() => window.be.release('getAllAccountIdentities'))
      await page.waitForTimeout(400)
      assert.match(await text(page), /Early\. Written text/); assert.equal(await page.locator('#composer-subject').inputValue(), 'Changed early')
      if (format === 'rich') assert.deepEqual(await page.locator('.composer-editor img:not(.ProseMirror-separator)').evaluateAll(els => els.map(el => el.hasAttribute('data-original-src'))), [false, false, true], 'own signature shows, the quote waits')
      await debounce(page)
      const saves = await count(page, 'saveDraft', 1)
      const { text: _text, picture: _picture, subject: _subject, ...rest } = wanted
      const { text: got, picture, subject, ...mail } = kept(saves.at(-1)[1])
      assert.deepEqual(mail, rest); assert.match(got, /^Early\. Written text/); assert.equal(subject, 'Changed early')
      if (format === 'rich') assert.ok(picture)
      if (history) {
        for (let i = 0; i < 12 && await button(page, 'Undo').isEnabled(); i++) { await button(page, 'Undo').click(); await page.waitForTimeout(60) }
        assert.match(await text(page), /Older text/)
      }
    })

    await check('in a new mail too, when the history answers late, and Undo takes it back', async open => {
      for (const late of ['draftHistoryTree', 'draftHistoryState']) {
        const page = await open({ props: { initialMessage: newTo() }, late, settled: false })
        await page.waitForTimeout(200)
        await write(page, 'Early')
        await page.waitForTimeout(100)
        await page.evaluate(name => window.be.release(name), late)
        await page.waitForTimeout(300)
        assert.equal((await body(page).innerText()).trim(), 'Early')
        for (let i = 0; i < 8 && await button(page, 'Undo').isEnabled(); i++) { await button(page, 'Undo').click(); await page.waitForTimeout(60) }
        assert.equal((await body(page).innerText()).trim(), '')
        const parents = await page.evaluate(() => window.be.store.nodes.map(node => node.parentId))
        assert.equal(parents.filter(parent => !parent).length, 1, 'one chain of steps')
      }
    })

    const always = { ...certs, getSMIMESignPolicy: 'always', getSMIMEEncryptPolicy: 'always' }
    await check('a mail saved before its encryption is known waits for that', async open => {
      for (const before of ['getAccount', 'getSMIMECertificateForEmail', 'getSMIMEEncryptPolicy']) {
        const page = await open({ props: { initialMessage: newTo() }, backend: { answers: always }, before, settled: false })
        await page.locator('#composer-subject').fill('Secret')
        await saveAndClose(page); await page.waitForTimeout(100)
        assert.deepEqual(await of(page, 'saveDraft'), [])
        await page.evaluate(name => window.be.release(name), before)
        const [[, message]] = await count(page, 'saveDraft', 1)
        assert.deepEqual([message.subject, message.encrypt_message], ['Secret', true])
      }
    })

    await check('after a change of sender too', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: always } })
      await page.evaluate(() => window.be.hold('getSMIMECertificateForEmail'))
      await pickSender(page, 'me@two.test')
      await saveAndClose(page); await page.waitForTimeout(100)
      assert.deepEqual(await of(page, 'saveDraft'), [])
      await page.evaluate(() => window.be.release('getSMIMECertificateForEmail'))
      const [[account, message]] = await count(page, 'saveDraft', 1)
      assert.deepEqual([account, message.encrypt_message], ['two', true])
    })

    await check('and when the senders loaded only on the second try', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: always }, before: 'getAllAccountIdentities', settled: false })
      await page.evaluate(() => { window.be.fail('getAllAccountIdentities', 'helper away'); window.be.release('getAllAccountIdentities') })
      await page.waitForFunction(() => window.toasts.some(x => x.message.includes('helper away')))
      await page.waitForTimeout(200)
      await saveAndClose(page)
      const [[, message]] = await count(page, 'saveDraft', 1)
      assert.equal(message.encrypt_message, true)
    })

    await check('an account that always encrypts never has a readable draft', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: { ...certs, getSMIMESignPolicy: 'always', getSMIMEEncryptPolicy: 'always', getPGPSignPolicy: 'always', getPGPEncryptPolicy: 'always' } } })
      await write(page, 'Secret')
      await debounce(page)
      const [[, message]] = await count(page, 'saveDraft', 1)
      assert.deepEqual([message.sign_message, message.encrypt_message, message.pgp_sign_message, message.pgp_encrypt_message], [true, true, false, false])
      await page.getByText('Encrypted draft', { exact: true }).waitFor()
      assert.ok(await page.getByText('ABCDEF01', { exact: true }).count(), 'the certificate')
      assert.ok(await page.getByText('1234ABCD', { exact: true }).count(), 'the key')
    })

    await check('encryption that the account always uses can be turned off for one mail', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: { ...certs, getSMIMEEncryptPolicy: 'always' } } })
      await page.locator('[title="S/MIME encrypt this message"] [role="switch"]').click()
      await button(page, 'Send').click()
      const [[, , payload]] = await count(page, 'queuePendingSend', 1)
      const message = JSON.parse(payload)
      assert.deepEqual([message.encrypt_message, message.encrypt_rule_off, message.sign_rule_off], [false, true, false])
    })

    await check('a draft with that encryption turned off opens with it off, and is saved so', async open => {
      const page = await open({ props: { initialMessage: { ...newTo(), encrypt_rule_off: true }, draftId: 'd1' }, backend: { answers: { ...certs, getSMIMEEncryptPolicy: 'always' } } })
      assert.equal(await page.locator('[title="S/MIME encrypt this message"] [role="switch"]').getAttribute('aria-checked'), 'false')
      await write(page, 'More')
      await debounce(page)
      const saved = (await of(page, 'saveDraft')).at(-1)[1]
      assert.deepEqual([saved.encrypt_message, saved.encrypt_rule_off], [false, true])
    })

    await check('PGP and S/MIME exclude each other, by switch and by key', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: certs } })
      const flags = async () => { await debounce(page); const saves = await of(page, 'saveDraft'); const m = saves.at(-1)[1]; return [m.sign_message, m.encrypt_message, m.pgp_sign_message, m.pgp_encrypt_message] }
      const toggle = title => page.locator(`[title="${title}"] [role="switch"]`).click()
      await toggle('PGP sign this message'); await toggle('PGP encrypt this message')
      assert.deepEqual(await flags(), [false, false, true, true])
      await toggle('S/MIME encrypt this message')
      assert.deepEqual(await flags(), [false, true, true, false])
      await page.locator('#composer-subject').click()
      await page.keyboard.press('Alt+s'); await page.keyboard.press('s'); await page.keyboard.press('Escape')
      assert.deepEqual(await flags(), [true, true, false, false])
      await page.keyboard.press('Alt+p'); await page.keyboard.press('e'); await page.keyboard.press('Escape')
      assert.deepEqual(await flags(), [true, false, false, true])
      assert.equal(await page.locator('#composer-subject').inputValue(), 'Hello', 'the keys do not write')
      assert.deepEqual(await done(page), [])
    })

    await check('nothing is sent encrypted to someone without a certificate or a key', async open => {
      for (const [title, message, picks, imports, checks] of [
        ['S/MIME encrypt this message', 'Cannot encrypt: missing S/MIME certificate for anna@example.test', 'pickRecipientCertFile', 'importRecipientCert', 'checkRecipientCerts'],
        ['PGP encrypt this message', 'Cannot encrypt: missing PGP key for anna@example.test', 'pickRecipientPGPKeyFile', 'importRecipientPGPKey', 'checkRecipientPGPKeys'],
      ]) {
        const page = await open({ props: { initialMessage: newTo() }, backend: { answers: { ...certs, [checks]: { 'anna@example.test': false }, [picks]: '/tmp/anna.key' } } })
        await page.locator(`[title="${title}"] [role="switch"]`).click()
        await button(page, 'Import').waitFor()
        await button(page, 'Send').click()
        await page.waitForFunction(message => window.toasts.some(x => x.message === message), message)
        assert.deepEqual(await of(page, 'queuePendingSend'), [])
        await page.evaluate(checks => window.be.answer(checks, { 'anna@example.test': true }), checks)
        await button(page, 'Import').click()
        await button(page, 'Import').waitFor({ state: 'detached' })
        assert.deepEqual(await of(page, imports), [['anna@example.test', '/tmp/anna.key']])
        await button(page, 'Send').click()
        await count(page, 'queuePendingSend', 1)
      }
    })

    await check('a key found by lookup lets the mail go', async open => {
      const page = await open({ props: { initialMessage: newTo() }, backend: { answers: { ...certs, checkRecipientPGPKeys: { 'anna@example.test': false }, lookupPGPKey: 'KEY' } } })
      await page.locator('[title="PGP encrypt this message"] [role="switch"]').click()
      assert.deepEqual(await count(page, 'lookupPGPKey', 1), [['anna@example.test']])
      await page.waitForTimeout(100)
      assert.equal(await button(page, 'Import').count(), 0)
    })

    for (const format of ['rich', 'markdown']) {
      const text = page => format === 'rich' ? body(page).innerText() : page.locator('.cm-content').innerText()
      const at = format === 'rich' ? body : page => page.locator('.cm-content')
      await check(`the signature follows the sender until it is edited (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups } })
        await page.waitForTimeout(100)
        assert.match(await text(page), /Regards, One/)
        await pickSender(page, 'alias@one.test')
        assert.match(await text(page), /Regards, Alias/); assert.doesNotMatch(await text(page), /Regards, One/)
        const to = page.locator('[data-recipient-row="to"] input')
        await to.fill('x@boss.test'); await to.press('Enter')
        await page.waitForTimeout(100)
        assert.match(await text(page), /Yours faithfully/); assert.doesNotMatch(await text(page), /Regards, Alias/)
        await caret(page, true); await page.waitForTimeout(30); await page.keyboard.type(' always')
        await pickSender(page, 'me@two.test')
        assert.match(await text(page), /Yours faithfully always/); assert.doesNotMatch(await text(page), /Regards, Two/)
        await debounce(page)
        const saves = await count(page, 'saveDraft', 1)
        assert.match(saves.at(-1)[1].text_body, /Yours faithfully always/)
      })
      await check(`a sender picked while the composer still starts keeps a signature that follows (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups }, before: 'getAccount' })
        await pickSender(page, 'alias@one.test')
        assert.match(await text(page), /Regards, Alias/)
        await page.evaluate(() => window.be.release('getAccount'))
        await page.waitForTimeout(200)
        assert.match(await text(page), /Regards, Alias/); assert.equal((await text(page)).split(M).length - 1, 1)
        await pickSender(page, 'me@two.test')
        assert.match(await text(page), /Regards, Two/); assert.doesNotMatch(await text(page), /Regards, Alias/)
      })
      const addTo = async (page, ...addresses) => {
        const to = page.locator('[data-recipient-row="to"] input')
        for (const address of addresses) { await to.fill(address); await to.press('Enter'); await page.waitForTimeout(60) }
      }
      const signatures = async page => (await text(page)).split(M).length - 1
      for (const [where, html_body, text_body] of [
        ['above', `<p>Hi</p><p>${M}Old signature</p>`, `Hi\n\n${M}Old signature`],
        ['below the quote', `<p>Hi</p><p>On Monday, Anna wrote:</p><blockquote><p>Hello</p></blockquote><p>${M}Old signature</p>`, `Hi\n\nOn Monday, Anna wrote:\n\n> Hello\n\n${M}Old signature`],
      ]) await check(`a signature in a saved draft is left alone, ${where} (${format})`, async open => {
        const draft = { ...newTo(), subject: 'Draft', identity_id: 'i1', html_body, text_body }
        const page = await open({ format, props: { draftId: 'd1', initialMessage: draft }, backend: { groups, drafts: { d1: draft } } })
        assert.match(await text(page), /Old signature/); assert.doesNotMatch(await text(page), /Regards/)
        await pickSender(page, 'alias@one.test')
        await addTo(page, 'x@boss.test', 'y@example.test')
        assert.match(await text(page), /Old signature/); assert.equal(await signatures(page), 1)
      })
      await check(`a removed signature stays away (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups } })
        await page.waitForTimeout(100)
        await at(page).click(); await page.keyboard.press('ControlOrMeta+a'); await page.keyboard.type('Only this')
        await addTo(page, 'x@example.test', 'y@boss.test')
        await pickSender(page, 'alias@one.test'); await pickSender(page, 'me@two.test')
        assert.equal((await text(page)).replace(/\u200B/g, '').trim(), 'Only this')
      })
      await check(`a removed signature stays away when the draft is opened again (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups } })
        await page.waitForTimeout(100)
        await at(page).click(); await page.keyboard.press('ControlOrMeta+a'); await page.keyboard.type('Only this')
        await debounce(page)
        const draft = (await count(page, 'saveDraft', 1)).at(-1)[1]
        for (const opensAs of ['rich', 'markdown']) {
          const again = await open({ format: opensAs, props: { draftId: 'd1', initialMessage: draft }, backend: { groups, drafts: { d1: draft } } })
          await again.waitForTimeout(100)
          const shown = () => opensAs === 'rich' ? body(again).innerText() : again.locator('.cm-content').innerText()
          await pickSender(again, 'alias@one.test')
          assert.equal((await shown()).trim(), 'Only this', opensAs)
          await button(again, 'Send').click()
          const [[, , payload]] = await count(again, 'queuePendingSend', 1)
          const sent = JSON.parse(payload)
          assert.doesNotMatch(sent.html_body + sent.text_body, /[\u200B\u200C]/, 'nothing hidden goes out')
          assert.match(sent.text_body, /^Only this\s*$/)
          const kept = (await of(again, 'saveDraft')).at(-1)[1]
          assert.match(kept.html_body, /\u200C/, 'Undo Send opens it without a signature too')

          const popped = await open({ format: opensAs, props: { draftId: 'd1', initialMessage: draft }, backend: { groups, drafts: { d1: draft } } })
          await popped.waitForTimeout(100)
          await popped.locator('#composer-subject').click(); await popped.keyboard.press('Control+Shift+O')
          await count(popped, 'openComposerWindow', 1)
          assert.match((await of(popped, 'saveDraft')).at(-1)[1].text_body, /\u200C/, 'and so does a window of its own')
        }
      })
      await check(`a signed draft gets no second signature in the other editor (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups } })
        await page.waitForTimeout(100)
        await at(page).click(); await page.keyboard.type('Signed')
        await debounce(page)
        const draft = (await count(page, 'saveDraft', 1)).at(-1)[1]
        const other = format === 'rich' ? 'markdown' : 'rich'
        const again = await open({ format: other, props: { draftId: 'd1', initialMessage: draft }, backend: { groups, drafts: { d1: draft } } })
        await again.waitForTimeout(100)
        const shown = await (other === 'rich' ? body(again) : again.locator('.cm-content')).innerText()
        assert.equal(shown.split('Regards, One').length - 1, 1, shown)
      })
      await check(`an edited signature stays as edited, however many recipients follow (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: newTo() }, backend: { groups } })
        await page.waitForTimeout(100)
        await caret(page, true); await page.waitForTimeout(30); await page.keyboard.type(' and thanks')
        await addTo(page, 'x@example.test', 'y@boss.test')
        await pickSender(page, 'alias@one.test'); await pickSender(page, 'me@two.test')
        assert.match(await text(page), /Regards, One and thanks/); assert.equal(await signatures(page), 1)
      })
      await check(`a reply gets its signature above a quote that has one (${format})`, async open => {
        const message = { ...newTo(), subject: 'Re: Hello', in_reply_to: '<m@example.test>', reply_mode: 'reply', html_body: `<p></p><p>On Monday, Anna wrote:</p><blockquote><p>Hello</p><p>${M}Anna</p></blockquote>`, text_body: `\n\nOn Monday, Anna wrote:\n> Hello\n> ${M}Anna` }
        const page = await open({ format, props: { initialMessage: message }, backend: { groups } })
        await page.waitForTimeout(100)
        assert.match(await text(page), /Regards, One[\s\S]*Anna wrote:[\s\S]*Hello/); assert.equal(await signatures(page), 2)
      })
    }

    for (const format of ['rich', 'markdown']) await check(`only the writer's own words can miss an attachment (${format})`, async open => {
      for (const [subject, quoted] of [['Re: Plan', '<p>On Monday, Anna wrote:</p><blockquote><p>See attached</p></blockquote>'], ['Fwd: Plan', '<p>---------- Forwarded message ----------</p><p>See attached</p>']]) {
        const page = await open({ format, props: { initialMessage: { ...newTo(), subject, html_body: `<p></p>${quoted}`, text_body: '' } } })
        await write(page, 'Thanks\n')
        await button(page, 'Send').click()
        await count(page, 'queuePendingSend', 1)
        const asked = await open({ format, props: { initialMessage: { ...newTo(), subject, html_body: `<p></p>${quoted}`, text_body: '' } } })
        await write(asked, 'I have attached it\n')
        await button(asked, 'Send').click()
        await asked.getByText('Attachment missing?').waitFor()
      }
    })

    for (const format of ['rich', 'markdown']) {
      const text = page => format === 'rich' ? body(page).innerText() : page.locator('.cm-content').innerText()
      const reply = { ...newTo(), subject: 'Re: Hello', in_reply_to: '<m@example.test>', reply_mode: 'reply', html_body: '<p></p><p>On Monday, Anna wrote:</p><blockquote><p>Hello</p></blockquote>', text_body: '\n\nOn Monday, Anna wrote:\n> Hello' }
      await check(`a reply keeps what was written before the senders arrived (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: reply }, backend: { groups }, before: 'getAllAccountIdentities', settled: false })
        await page.waitForTimeout(100)
        await write(page, 'Written early\n')
        await page.evaluate(() => window.be.release('getAllAccountIdentities'))
        await page.waitForTimeout(300)
        assert.match(await text(page), /^\s*Written early\s*\u200B*Regards, One\s*On Monday, Anna wrote:/)
      })
      await check(`a reply keeps its text when the new sender has a signature (${format})`, async open => {
        const unsigned = { ...me, signatureEnabled: false }
        const page = await open({ format, props: { initialMessage: reply }, backend: { groups: [{ ...groups[0], identities: [unsigned, alias] }] } })
        await write(page, 'My answer\n')
        await pickSender(page, 'alias@one.test')
        assert.match(await text(page), /^\s*My answer\s*\u200B*Regards, Alias\s*On Monday, Anna wrote:/)
      })
      const forward = { ...reply, subject: 'Fwd: Hello', in_reply_to: '', reply_mode: 'forward', html_body: '<p></p><p></p><p>---------- Forwarded message ----------<br>From: Anna</p><p></p><p>Hello</p>', text_body: '\n\n---------- Forwarded message ----------\nFrom: Anna\n\nHello' }
      for (const [kind, message, quote] of [['reply', reply, /On Monday, Anna wrote:[\s\S]*Hello/], ['forward', forward, /Forwarded message -+\s*From: Anna[\s\S]*Hello/]]) {
        await check(`the signature of a ${kind} follows the sender, and the mail below stays (${format})`, async open => {
          const signing = groups.map(g => ({ ...g, identities: g.identities.map(i => ({ ...i, signatureForForward: true })) }))
          const page = await open({ format, props: { initialMessage: message }, backend: { groups: signing } })
          await page.waitForTimeout(100)
          await write(page, 'My answer\n')
          for (const [email, name] of [['alias@one.test', 'Alias'], ['me@two.test', 'Two'], ['me@one.test', 'One']]) {
            await pickSender(page, email)
            const now = await text(page)
            assert.deepEqual(now.match(/Regards, \w+/g), [`Regards, ${name}`])
            assert.match(now, /^\s*My answer/); assert.match(now.slice(now.indexOf('Regards')), quote)
          }
          // The cursor stays in the mail below, too.
          await caret(page, true); await page.waitForTimeout(30)
          await pickSender(page, 'alias@one.test')
          await page.evaluate(() => (document.querySelector('.composer-editor:not(.hidden *)') || document.querySelector('.cm-content')).focus())
          await page.waitForTimeout(50) // The editor puts its cursor back 20 ms after it gets the focus.
          await page.keyboard.type(' again')
          assert.match(await text(page), /Regards, Alias[\s\S]*Hello\s* again\s*$/)
        })
      }
      for (const [kind, message, below] of [['reply', reply, /\s*On Monday/], ['new mail', newTo(), /\s*$/]]) await check(`typing goes on where it was when the signature comes to a ${kind} (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: message }, backend: { groups }, before: 'getAccount', settled: false })
        await page.waitForTimeout(100)
        await write(page, 'Written ea')
        await page.evaluate(() => window.be.release('getAccount'))
        await page.waitForFunction(text => document.body.innerText.includes(text), 'Regards, One')
        await page.waitForTimeout(150)
        await page.keyboard.type('rly.')
        await pickSender(page, 'alias@one.test')
        assert.match(await text(page), new RegExp(`^\\s*Written early\\.\\s*Regards, Alias${below.source}`.replaceAll('Regards', '\\u200B*Regards')))
      })
      await check(`a reply without a signature is written on a line of its own (${format})`, async open => {
        const page = await open({ format, props: { initialMessage: reply }, backend: { groups: plainGroups } })
        await write(page, 'My answer')
        assert.match(await text(page), /^\s*My answer\s*\n\s*On Monday, Anna wrote:/)
      })
    }

    await check('undo and redo bring back text, subject and recipients', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await write(page, 'a')
      await page.locator('#composer-subject').fill('Changed')
      const to = page.locator('[data-recipient-row="to"] input')
      await to.fill('second@example.test'); await to.press('Enter')
      await page.waitForTimeout(100)
      const seen = async () => { await page.waitForTimeout(100); return [await body(page).innerText().then(x => x.trim()), await page.locator('#composer-subject').inputValue(), await page.locator('[data-recipient-row="to"]').innerText().then(x => x.includes('second'))] }
      assert.deepEqual(await seen(), ['a', 'Changed', true])
      await button(page, 'Undo').click(); assert.deepEqual(await seen(), ['a', 'Changed', false])
      await button(page, 'Undo').click(); assert.deepEqual(await seen(), ['a', 'Hello', false])
      await button(page, 'Undo').click(); assert.deepEqual(await seen(), ['', 'Hello', false])
      await button(page, 'Redo').click(); await button(page, 'Redo').click(); await page.waitForTimeout(50)
      await button(page, 'Redo').click(); assert.deepEqual(await seen(), ['a', 'Changed', true])
      await button(page, 'Undo').click(); await page.waitForTimeout(100)
      await page.locator('#composer-subject').fill('Branch')
      await page.waitForTimeout(100)
      await button(page, 'Edit history').click()
      const tips = page.getByRole('dialog', { name: 'Edit history' }).getByRole('button')
      await page.waitForFunction(() => document.querySelectorAll('[role="dialog"] button').length === 2)
      await tips.last().click()
      assert.deepEqual(await seen(), ['a', 'Changed', true])
    })

    await check('undo and redo work on Markdown text too', async open => {
      const page = await open({ format: 'markdown', props: { initialMessage: newTo() } })
      const seen = async () => { await page.waitForTimeout(100); return page.locator('.cm-content').evaluate(el => el.querySelector('.cm-placeholder') ? '' : el.innerText.trim()) }
      await write(page, 'one'); await page.waitForTimeout(50)
      await page.locator('#composer-subject').fill('Changed')
      assert.equal(await seen(), 'one')
      for (let i = 0; i < 8 && await seen() !== ''; i++) await button(page, 'Undo').click()
      assert.equal(await seen(), ''); assert.equal(await page.locator('#composer-subject').inputValue(), 'Hello')
      for (let i = 0; i < 8 && await button(page, 'Redo').isEnabled(); i++) { await button(page, 'Redo').click(); await page.waitForTimeout(60) }
      assert.equal(await seen(), 'one'); assert.equal(await page.locator('#composer-subject').inputValue(), 'Changed')
    })

    await check('files are added and removed', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      const attach = async files => { const chooser = page.waitForEvent('filechooser'); await button(page, 'Attach files').click(); await (await chooser).setFiles(files) }
      const names = () => page.locator('[data-native-row] [title]').evaluateAll(els => els.map(e => e.getAttribute('title')).filter(x => /\./.test(x)))
      await attach([{ name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from('aaa') }, { name: 'b.txt', mimeType: 'text/plain', buffer: Buffer.from('bbb') }])
      await page.getByText('b.txt').waitFor()
      assert.deepEqual(await names(), ['a.txt', 'b.txt'])
      await count(page, 'putDraftAttachmentBlob', 2)
      await write(page, 'x')
      await page.locator('[data-native-row]').first().hover()
      await page.locator('[data-native-action="attachment.remove"]').first().click()
      assert.deepEqual(await names(), ['b.txt'])
      await write(page, 'y')
      await debounce(page)
      const saves = await count(page, 'saveDraft', 1)
      assert.deepEqual(saves.at(-1)[1].attachments.map(a => [a.filename, a.content_type, a.content_base64]), [['b.txt', 'text/plain', Buffer.from('bbb').toString('base64')]])
    })

    await check('undo keeps the files that were there, and only takes back the attaching itself', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      const attach = async (...names) => { const chooser = page.waitForEvent('filechooser'); await button(page, 'Attach files').click(); await (await chooser).setFiles(names.map(name => ({ name, mimeType: 'text/plain', buffer: Buffer.from(`text of ${name}`) }))); await page.getByText(names.at(-1)).waitFor() }
      const files = async () => { await page.waitForTimeout(100); return page.locator('[data-native-context] [data-native-row]').evaluateAll(els => els.map(e => e.innerText.replace(/\s+/g, ' ').trim())) }
      const A = 'a.txt (13 B)', B = 'b.txt (13 B)', C = 'c.txt (13 B)'
      // The first copy is never stored; the others are, a little later.
      await page.evaluate(() => { window.be.fail('putDraftAttachmentBlob', 'the store is busy') })
      await attach('a.txt', 'b.txt')
      await write(page, 'x')
      await attach('c.txt')
      await page.waitForTimeout(100)
      await write(page, 'y')
      assert.deepEqual(await files(), [A, B, C])
      const undo = () => button(page, 'Undo').click(), redo = () => button(page, 'Redo').click()
      await undo(); assert.deepEqual(await files(), [A, B, C]); assert.equal((await body(page).innerText()).trim(), 'x')
      await undo(); assert.deepEqual(await files(), [A, B])
      await undo(); assert.deepEqual(await files(), [A, B]); assert.equal((await body(page).innerText()).trim(), '')
      await undo(); assert.deepEqual(await files(), [])
      await redo(); await page.waitForTimeout(60); await redo(); await page.waitForTimeout(60); await redo()
      assert.deepEqual(await files(), [A, B, C])
      assert.deepEqual(await page.evaluate(() => window.toasts.filter(x => x.type === 'warning')), [])
      await button(page, 'Send').click()
      const [[, , payload]] = await count(page, 'queuePendingSend', 1)
      assert.deepEqual(JSON.parse(payload).attachments.map(a => [a.filename, Buffer.from(a.content_base64, 'base64').toString()]), ['a.txt', 'b.txt', 'c.txt'].map(name => [name, `text of ${name}`]))
    })

    await check('a reopened draft has each of its files once, and undo there can use the stored copies', async open => {
      const file = name => ({ filename: name, content_type: 'text/plain', content_base64: Buffer.from(name).toString('base64'), content_id: '', inline: false })
      const draft = { ...newTo(), subject: 'Files', html_body: '<p>Hi</p>', text_body: 'Hi', attachments: [file('one.txt'), file('two.txt')] }
      const node = (nodeId, parentId, preferredChildId, atts) => ({ nodeId, parentId, preferredChildId, label: 'typing', createdAt: '2026-12-25T10:00:00Z', payload: JSON.stringify({ v: 1, html: '<p>Hi</p>', plain: null, subject: 'Files', to: draft.to, cc: [], bcc: [], atts }) })
      const page = await open({ props: { draftId: 'd1', initialMessage: draft }, backend: { drafts: { d1: draft }, currentNodeId: 'n2', nodes: [node('n1', '', 'n2', [{ h: 'h1', name: 'one.txt', type: 'text/plain' }]), node('n2', 'n1', '', [{ h: 'h1', name: 'one.txt', type: 'text/plain' }, { h: null, name: 'two.txt', type: 'text/plain' }])], answers: { getDraftAttachmentBlob: { name: 'one.txt', mime: 'text/plain', size: 7, content: file('one.txt').content_base64 } } } })
      const files = () => page.locator('[data-native-context] [data-native-row]').evaluateAll(els => els.map(e => e.innerText.replace(/\s+/g, ' ').trim()))
      assert.deepEqual((await files()).map(f => f.split(' ')[0]), ['one.txt', 'two.txt'])
      assert.deepEqual(await page.evaluate(() => window.toasts), [])
      for (let i = 0; i < 6 && await button(page, 'Undo').isEnabled(); i++) { await button(page, 'Undo').click(); await page.waitForTimeout(100) }
      assert.deepEqual(await files(), ['one.txt (7 B)'], 'the oldest state')
    })

    await check('a dropped path is attached, a picture goes into the text, and Flatpak explains a refusal', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      const drop = (selector, list) => page.locator(selector).evaluate((target, list) => {
        const dataTransfer = new DataTransfer()
        dataTransfer.setData('text/uri-list', list)
        target.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer, clientX: 300, clientY: 400 }))
      }, list)
      await page.evaluate(() => window.be.answer('readFileAsAttachment', { filename: 'plan.pdf', contentType: 'application/pdf', size: 3, data: 'YWJj' }))
      await drop('[data-recipient-row="to"]', 'file:///tmp/plan.pdf')
      await page.locator('[title="plan.pdf"]').waitFor()
      assert.deepEqual(await of(page, 'readFileAsAttachment'), [['/tmp/plan.pdf']])
      await page.evaluate(data => window.be.answer('readFileAsAttachment', { filename: 'dot.png', contentType: 'image/png', size: 70, data }), PIXEL)
      await drop('.composer-editor', 'file:///tmp/dot.png')
      await page.locator('.composer-editor img[src^="data:"]').waitFor()
      await debounce(page)
      const [[, message]] = await count(page, 'saveDraft', 1)
      assert.deepEqual(message.attachments.map(a => [a.filename, a.inline]), [['plan.pdf', false], ['dot.png', true]])
      await page.evaluate(() => { window.be.fail('readFileAsAttachment', 'no access'); window.be.answer('isFlatpak', true) })
      await drop('[data-recipient-row="to"]', 'file:///tmp/secret.pdf')
      await page.getByText('Drag and Drop Not Available').waitFor()
    })

    await check('files too large are refused, each with a message', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await page.evaluate(() => window.be.answer('readFileAsAttachment', { filename: 'big.iso', contentType: 'application/x-iso', size: 101 * 1024 * 1024, data: 'YWJj' }))
      await page.locator('[data-recipient-row="to"]').evaluate(target => {
        const dataTransfer = new DataTransfer()
        dataTransfer.setData('text/uri-list', 'file:///tmp/big.iso')
        target.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer }))
      })
      await page.waitForFunction(() => window.toasts.some(x => x.message === 'File is too large (max 100 MB).'))
      assert.equal(await page.locator('[title="big.iso"]').count(), 0)
    })

    await check('a new mail takes its sender from past mail until one is picked by hand', async open => {
      const page = await open({ props: { initialMessage: { ...newTo(), to: [] } }, backend: { answers: { suggestSender: { email: 'anna@example.test', accountId: 'two', fromEmail: 'me@two.test', reason: 'sent' } } } })
      const to = page.locator('[data-recipient-row="to"] input')
      const sender = page.locator('[data-native-action="composer.identity"]')
      await to.fill('anna@example.test'); await to.press('Enter')
      await sender.filter({ hasText: 'me@two.test' }).waitFor()
      assert.deepEqual(await of(page, 'suggestSender'), [[['anna@example.test']]])
      assert.equal(await page.locator('[role="status"]').filter({ hasText: 'anna@example.test' }).count(), 1, 'says why')
      await pickSender(page, 'alias@one.test')
      await to.fill('bea@example.test'); await to.press('Enter')
      await page.waitForTimeout(450)
      assert.match(await sender.innerText(), /alias@one\.test/)
      assert.equal((await of(page, 'suggestSender')).length, 1)
    })

    await check('pictures that came with pasted text are sent inside the mail', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      await caret(page); await page.waitForTimeout(30)
      await page.evaluate(async pixel => {
        const canvas = document.createElement('canvas'); canvas.width = canvas.height = 2
        const blob = URL.createObjectURL(await new Promise(done => canvas.toBlob(done)))
        const clipboardData = new DataTransfer()
        clipboardData.setData('text/html', `<p>Two <img src="data:image/gif;base64,R0lGODlhAQABAAAAACw="> and <img src="${blob}"> and <img src="${blob}"> and <img src="data:image/png;base64,${pixel}"></p>`)
        document.querySelector('.composer-editor').dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData }))
        await Promise.all([...document.querySelectorAll('.composer-editor img')].map(img => img.decode().catch(() => {})))
      }, PIXEL)
      await debounce(page)
      const [[, message]] = await count(page, 'saveDraft', 1)
      const cids = [...message.html_body.matchAll(/src="([^"]*)"/g)].map(m => m[1])
      assert.equal(cids.length, 4); assert.ok(cids.every(cid => cid.startsWith('cid:')), cids.join()); assert.equal(cids[1], cids[2])
      assert.deepEqual(message.attachments.map(a => [`cid:${a.content_id}`, a.filename, a.content_type, a.inline]), [
        [cids[0], 'pasted-image1.gif', 'image/gif', true], [cids[1], 'pasted-image2.png', 'image/png', true], [cids[3], 'pasted-image3.png', 'image/png', true]])
    })

    await check('a picture is sent once inside the mail, however often it is inserted', async open => {
      const page = await open({ props: { initialMessage: newTo() } })
      const insert = async () => { const chooser = page.waitForEvent('filechooser'); await page.getByRole('button', { name: /insert image/i }).click(); await (await chooser).setFiles([{ name: 'dot.png', mimeType: 'image/png', buffer: Buffer.from(PIXEL, 'base64') }]) }
      await body(page).click()
      await insert(); await page.waitForFunction(() => document.querySelectorAll('.composer-editor img[src^="data:"]').length === 1)
      await page.keyboard.press('ArrowRight')
      await insert(); await page.waitForTimeout(100)
      await debounce(page)
      const [[, message]] = await count(page, 'saveDraft', 1)
      assert.equal(message.attachments.length, 1)
      const [picture] = message.attachments
      assert.deepEqual([picture.filename, picture.inline, picture.content_base64], ['dot.png', true, PIXEL])
      assert.ok(message.html_body.includes(`src="cid:${picture.content_id}"`)); assert.ok(!message.html_body.includes('data:image'))
    })
  } finally {
    await browser.close()
    await server.close()
  }
})
