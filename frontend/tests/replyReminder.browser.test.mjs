// Bringing a sent mail back when nobody replies: the composer's bell and the
// note in the list. Synthetic fixtures only; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5434

async function withServer(run) {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', args: ['--no-sandbox'] })
  try { await run(browser) } finally { await browser.close(); await server.close() }
}

async function openComposer(browser, { can = true, remind_at } = {}) {
  const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
  page.errors = []; page.on('pageerror', err => page.errors.push(err.message))
  await page.route('**/remind-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body style="margin:0"><div id="fixture"></div></body></html>' }))
  await page.goto(`http://127.0.0.1:${port}/remind-fixture`)
  await page.evaluate(async ({ can, remind_at }) => {
    window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
    window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
    await import('/src/app.css')
    await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
    ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich')
    const identity = { id: 'i1', accountId: 'fixture', email: 'me@example.test', name: 'Me', isDefault: true }
    window.queued = []; window.drafts = []
    const api = new Proxy({
      canRemind: async () => can,
      getIdentities: async () => [identity], getAllAccountIdentities: async () => [{ account: { id: 'fixture', name: 'Fixture', email: 'me@example.test' }, identities: [identity] }],
      getAccount: async () => ({}), draftHistoryTree: async () => ({ nodes: [] }), draftHistoryState: async () => '', draftHistoryCommit: async () => '',
      getSendLaterSetup: async () => ({ configured: false }), saveDraft: async (_account, message) => { window.drafts.push(message.remind_at || ''); return { id: 'd1', syncStatus: 'synced' } },
      queuePendingSend: async (_account, _draft, payload) => { window.queued.push(JSON.parse(payload)); return 'q1' }, openComposerWindow: async () => {},
    }, { get: (target, key) => target[key] || (async () => []) })
    const { mount } = await import('/test-mount.js')
    mount((await import('/tests/fixtures/ComposerDockFixture.svelte')).default, { target: document.querySelector('#fixture'), props: { api, onClose: () => {}, initialMessage: { from: { address: 'me@example.test' }, to: [{ address: 'maija@example.test' }], cc: [], bcc: [], subject: 'Tarjous', html_body: '<p>Moi</p>', text_body: 'Moi', attachments: [], remind_at } } })
  }, { can, remind_at })
  await page.locator('.composer-editor').waitFor()
  await page.waitForTimeout(400)
  return page
}

const bell = page => page.getByRole('button', { name: 'Muistuta, jos kukaan ei vastaa', exact: true })
const chip = page => page.locator('span[data-reply-reminder]')
const send = page => page.locator('[data-native-action="composer.send"]').click()

test('the composer offers a reminder, shows the choice and sends it along', { skip: !browserModule, timeout: 240000 }, async t => {
  await withServer(async browser => {
    await t.test('a chosen reminder travels with the mail', async () => {
      const page = await openComposer(browser)
      await bell(page).click()
      await page.getByRole('menuitem', { name: /3 päivän päästä/ }).waitFor()
      await page.waitForTimeout(250)
      if (captures) await page.screenshot({ path: `${captures}/reminder-menu.png` })
      await page.getByRole('menuitem', { name: /3 päivän päästä/ }).click()
      await chip(page).waitFor()
      assert.match(await chip(page).innerText(), /^Muistuta (ma|ti|ke|to|pe|la|su) (klo )?9\.00$/, 'in the app language')
      await page.waitForTimeout(250)
      if (captures) await page.screenshot({ path: `${captures}/reminder-chip.png` })
      await send(page)
      await page.waitForFunction(() => window.queued.length === 1)
      const at = new Date(await page.evaluate(() => window.queued[0].remind_at))
      const want = new Date(); want.setDate(want.getDate() + 3); want.setHours(9, 0, 0, 0)
      assert.equal(at.getTime(), want.getTime())
      assert.equal(await page.evaluate(() => window.drafts.at(-1)), at.toISOString(), 'Undo Send must bring the reminder back')
      assert.deepEqual(page.errors, [])
      await page.close()
    })
    await t.test('the cross removes it, and a plain mail asks for none', async () => {
      const page = await openComposer(browser)
      await bell(page).click()
      await page.getByRole('menuitem', { name: /Huomenna/ }).click()
      await page.getByRole('button', { name: 'Poista muistutus' }).click()
      await bell(page).waitFor()
      await send(page)
      await page.waitForFunction(() => window.queued.length === 1)
      assert.equal(await page.evaluate(() => 'remind_at' in window.queued[0]), false)
      await page.close()
    })
    await t.test('a chosen date is checked', async () => {
      const page = await openComposer(browser)
      await bell(page).click()
      await page.getByRole('menuitem', { name: 'Valitse päivä ja kellonaika…' }).click()
      const input = page.getByLabel('Muistutusaika')
      await input.fill('2020-01-01T09:00')
      await page.getByRole('button', { name: 'Muistuta', exact: true }).click()
      await page.getByRole('alert').filter({ hasText: 'lähetysajan jälkeen' }).waitFor()
      await input.fill('2099-01-01T09:00')
      await page.getByRole('button', { name: 'Muistuta', exact: true }).click()
      await chip(page).waitFor()
      await page.close()
    })
    await t.test('a reopened draft keeps its reminder unless the time has passed', async () => {
      const kept = await openComposer(browser, { remind_at: '2099-01-01T09:00:00Z' })
      await chip(kept).waitFor()
      await kept.close()
      const old = await openComposer(browser, { remind_at: '2020-01-01T09:00:00Z' })
      await bell(old).waitFor()
      await old.close()
    })
    await t.test('without a mail service that keeps reminders there is no bell', async () => {
      const page = await openComposer(browser, { can: false })
      assert.equal(await page.locator('[data-reply-reminder]').count(), 0)
      await page.close()
    })
  })
})

test('a mail that came back unanswered says so in the list', { skip: !browserModule, timeout: 240000 }, async () => {
  await withServer(async browser => {
    const page = await browser.newPage({ viewport: { width: 1360, height: 800 } })
    page.errors = []; page.on('pageerror', err => page.errors.push(err.message))
    await page.addInitScript(() => {
      window.handlers = {}
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, handler) => { (window.handlers[name] ||= []).push(handler); return () => {} } : () => Promise.resolve() })
      const DAY = 86400000
      const row = (id, subject, name) => ({ threadId: id, accountId: 'demo', folderId: 'inbox', subject, snippet: 'Hei', latestDate: new Date(Date.now() - 3 * DAY).toISOString(), messageIds: ['m' + id], messageCount: 1, unreadCount: 1, participants: [{ name, email: `${id}@example.test` }] })
      const folder = { id: 'inbox', accountId: 'demo', name: 'Saapuneet', type: 'inbox', path: 'INBOX' }
      window.returned = [{ accountId: 'demo', conversationId: 't1', sentAt: new Date(Date.now() - 3 * DAY - 60000).toISOString() }]
      const calls = { GetReplyReminders: async () => ({ available: true, returned: window.returned }) }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Saapuneet', selectedFolderType: 'inbox' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }],
        GetConversations: [row('t1', 'Tarjous syysseminaarista', 'Maija Meikäläinen'), row('t2', 'Pöytäkirja', 'Teppo Testaaja')], GetConversationCount: 2 }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const note = page.locator('[data-no-reply]')
    await note.waitFor({ timeout: 90000 }) // the first load compiles the whole app
    assert.equal(await note.count(), 1, 'only the unanswered mail has the note')
    assert.equal((await note.innerText()).trim(), 'Ei vastausta 3 päivään')
    assert.ok(await page.locator('[data-mail-row-key]').filter({ hasText: 'Tarjous' }).locator('[data-no-reply]').isVisible())
    await page.waitForTimeout(400)
    if (captures) await page.screenshot({ path: `${captures}/reminder-list.png` })
    // A late reply ends it on the service, which then tells the app.
    await page.evaluate(() => { window.returned = []; window.handlers['replyReminders:refresh'].forEach(run => run()) })
    await note.waitFor({ state: 'detached', timeout: 9000 })
    assert.deepEqual(page.errors, [])
    await page.close()
  })
})
