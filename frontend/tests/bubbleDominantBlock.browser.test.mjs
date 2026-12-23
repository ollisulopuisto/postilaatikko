// Owner 2026-12-23 (#646): a mail whose dark content block sits on a white page
// kept the default bubble tint around it. Same structure, made-up content.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5259
const shell = (main, footer) => `<!DOCTYPE html><html><head><style>body{background:#ffffff}</style></head><body style="padding:0 !important;margin:0 auto !important;background:#ffffff"><center><table width="100%" bgcolor="#ffffff" cellspacing="0" cellpadding="0" style="width:100%"><tr><td align="center" valign="top"><table width="775" cellspacing="0" cellpadding="0"><tr><td style="width:775px;min-width:775px"><table width="100%" cellspacing="0" cellpadding="0">${main}${footer}</table></td></tr></table></td></tr></table></center></body></html>`
const dark = height => `<tr><td bgcolor="#212429" style="padding:80px;color:#ffffff;height:${height}px;font:28px Arial">Demo on nyt pelattavissa</td></tr>`
const footer = height => `<tr><td style="padding:60px 90px;height:${height}px;color:#000001;font:18px Arial" id="f">Hinnat voivat muuttua.</td></tr>`
const cases = {
  'a dark block that fills most of the mail': { html: shell(dark(600), footer(120)), fill: 'rgb(33, 36, 41)', footer: 'rgb(33, 36, 41)' },
  'a small dark banner': { html: shell(dark(60), footer(900)), fill: null },
}

test('the bubble takes the colour of the block that fills the mail', { skip: !browserModule, timeout: 240000 }, async t => {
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
    for (const [name, expected] of Object.entries(cases)) for (const width of [1360, 1700]) await t.test(`${name}, window ${width} px`, async () => {
      const page = await browser.newPage({ viewport: { width, height: 900 } })
      await page.addInitScript(html => {
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
        const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Demo', snippet: 'Demo', latestDate: '2026-12-13T11:09:00Z', messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Kauppa', email: 'noreply@example.test' }] }
        const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
        const data = { IsReady: true, GetThemeMode: 'dark', GetDarkMailContent: true, GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row], GetConversationCount: 1,
          GetConversation: { id: 't1', subject: 'Demo', messages: [{ id: 'm1', accountId: 'demo', folderId: 'inbox', threadId: 't1', subject: 'Demo', fromName: 'Kauppa', fromEmail: 'noreply@example.test', toList: '[]', ccList: '[]', date: row.latestDate, bodyHtml: html, bodyText: 'Demo', isRead: true, bodyFetched: true }] } }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => async () => key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
      }, expected.html)
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      await page.locator('[data-mail-row-key]').first().click()
      const bubble = page.locator('.conversation-bubble').first()
      await bubble.waitFor(); await page.waitForTimeout(1500)
      const fill = await bubble.evaluate(node => getComputedStyle(node).backgroundColor)
      const text = page.frameLocator('iframe').locator('#f')
      const under = await text.evaluate(node => { for (; node; node = node.parentElement) { const c = getComputedStyle(node).backgroundColor; if (!/, 0\)$/.test(c)) return c } })
      if (captures) await page.screenshot({ path: `${captures}/colour-${name.replaceAll(' ', '-')}-${width}.png` })
      if (expected.fill) { assert.equal(fill, expected.fill); assert.equal(under, expected.footer, 'what was white matches it') }
      else assert.notEqual(fill, 'rgb(33, 36, 41)', 'a banner does not colour the bubble')
      const light = await text.evaluate(node => getComputedStyle(node).color.match(/\d+/g).slice(0, 3).every(v => Number(v) > 200))
      assert.ok(light, 'dark text became light')
      await page.close()
    })
  } finally { await browser?.close(); server.kill() }
})
