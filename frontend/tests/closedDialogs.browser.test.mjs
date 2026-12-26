// A dialog that is not open must cost nothing. Each closed one used to leave an
// empty layer over the whole window, and every row of the list brought three:
// 200 for the first page. The web view goes through all of them each time the
// selection moves. Full App with synthetic Wails fixtures; no mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5519

function fixture() {
  if (window !== window.top) return
  window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
  const folders = [{ id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }, { id: 'work', accountId: 'demo', name: 'Työt', type: 'folder', path: 'Työt' }]
  const account = { id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }
  const rows = Array.from({ length: 40 }, (_, n) => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Viesti ${n}`, snippet: 'Hei', latestDate: new Date(Date.UTC(2026, 11, 20) - n * 3600000).toISOString(), messageIds: [`m${n}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] }))
  const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [account], GetAccount: account, GetTermsAccepted: true, GetOAuthBuildStatus: { google: true, microsoft: true }, GetAppInfo: { version: '1' }, GetLastSeenVersion: '1',
    GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' },
    GetFolderTree: folders.map(folder => ({ folder, children: [] })), GetFolders: folders, GetConversations: rows, GetConversationCount: rows.length, MoveToFolderWithUndo: { operationId: 'op1', changed: true } }
  window.calls = []
  window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => { window.calls.push({ key, args }); return key === 'ResolveMailActionTarget' ? args[0].messages.map(m => m.messageId) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null } }) } }
}

test('closed dialogs', { skip: !browserModule, timeout: 180000 }, async t => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', String(port), '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch(`http://127.0.0.1:${port}`)).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 149) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
    const page = await browser.newPage({ viewport: { width: 1360, height: 800 } })
    const errors = []; page.on('pageerror', error => errors.push(error.message))
    await page.addInitScript(fixture)
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]')
    await page.waitForFunction(() => document.querySelectorAll('[data-mail-row-key]').length === 40, null, { timeout: 60000 })
    await page.waitForFunction(() => !document.querySelector('#boot-splash'))
    // Layers that cover the window: made at all, and drawn.
    const layers = () => page.evaluate(() => {
      const all = [...document.querySelectorAll('.fixed.inset-0')]
      return { made: all.length, drawn: all.filter(layer => layer.getClientRects().length > 0).length }
    })

    await t.test('leave no layer over the window', async () => {
      assert.equal((await layers()).drawn, 0)
    })
    await t.test('are not made for each row of the list', async () => {
      const { made } = await layers()
      assert.ok(made < 40, `${made} layers for 40 rows`)
    })
    await t.test('open from a row, close, and open again', async () => {
      const dialog = page.getByRole('dialog')
      const openFrom = async n => {
        await rows.nth(n).click({ button: 'right' })
        await page.getByRole('menuitem', { name: 'Siirrä kansioon…' }).click()
        await dialog.waitFor()
        await page.waitForFunction(() => document.activeElement?.matches('[role=dialog] input'))
        assert.equal((await layers()).drawn, 2, 'the shade and the dialog')
      }
      for (let time = 0; time < 2; time++) {
        await openFrom(3)
        await page.keyboard.press('Escape')
        await dialog.waitFor({ state: 'detached' })
        assert.equal((await layers()).drawn, 0)
      }
      await openFrom(5)
      await page.getByRole('dialog').getByText('Työt').click()
      await dialog.waitFor({ state: 'detached' })
      await page.waitForFunction(() => window.calls.some(call => /^Move.*Folder/.test(call.key)), null, { timeout: 10000 })
      const move = await page.evaluate(() => window.calls.find(call => /^Move.*Folder/.test(call.key)).args)
      assert.deepEqual(move.flat().filter(value => typeof value === 'string'), ['m5', 'inbox', 'work'], 'the row it was opened from, its folder and the chosen one')
      assert.deepEqual(errors, [])
    })
  } finally { await browser?.close(); server.kill() }
})
