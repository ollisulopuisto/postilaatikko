// Owner 2026-12-23 (mock B): bubbles have Selkeä's 10 px corners and every
// list row 6 px. Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5255

test('list rows and message bubbles share the design system\'s corners', { skip: !browserModule, timeout: 120000 }, async () => {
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
    const page = await browser.newPage({ viewport: { width: 1360, height: 700 } })
    await page.addInitScript(() => {
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const row = (n, subject, name) => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject, snippet: 'Kokoonnumme asemalla yhdeksältä', latestDate: `2026-12-1${n}T11:09:00Z`, messageIds: [`${n}a`], messageCount: 1, unreadCount: 0, participants: [{ name, email: `${n}@example.test` }] })
      const message = (id, day, from, text) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: 't1', messageId: `<${id}@example.test>`, subject: 'Retki', fromName: from, fromEmail: from === 'Demo' ? 'demo@example.test' : 'asa@example.test', toList: '[]', ccList: '[]', date: `2026-12-${day}T11:09:00Z`, isRead: true, bodyFetched: true, bodyText: text })
      const thread = { id: 't1', subject: 'Retki', messages: [message('1a', '10', 'Åsa', 'Lähdetkö retkelle lauantaina?'), message('1b', '11', 'Demo', 'Katson kalenterin.')] }
      const scheduled = [{ job: { id: 'job', accountId: 'demo', state: 'queued', dueAt: '2031-01-01T08:00:00Z' }, contentAvailable: true, bodyText: 'Tulen mukaan!', bodyHtml: '', attachmentCount: 0 }]
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }], GetReaderIdentityEmails: ['demo@example.test'], GetConversation: thread, GetScheduledInThread: scheduled,
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row(1, 'Retki', 'Åsa'), row(2, 'Muistio', 'Tero'), row(3, 'Suunnitelma', 'Liisa')], GetConversationCount: 3 }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async () => key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    await page.locator('[data-mail-row-key]').filter({ hasText: 'Retki' }).click()
    await page.locator('[data-scheduled-id]').waitFor()
    await page.waitForTimeout(400)
    const corners = selector => page.locator(selector).evaluateAll(nodes => [...new Set(nodes.map(node => getComputedStyle(node).borderTopLeftRadius))])
    assert.deepEqual(await corners('[data-conversation-row]'), ['6px'])
    assert.deepEqual(await corners('.conversation-bubble'), ['10px'])
    assert.deepEqual(await corners('[data-scheduled-id]'), ['10px'])
    if (captures) await page.screenshot({ path: `${captures}/corners.png` })
  } finally { await browser?.close(); server.kill() }
})
