// Two message lists in one window, as when a reader tab shows a search beside
// the main list. Synthetic mail, no mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { realpathSync } from 'node:fs'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5527

test('closing one list leaves the other one updating by itself, and the closed one asks for nothing more', { skip: !browserModule, timeout: 90000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    root,
    cacheDir: join(root, 'node_modules/.vite-test', String(process.pid), 'listEvents'),
    plugins: [{ name: 'fixture-mount', resolveId(id) { if (id === '/fixture-mount.js') return id }, load(id) { if (id === '/fixture-mount.js') return `export {mount, unmount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 900, height: 700 } })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.route('**/two-lists', route => route.fulfill({ contentType: 'text/html', body: '<html class="dark" data-theme="dark"><body style="margin:0"><div id="main" style="height:300px"></div><div id="tab" style="height:300px"></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/two-lists`)
    await page.evaluate(async () => {
      await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
      localStorage.setItem('eterno-mail:inbox-display', 'chronological')
      // As Wails does it: the returned function stops one listener, EventsOff all of that name.
      const listeners = new Map()
      window.emit = (name, data) => { for (const callback of [...listeners.get(name) || []]) callback(data) }
      window.runtime = new Proxy({}, { get: (_, key) => {
        if (key === 'EventsOnMultiple') return (name, callback) => { listeners.set(name, [...listeners.get(name) || [], callback]); return () => listeners.set(name, listeners.get(name)?.filter(item => item !== callback) || []) }
        if (key === 'EventsOff') return (...names) => { for (const name of names) listeners.delete(name) }
        return () => Promise.resolve()
      } })
      window.loads = []
      window.mail = { 'inbox-a': ['one'], 'inbox-b': ['two'] }
      const row = (id, folderId) => ({ threadId: id, accountId: 'demo', folderId, subject: `Aihe ${id}`, snippet: 'Hei', latestDate: '2026-11-29T17:00:00Z', messageCount: 1, unreadCount: 1, participants: [{ name: 'Matti', email: 'matti@example.test' }], messageIds: [`m-${id}`] })
      window.go = { app: { App: new Proxy({}, { get: (_, name) => async (...args) => {
        if (name === 'GetConversations') { window.loads.push(args[1]); return window.mail[args[1]].map(id => row(id, args[1])) }
        if (name === 'GetConversationCount') return window.mail[args[1]].length
        if (name === 'GetFTSIndexStatus') return { isComplete: true, totalCount: 1, indexedCount: 1 }
        return []
      } }) } }
      await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts = [{ account: { id: 'demo', name: 'Demo', email: 'demo@example.test', enabled: true, authType: 'imap', imapHost: 'imap.example.test' }, folders: [], loading: false, syncing: false, error: null, lastSync: null }]
      const { mount, unmount } = await import('/fixture-mount.js')
      const List = (await import('/src/lib/components/list/MessageList.svelte')).default
      const open = (target, folderId) => mount(List, { target: document.querySelector(target), props: { accountId: 'demo', folderId, folderName: folderId, folderType: 'folder' } })
      open('#main', 'inbox-a')
      const tab = open('#tab', 'inbox-b')
      window.closeTab = () => unmount(tab)
    })
    await page.locator('#main [data-mail-row-key]').first().waitFor({ timeout: 30000 })
    await page.locator('#tab [data-mail-row-key]').first().waitFor()
    await page.waitForTimeout(500)

    await page.evaluate(() => { window.closeTab(); window.loads = [] })
    await page.evaluate(() => { for (const name of ['snooze:changed', 'readLater:changed', 'replyLater:refresh']) window.emit(name, { accountId: 'demo' }) })
    await page.waitForTimeout(700)
    assert.deepEqual(await page.evaluate(() => [...new Set(window.loads)]), ['inbox-a'], 'the closed list no longer reads its folder')

    await page.evaluate(() => { window.loads = []; window.mail['inbox-a'].unshift('new'); window.emit('folder:synced', { accountId: 'demo', folderId: 'inbox-a' }) })
    await page.getByRole('status').getByRole('button').waitFor({ timeout: 5000 })
    assert.deepEqual(await page.evaluate(() => window.loads), ['inbox-a'], 'the list that stays open still reads new mail')
    assert.deepEqual(errors, [])
  } finally {
    await browser.close(); await server.close()
  }
})
