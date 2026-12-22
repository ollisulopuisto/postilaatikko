// Owner 2026-12-22: the app's own background behind the bubbles stays one
// fixed colour; only the bubble follows the mail, and it must stand out.
// Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_READER_CAPTURES
const port = 5248

const mails = {
  plain: '<html><body><p>Hei!</p><p>Tässä on tavallinen viesti ilman omaa taustaväriä.</p><p>Terveisin Esimerkki</p></body></html>',
  white: '<html><body style="margin:0;background:#ffffff"><div style="padding:24px;background:#ffffff;color:#222">Uutiskirje valkoisella taustalla</div></body></html>',
  dark: '<html><body style="margin:0;background:#202124"><div style="padding:24px;background:#202124;color:#eee">Uutiskirje tummalla taustalla</div></body></html>',
}
const rgb = css => css.match(/[\d.]+/g).slice(0, 3).map(v => css.startsWith('color(srgb') ? Number(v) * 255 : Number(v))
const luminance = css => { const [r, g, b] = rgb(css).map(v => { const c = v / 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4 }); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
const contrast = (a, b) => { const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x); return (hi + 0.05) / (lo + 0.05) }

test('the dark reading pane keeps one background and every bubble stands out from it', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  if (captures) mkdirSync(captures, { recursive: true })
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
    const seen = {}
    for (const [name, html] of Object.entries(mails)) {
      const page = await browser.newPage({ viewport: { width: 1360, height: 700 } })
      const errors = []; page.on('pageerror', err => errors.push(err.message))
      await page.addInitScript(({ html }) => {
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
        const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Esimerkkiviesti', snippet: 'Hei', latestDate: '2026-12-13T11:09:00Z', messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'noreply@example.test' }] }
        const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
        const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
          GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row], GetConversationCount: 1,
          GetConversation: { id: 't1', subject: row.subject, messages: [{ id: 'm1', accountId: 'demo', folderId: 'inbox', threadId: 't1', subject: row.subject, fromName: 'Esimerkki', fromEmail: 'noreply@example.test', toList: '[]', ccList: '[]', date: row.latestDate, bodyHtml: html, bodyText: 'Hei', isRead: true, bodyFetched: true }] } }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => () => Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null) }) } }
      }, { html })
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      await page.locator('[data-mail-row-key]').first().click()
      const bubble = page.locator('.conversation-bubble').first()
      await bubble.waitFor()
      await page.waitForTimeout(1500)
      seen[name] = {
        bubble: await bubble.evaluate(node => getComputedStyle(node).backgroundColor),
        // The first opaque background behind the bubble is what the eye sees.
        pane: await bubble.evaluate(node => { let el = node.parentElement; while (el && /rgba\(0, 0, 0, 0\)|transparent/.test(getComputedStyle(el).backgroundColor)) el = el.parentElement; return getComputedStyle(el).backgroundColor }),
      }
      if (captures) await page.screenshot({ path: `${captures}/${name}.png` })
      assert.deepEqual(errors, [])
      await page.close()
    }
    const measured = JSON.stringify(seen)
    if (captures) console.log(measured)
    assert.equal(new Set(Object.values(seen).map(s => s.pane)).size, 1, `one pane colour for every mail: ${measured}`)
    for (const [name, s] of Object.entries(seen)) assert.ok(contrast(s.bubble, s.pane) >= 1.15, `${name}: bubble too close to the pane (${contrast(s.bubble, s.pane).toFixed(2)}): ${measured}`)
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
