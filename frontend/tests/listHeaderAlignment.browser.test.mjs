// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Owner 2026-12-13 (before/after approved): the list header is one band
// whose edges line up. Title, view tabs, grouping and day headings share one
// left inset; the icons share one right edge; the title row is as tall as the
// reader toolbar, so their dividers form one line across both columns.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

const html = '<html><body style="margin:0;background:#ffffff"><table width="100%"><tr><td align="center"><table width="600" style="width:100%;max-width:600px"><tr><td style="background:#1a73e8;color:#fff;padding:40px;text-align:center"><h1>Welcome to Example Instruments!</h1></td></tr><tr><td style="padding:20px;text-align:center">Click the button below.</td></tr></table></td></tr></table></body></html>'

test('list header edges line up with each other and with the reader toolbar', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5237', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5237')).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 149) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
    for (const theme of ['dark']) for (const width of [1360]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } })
      const errors = []; page.on('pageerror', err => errors.push(err.message))
      await page.addInitScript(({ html, theme }) => {
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
        const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Finish creating your account', snippet: 'Welcome', latestDate: new Date(Date.now() - 3600e3).toISOString(), messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Example Instruments', email: 'noreply@example.test' }] }
        const data = { IsReady: true, GetThemeMode: theme, GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' },
          GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'inbox', path: 'INBOX' }, children: [] }],
          GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'inbox', children: [] }] }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => () => {
          if (key === 'GetConversations') return Promise.resolve([row])
          if (key === 'GetConversationCount') return Promise.resolve(1)
          if (key === 'GetConversation') return Promise.resolve({ id: 't1', subject: row.subject, messages: [{ id: 'm1', accountId: 'demo', folderId: 'inbox', threadId: 't1', subject: row.subject, fromName: 'Example Instruments', fromEmail: 'noreply@example.test', toList: '[]', ccList: '[]', date: row.latestDate, bodyHtml: html, bodyText: 'Welcome', isRead: true, bodyFetched: true }] })
          return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
        } }) } }
      }, { html, theme })
      await page.goto('http://127.0.0.1:5237', { waitUntil: 'domcontentloaded' })
      await page.locator('[data-mail-row-key]').first().click()
      await page.locator('.spark-viewer-toolbar').waitFor()
      await page.waitForTimeout(800)
      const m = await page.evaluate(() => {
        const q = s => document.querySelector(s), box = el => el.getBoundingClientRect()
        const p0 = box(q('.spark-message-list')).left
        const header = q('.spark-list-header'), bar = q('[data-list-view-bar]')
        const lowerIcons = [...bar.parentElement.querySelectorAll(':scope > div:last-child svg')]
        return {
          title: box(header.querySelector('h2')).left - p0, tabs: box(bar).left - p0,
          grouping: box(q('[data-list-grouping] svg')).left - p0, day: box(q('.inbox-chronological-heading')).left - p0,
          topIcons: box([...header.querySelectorAll('svg')].at(-1)).right, lowerIcons: box(lowerIcons.at(-1)).right, tabsRight: box(bar).right,
          headerBottom: box(header).bottom, toolbarBottom: box(q('.spark-viewer-toolbar')).bottom,
        }
      })
      const near = (a, b, what) => assert.ok(Math.abs(a - b) <= 1.5, `${what}: ${a} vs ${b}`)
      near(m.title, m.tabs, 'title and tabs start together'); near(m.grouping, m.tabs, 'grouping starts with the tabs'); near(m.day, m.tabs, 'day heading starts with the tabs')
      near(m.topIcons, m.tabsRight, 'top icons end with the tabs'); near(m.lowerIcons, m.tabsRight, 'filter icons end with the tabs')
      near(m.headerBottom, m.toolbarBottom, 'title row divider meets the reader toolbar divider')
      assert.equal(errors.length, 0, errors.join('\n'))
      await page.close()
    }
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
