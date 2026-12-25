// How many questions in a row the start asks the app before it asks for the
// list. Each one waits for the answer before it, so the number is what people
// wait for on a slow or busy computer. Counted, not timed: every answer takes
// the same time here. Full App with synthetic Wails fixtures; no mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5518

function fixture(start) {
  if (window !== window.top) return
  const listeners = {}
  window.emit = (name, ...args) => { for (const listener of listeners[name] ?? []) listener(...args) }
  window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, listener) => { (listeners[name] ??= []).push(listener); return () => {} } : () => Promise.resolve() })
  const folder = { id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }
  const account = { id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }
  const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Viesti', snippet: 'Hei', latestDate: '2026-12-20T11:09:00Z', messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] }
  const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [account], GetAccount: account, GetTermsAccepted: true, GetOAuthBuildStatus: { google: true, microsoft: true }, GetAppInfo: { version: '1' }, GetLastSeenVersion: '1', GetUndoSendSeconds: 10,
    GetUIState: start.selection, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }],
    GetConversations: [row], GetUnifiedFolderConversations: [row], GetConversationCount: 1, GetUnifiedFolderCount: 1, ListPendingSends: start.sends }
  window.calls = []
  let answered = 0
  window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => {
    const trip = answered + 1
    window.calls.push({ key, trip, args: args.slice(0, 3) })
    await new Promise(resolve => setTimeout(resolve, start.slow?.[key] ?? 60))
    answered = Math.max(answered, trip)
    return key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null
  } }) } }
}
const LISTS = ['GetConversations', 'GetUnifiedFolderConversations']
const inbox = { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' }

test('the start asks for what it needs at the same time', { skip: !browserModule, timeout: 180000 }, async t => {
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
    const open = async start => {
      const page = await browser.newPage({ viewport: { width: 1360, height: 800 } })
      await page.addInitScript(fixture, { selection: inbox, sends: [], ...start })
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      return page
    }
    const lists = page => page.evaluate(names => window.calls.filter(call => names.includes(call.key)), LISTS)

    await t.test('the list is asked for on the fourth trip', async () => {
      const page = await open({})
      await page.locator('[data-mail-row-key]').first().waitFor({ timeout: 60000 })
      const [first] = await lists(page)
      // Ready; the settings and the rest; the accounts; the list.
      assert.ok(first.trip <= 4, `the list came on trip ${first.trip}`)
      await page.close()
    })
    await t.test('the folder that was open last opens again, also when the accounts come last', async () => {
      const page = await open({ slow: { GetAccounts: 700 } })
      await page.locator('[data-mail-row-key]').first().waitFor({ timeout: 60000 })
      const asked = await lists(page)
      assert.deepEqual(asked.map(call => [call.key, call.args[0], call.args[1]]), [['GetConversations', 'demo', 'inbox']])
      await page.close()
    })
    await t.test('accounts that never come do not keep the app closed', async () => {
      const page = await open({ slow: { GetAccounts: 3600000 } })
      await page.locator('[data-mail-row-key]').first().waitFor({ timeout: 20000 })
      assert.notEqual((await lists(page))[0].args[1], 'inbox', 'an account nobody knows is not opened')
      await page.close()
    })
    await t.test('sends that wait are not waited for, and what happens to them meanwhile counts', async () => {
      const send = (id, to) => ({ id, accountId: 'demo', draftId: '', dispatchAt: '2099-01-01T00:00:00Z', payload: JSON.stringify({ to: [{ address: to }] }) })
      const page = await open({ sends: [send('gone', 'gone@example.test'), send('kept', 'kept@example.test')], slow: { ListPendingSends: 4000 } })
      await page.locator('[data-mail-row-key]').first().waitFor({ timeout: 60000 })
      assert.equal(await page.getByText('kept@example.test').count(), 0, 'the list was drawn before the answer')
      await page.evaluate(ps => { window.emit('pending-send:cancelled', 'gone'); window.emit('pending-send:queued', ps) }, send('new', 'new@example.test'))
      await page.getByText('new@example.test').waitFor({ timeout: 10000 })
      await page.getByText('kept@example.test').waitFor({ timeout: 10000 })
      assert.equal(await page.getByText('gone@example.test').count(), 0)
      await page.evaluate(() => window.emit('pending-send:cancelled', 'kept'))
      await page.getByText('new@example.test').waitFor({ timeout: 10000 })
      await page.close()
    })
  } finally { await browser?.close(); server.kill() }
})
