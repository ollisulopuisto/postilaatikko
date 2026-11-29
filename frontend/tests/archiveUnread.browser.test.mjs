import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { realpathSync } from 'node:fs'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

// Synthetic virtual all-unread view, no mailbox or Mac connection.
test('virtual all-unread archive stays hidden through stale reload and restores on failure', { skip: !browserModule, timeout: 90000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    root,
    cacheDir: join(root, 'node_modules/.vite-test', String(process.pid), 'invalidDateList'),
    plugins: [{ name: 'fixture-mount', resolveId(id) { if (id === '/fixture-mount.js') return id }, load(id) { if (id === '/fixture-mount.js') return `export {mount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: 5292, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 420, height: 900 } })
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    await page.route('**/invalid-date-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5292/invalid-date-fixture')
    await page.evaluate(async () => {
      await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
      localStorage.setItem('eterno-mail:inbox-display', 'chronological')
      window.calls = []; window.listeners = new Map()
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple'
        ? (name, callback) => { const list = window.listeners.get(name) || []; list.push(callback); window.listeners.set(name, list); return () => {} }
        : () => Promise.resolve() })
      window.CONVS = ['one', 'two'].map(id => ({threadId:id, accountId:'demo',folderId:'inbox-a',subject:'Unread '+id,snippet:'Synthetic all-folders unread mail',latestDate:'2026-11-29T17:00:00Z',messageCount:1,unreadCount:1,participants:[{name:'Fixture',email:'fixture@example.test'}],messageIds:['m-'+id]}))
      window.go = { app: { App: new Proxy({}, { get: (_, name) => async () => {
        if (name === 'SearchMail') return {conversations: structuredClone(window.CONVS), cursor:'', issues:[]}
        if (name === 'GetVirtualFolderCachedView') return {conversations:structuredClone(window.CONVS)}
        if (name === 'GetFTSIndexStatus') return {isComplete:true,totalCount:2,indexedCount:2}
        return []
      } }) } }
      await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts = [{ account: { id: 'demo', name: 'Demo', email: 'demo@example.test', enabled: true, authType: 'imap', imapHost: 'imap.example.test' }, folders: [], loading: false, syncing: false, error: null, lastSync: null }]
      const { mount } = await import('/fixture-mount.js')
      const C = (await import('/tests/fixtures/ArchiveUnreadWorkspace.svelte')).default
      mount(C, { target: document.querySelector('#fixture') })
    })

    const rows = page.locator('[data-mail-row-key]')
    await rows.first().waitFor({timeout:30000})
    assert.equal(await rows.count(),2)
    await page.evaluate(async () => {
      const {runArchiveMutation} = await import('/src/lib/components/list/mutationInFlight.ts')
      window.pendingArchive = runArchiveMutation(['m-one'], () => new Promise((resolve,reject) => {window.finishArchive=resolve;window.failArchive=reject})).catch(() => {})
    })
    await page.waitForTimeout(150)
    assert.equal(await rows.count(),1,'row disappears before backend completes')
    await page.evaluate(() => { for(const cb of window.listeners.get('messages:updated') || []) cb({accountId:'demo',folderId:'inbox-a'}) })
    await page.waitForTimeout(800)
    assert.equal(await rows.count(),1,'stale all-unread reload cannot resurrect row')
    if (process.env.POSTI_ARCHIVE_CAPTURE_DIR) await page.screenshot({path:process.env.POSTI_ARCHIVE_CAPTURE_DIR + '/posti-archive-pending.png'})
    // A read-change refresh can remove the backend row before an archive
    // failure compensates it. Rollback must restore from its own snapshot.
    await page.evaluate(() => {
      window.savedRows = structuredClone(window.CONVS)
      window.CONVS = window.CONVS.filter(row => row.threadId !== 'one')
      for(const cb of window.listeners.get('virtualfolder:cacheUpdated') || []) cb({virtualFolderId:'all-unread'})
    })
    await page.waitForTimeout(800)
    await page.evaluate(async () => {
      window.failArchive(new Error('provider offline'));await window.pendingArchive
      window.CONVS = window.savedRows
    })
    await page.waitForTimeout(200)
    assert.equal(await rows.count(),2,'failure restores original rows')
    if (process.env.POSTI_ARCHIVE_CAPTURE_DIR) await page.screenshot({path:process.env.POSTI_ARCHIVE_CAPTURE_DIR + '/posti-archive-restored.png'})
    await page.evaluate(async () => {
      const {runArchiveMutation} = await import('/src/lib/components/list/mutationInFlight.ts')
      await runArchiveMutation(['m-one'], async () => {
        for(const cb of window.listeners.get('mail:reconciled') || []) cb({state:'sent',operationId:'op-success',affected:[{accountId:'demo',folderId:'inbox-a',messageId:'m-one'}]})
      })
    })
    await page.waitForTimeout(800)
    assert.equal(await rows.count(),1,'successful backend response still hides stale unread results')
    await page.evaluate(() => {
      window.CONVS = window.CONVS.filter(row => row.threadId !== 'one')
      for(const cb of window.listeners.get('virtualfolder:cacheUpdated') || []) cb({virtualFolderId:'all-unread'})
    })
    await page.waitForTimeout(800)
    assert.equal(await rows.count(),1,'confirmed real absence replaces tombstone')
    // A later expiry tick must not resurrect frozen baseline rows.
    await page.waitForTimeout(1200)
    assert.equal(await rows.count(),1)
    assert.deepEqual(errors,[])
  } finally {
    await browser.close(); await server.close()
  }
})
