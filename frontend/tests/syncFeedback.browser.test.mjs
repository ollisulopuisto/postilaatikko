import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { mkdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR || '/tmp/posti-sync-feedback-captures'
mkdirSync(captures, { recursive: true })

// Real Sidebar + ToastContainer. SyncAllComplete resolves while a background
// body download is still running: the success toast must not appear until that
// download finishes, a failure must show an error toast, and the tooltip must
// carry the last-synced time.
test('manual sync-all toasts wait for the real end of sync and report failures', { skip: !browserModule, timeout: 90000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/syncFeedback`, import.meta.url)),
    root,
    plugins: [{ name: 'sync-fixture', resolveId(id) { if (id === '/sync-mount.js') return id }, load(id) { if (id === '/sync-mount.js') return `export {mount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: 5197, strictPort: true },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 900, height: 700 } })
    const errors = []; page.on('pageerror', e => errors.push(e.message))
    await page.route('**/sync-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html class="dark" data-theme="dark"><body style="margin:0;background:#18191d"><div id="fixture" style="display:flex;height:700px"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5197/sync-fixture')
    await page.evaluate(async () => {
      await import('/src/app.css')
      window.syncMode = 'ok'
      window.handlers = {}
      window.runtime = new Proxy({ EventsOnMultiple: (name, cb) => { (window.handlers[name] ||= []).push(cb); return () => {} } }, { get: (t, k) => t[k] || (() => Promise.resolve()) })
      window.go = { app: { App: new Proxy({}, { get: (_, name) => (..._a) => {
        if (name === 'SyncAllComplete') return window.syncMode === 'fail' ? Promise.reject(new Error('sync errors: a@example.test: auth failed')) : Promise.resolve()
        if (name === 'GetAccounts') return Promise.resolve([{ id: 'a', name: 'A', email: 'a@example.test', enabled: true }])
        if (name === 'GetFolders') return Promise.resolve([{ id: 'inbox', hidden: false }])
        if (/Count/.test(name)) return Promise.resolve(0)
        return Promise.resolve([])
      } }) } }
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts = [{ account: { id: 'a', name: 'A', email: 'a@example.test', enabled: true }, folders: [], syncing: false, loading: false, error: null, lastSync: null }]
      accountStore.folderCatalog = { a: [{ id: 'inbox', hidden: false }] }
      const { mount } = await import('/sync-mount.js')
      const { default: Sidebar } = await import('/src/lib/components/sidebar/Sidebar.svelte')
      const { default: Toasts } = await import('/src/lib/components/ui/toast/ToastContainer.svelte')
      window.sidebar = mount(Sidebar, { target: document.querySelector('#fixture'), props: {} })
      mount(Toasts, { target: document.body })
    })
    const button = page.locator('.sidebar-bottom-button').first()
    await button.waitFor()
    // The launch sync is silent and leaves background work running; settle it.
    await page.waitForTimeout(500)
    await page.evaluate(async () => {
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      for (const a of accountStore.accounts) { a.syncing = false; a.lastSync = null; a.error = null }
    })
    await page.waitForTimeout(300)
    assert.equal(await page.getByText('Sync complete').count(), 0, 'launch sync shows no toast')
    assert.match(await button.getAttribute('title'), /Not synced/, 'tooltip before any sync')

    // 1. Call returns, background body download still running: no success toast yet.
    await page.evaluate(() => { window.syncMode = 'ok' })
    await button.click()
    await page.waitForTimeout(600)
    assert.equal(await page.getByText('Sync complete').count(), 0, 'no success toast while the account still syncs')
    // Background download finishes.
    await page.evaluate(async () => {
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts[0].syncing = false
      accountStore.accounts[0].lastSync = new Date()
    })
    await page.getByText('Sync complete').waitFor({ timeout: 3000 })
    await page.waitForTimeout(700)
    await page.screenshot({ path: `${captures}/sync-complete-toast.png` })
    assert.match(await button.getAttribute('title'), /Synced \d{1,2}[:.]\d{2}/, 'tooltip shows last sync time')
    await button.hover()
    await page.screenshot({ path: `${captures}/sync-tooltip-state.png` })

    // 2. Failure: error toast with the cause, never "Sync complete".
    await page.evaluate(async () => {
      window.syncMode = 'fail'
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts[0].error = null
    })
    await page.waitForTimeout(5600)
    await button.click()
    await page.getByText(/Sync failed: .*auth failed/).waitFor({ timeout: 3000 })
    await page.waitForTimeout(700)
    await page.screenshot({ path: `${captures}/sync-failed-toast.png` })

    // 3. Real event path: the call succeeds, then a background folder sync fails
    // via folder:syncError (stored in syncErrors, clears syncing, account.error stays null).
    await page.waitForTimeout(5600)
    await page.evaluate(async () => {
      window.syncMode = 'ok'
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts[0].error = null
      accountStore.accounts[0].syncing = false
    })
    await button.click()
    await page.waitForTimeout(500)
    assert.equal(await page.getByText('Sync complete').count(), 0, 'no success while the background folder sync is running')
    assert.equal(await page.getByText(/Sync failed: .*mailbox unavailable/).count(), 0)
    await page.evaluate(() => { for (const cb of window.handlers['folder:syncError'] || []) cb({ accountId: 'a', folderId: 'inbox', error: 'mailbox unavailable' }) })
    await page.getByText(/Sync failed: mailbox unavailable/).waitFor({ timeout: 3000 })
    assert.equal(await page.getByText('Sync complete').count(), 0, 'a background failure must never end in a success toast')
    await page.waitForTimeout(700)
    await page.screenshot({ path: `${captures}/sync-background-error-toast.png` })

    // 4. A later successful sync is not blamed on the old error.
    await page.waitForTimeout(5600)
    await button.click()
    await page.waitForTimeout(300)
    await page.evaluate(async () => {
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts[0].syncing = false
    })
    await page.getByText('Sync complete').waitFor({ timeout: 3000 })
    assert.deepEqual(errors, [])
  } finally { await browser.close(); await server.close() }
})
