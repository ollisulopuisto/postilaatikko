// A mail that was read stays read on the screen when the list is arranged
// anew. Synthetic mail, no mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { realpathSync } from 'node:fs'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5528

test('reading a mail and then changing the grouping, or syncing the Unread view, keeps it read and quiet', { skip: !browserModule, timeout: 90000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    root,
    cacheDir: join(root, 'node_modules/.vite-test', String(process.pid), 'readStaysRead'),
    plugins: [{ name: 'fixture-mount', resolveId(id) { if (id === '/fixture-mount.js') return id }, load(id) { if (id === '/fixture-mount.js') return `export {mount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 700, height: 700 } })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.route('**/one-list', route => route.fulfill({ contentType: 'text/html', body: '<html class="dark" data-theme="dark"><body style="margin:0"><div id="app" style="height:700px"></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/one-list`)
    await page.evaluate(async () => {
      await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
      localStorage.setItem('eterno-mail:inbox-display', 'chronological')
      const listeners = new Map()
      window.emit = (name, data) => { for (const callback of listeners.get(name) || []) callback(data) }
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, callback) => { listeners.set(name, [...listeners.get(name) || [], callback]); return () => {} } : () => Promise.resolve() })
      window.mail = [1, 2, 3].map(n => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Aihe ${n}`, snippet: 'Hei', latestDate: `2026-11-29T1${9 - n}:00:00Z`, messageCount: 1, unreadCount: 1, participants: [{ name: 'Matti', email: 'matti@example.test' }], messageIds: [`m${n}`] }))
      window.read = id => { window.mail.find(row => row.messageIds[0] === id).unreadCount = 0; window.emit('messages:readChanged', { messageIds: [id], isRead: true }) }
      window.go = { app: { App: new Proxy({}, { get: (_, name) => async (...args) => {
        if (name === 'GetConversations') return structuredClone(window.mail.filter(row => args[5] !== 'unread' || row.unreadCount))
        if (name === 'GetConversationCount') return window.mail.filter(row => args[2] !== 'unread' || row.unreadCount).length
        return []
      } }) } }
      await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts = [{ account: { id: 'demo', name: 'Demo', email: 'demo@example.test', enabled: true, authType: 'imap', imapHost: 'imap.example.test' }, folders: [], loading: false, syncing: false, error: null, lastSync: null }]
      const { mount } = await import('/fixture-mount.js')
      const List = (await import('/src/lib/components/list/MessageList.svelte')).default
      mount(List, { target: document.querySelector('#app'), props: { accountId: 'demo', folderId: 'inbox', folderName: 'Saapuneet', folderType: 'folder' } })
    })
    const rows = page.locator('[data-mail-row-key]')
    await rows.nth(2).waitFor({ timeout: 30000 })
    await page.waitForTimeout(400)
    const marks = () => rows.evaluateAll(nodes => nodes.map(node => `${node.textContent.match(/Aihe (\d)/)[1]}:${node.querySelector('.font-semibold, .font-bold') ? 'unread' : 'read'}`).sort())
    assert.deepEqual(await marks(), ['1:unread', '2:unread', '3:unread'])

    await page.evaluate(() => window.read('m2'))
    await page.waitForTimeout(100)
    assert.deepEqual(await marks(), ['1:unread', '2:read', '3:unread'])
    await page.locator('[data-list-grouping]').click()
    await page.waitForTimeout(300)
    assert.deepEqual(await marks(), ['1:unread', '2:read', '3:unread'], 'the mark does not come back with another grouping')

    await page.locator('[data-list-grouping]').click()
    await page.locator('[data-list-view-bar] button').nth(1).click()
    await page.waitForTimeout(500)
    assert.deepEqual(await marks(), ['1:unread', '3:unread'])
    await page.evaluate(() => { window.read('m1'); window.emit('folder:synced', { accountId: 'demo', folderId: 'inbox' }) })
    await page.waitForTimeout(700)
    assert.deepEqual(await marks(), ['1:read', '3:unread'], 'a mail read in Unread stays until the user acts')
    assert.equal(await page.locator('.spark-message-list [role="status"] button').count(), 0, 'and is not announced as a changed list')
    assert.deepEqual(errors, [])
  } finally {
    await browser.close(); await server.close()
  }
})
