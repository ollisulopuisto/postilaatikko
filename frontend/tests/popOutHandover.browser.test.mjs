import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

// Owner report 2026-12-22: the pop-out button closed the panel at once, and
// the new window then had nothing in it. The panel stays, locked, until the new
// window has the draft; if that fails the panel is usable again, text and all.
test('the compose panel stays until the new window has the draft', { skip: !browserModule, timeout: 120000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5399, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  const open = async ({ slowStart = false } = {}) => {
    const page = await browser.newPage({ viewport: { width: 1100, height: 800 } })
    await page.route('**/popout-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body class="bg-background text-foreground"><div id="fixture"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5399/popout-fixture')
    await page.evaluate(async slowStart => {
      window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const identity = { id: 'i1', accountId: 'fixture', email: 'me@example.test', name: 'Me', isDefault: true }
      window.saves = []; window.closeCalls = 0; window.opened = []; window.pendingSaves = []
      const api = new Proxy({
        getIdentities: async () => [identity],
        getAllAccountIdentities: async () => [{ account: { id: 'fixture', name: 'Fixture', email: 'me@example.test' }, identities: [identity] }],
        getAccount: () => slowStart ? new Promise(done => { window.finishStart = () => done({}) }) : Promise.resolve({}), draftHistoryTree: async () => ({ nodes: [] }), draftHistoryState: async () => '', draftHistoryCommit: async () => '',
        getSendLaterSetup: async () => ({ configured: false }),
        saveDraft: (_account, message, id) => { window.saves.push({ id, subject: message.subject }); return new Promise(done => window.pendingSaves.push(() => done({ id: id || 'd' + window.saves.length, syncStatus: 'pending' }))) },
        openComposerWindow: (...args) => new Promise((resolve, reject) => window.opened.push({ args, resolve, reject })),
      }, { get: (target, key) => target[key] || (async () => []) })
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich')
      const { mount } = await import('/test-mount.js')
      const Composer = (await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer, { target: document.querySelector('#fixture'), props: { accountId: 'fixture', api, onClose: () => { window.closeCalls++ }, initialMessage: { from: { address: 'me@example.test' }, to: [{ address: 'to@example.test' }], cc: [], bcc: [], subject: 'Re: Hei', html_body: '<p>Vastaus</p>', text_body: 'Vastaus', attachments: [] } } })
    }, slowStart)
    await page.locator('.composer-editor').waitFor()
    await page.locator('[data-native-action="composer.identity"]').filter({ hasText: /me@example\.test/ }).first().waitFor()
    return page
  }
  const popOut = page => page.locator('[data-native-action="composer.detach"]')
  const answerSaves = page => page.evaluate(() => { window.pendingSaves.splice(0).forEach(done => done()) })
  try {
    await t.test('locked while waiting, closed when the window is ready', async () => {
      const page = await open()
      await popOut(page).click()
      await page.waitForFunction(() => window.pendingSaves.length > 0)
      assert.equal(await page.locator('[inert] .composer-editor').count(), 1, 'text typed now would be lost')
      await answerSaves(page)
      await page.waitForFunction(() => window.opened.length === 1)
      assert.equal(await page.evaluate(() => window.closeCalls), 0)
      await page.evaluate(() => window.opened[0].resolve())
      await page.waitForFunction(() => window.closeCalls === 1)
      await page.close()
    })
    await t.test('usable again when the window fails, on the same draft', async () => {
      const page = await open()
      await popOut(page).click()
      await page.waitForFunction(() => window.pendingSaves.length > 0)
      await answerSaves(page)
      await page.waitForFunction(() => window.opened.length === 1)
      await page.evaluate(() => window.opened[0].reject(new Error('window crashed')))
      await page.waitForFunction(() => !document.querySelector('[inert] .composer-editor'))
      assert.equal(await page.evaluate(() => window.closeCalls), 0)
      assert.match(await page.locator('.composer-editor').innerText(), /Vastaus/)
      await popOut(page).click()
      await page.waitForFunction(() => window.saves.length === 2)
      assert.equal(await page.evaluate(() => window.saves[1].id), 'd1', 'no second draft')
      await page.close()
    })
    await t.test('waits for an autosave that is already running', async () => {
      const page = await open()
      await page.locator('.composer-editor').click()
      await page.keyboard.type('lisää ')
      await page.waitForFunction(() => window.saves.length === 1, null, { timeout: 15000 })
      await popOut(page).click()
      await page.waitForTimeout(300)
      assert.equal(await page.evaluate(() => window.saves.length), 1, 'two creates would make two drafts')
      await answerSaves(page)
      await page.waitForFunction(() => window.saves.length === 2)
      assert.equal(await page.evaluate(() => window.saves[1].id), 'd1')
      await page.close()
    })
    // Found while testing the above: the text on screen when startup finished
    // was taken as already saved, so what had been typed by then was not.
    await t.test('text typed while the composer is still starting is saved', async () => {
      const page = await open({ slowStart: true })
      await page.waitForFunction(() => window.finishStart)
      await page.locator('.composer-editor').click()
      await page.keyboard.type('varhain ')
      await page.evaluate(() => window.finishStart())
      await page.waitForFunction(() => window.saves.length === 1, null, { timeout: 15000 })
      await page.close()
    })
    await t.test('an untouched reply is not saved', async () => {
      const page = await open()
      await page.waitForTimeout(11500)
      assert.equal(await page.evaluate(() => window.saves.length), 0)
      await page.close()
    })
  } finally { await browser.close(); await server.close() }
})
