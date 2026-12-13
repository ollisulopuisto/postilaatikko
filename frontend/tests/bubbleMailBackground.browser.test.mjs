// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Owner 2026-12-13: an HTML mail's bubble takes the mail's own edge colour,
// so mail and frame read as one surface; a gradient edge keeps the default.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

const html = '<html><body style="margin:0;background:#ffffff"><table width="100%"><tr><td align="center"><table width="600" style="width:100%;max-width:600px"><tr><td style="background:#1a73e8;color:#fff;padding:40px;text-align:center"><h1>Welcome to Example Instruments!</h1></td></tr><tr><td style="padding:20px;text-align:center">Click the button below.</td></tr></table></td></tr></table></body></html>'

test('an HTML mail bubble takes the mail edge colour; a gradient edge keeps the default tint', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5235', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5235')).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 149) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
    for (const [theme, body] of [['light', html], ['light', html.replace('background:#ffffff', 'background:linear-gradient(#ffffff,#eeeeee)')]]) {
      const width = 1360
      const page = await browser.newPage({ viewport: { width, height: 900 } })
      const errors = []; page.on('pageerror', err => errors.push(err.message))
      await page.addInitScript(({ html, theme }) => {
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
        const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Finish creating your account', snippet: 'Welcome', latestDate: '2026-12-13T11:09:00Z', messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Example Instruments', email: 'noreply@example.test' }] }
        const data = { IsReady: true, GetThemeMode: theme, GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
          GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }],
          GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }] }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => () => {
          if (key === 'GetConversations') return Promise.resolve([row])
          if (key === 'GetConversationCount') return Promise.resolve(1)
          if (key === 'GetConversation') return Promise.resolve({ id: 't1', subject: row.subject, messages: [{ id: 'm1', accountId: 'demo', folderId: 'inbox', threadId: 't1', subject: row.subject, fromName: 'Example Instruments', fromEmail: 'noreply@example.test', toList: '[]', ccList: '[]', date: row.latestDate, bodyHtml: html, bodyText: 'Welcome', isRead: true, bodyFetched: true }] })
          return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
        } }) } }
      }, { html: body, theme })
      await page.goto('http://127.0.0.1:5235', { waitUntil: 'domcontentloaded' })
      await page.locator('[data-mail-row-key]').first().click()
      const bubble = page.locator('.conversation-bubble').first()
      await bubble.waitFor()
      await page.waitForTimeout(1500)
      const fill = await bubble.evaluate(node => getComputedStyle(node).backgroundColor)
      if (body === html) assert.equal(fill, 'rgb(255, 255, 255)', 'bubble takes the white mail edge')
      else assert.notEqual(fill, 'rgb(255, 255, 255)', 'gradient edge keeps the default tint')
      assert.equal(errors.length, 0, errors.join('\n'))
      await page.close()
    }
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
