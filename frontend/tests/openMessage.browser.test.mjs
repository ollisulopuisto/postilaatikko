// Owner 2026-12-23: "wouldn't mind getting a faster rendering of the message on
// open". Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5257
const helperDelay = 60

test('a click opens the message at once, newest text first', { skip: !browserModule, timeout: 120000 }, async t => {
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
    await page.addInitScript(helperDelay => {
      window.calls = []; window.running = 0; window.most = 0
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const row = n => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Viesti ${n}`, snippet: 'Hei', latestDate: `2026-12-${20 - n}T11:09:00Z`, messageIds: [`${n}a`, `${n}b`, `${n}c`, `${n}d`], messageCount: 4, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] })
      const message = (id, day, fetched) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: `t${id[0]}`, subject: `Viesti ${id[0]}`, fromName: 'Esimerkki', fromEmail: 'a@example.test', toList: '[]', ccList: '[]', date: `2026-12-${day}T11:09:00Z`, isRead: true, bodyFetched: fetched, ...(fetched ? { bodyText: `Teksti ${id}` } : {}) })
      // Threads 1 to 3 are complete on the helper; thread 4 has only headers.
      const thread = id => ({ id, subject: `Viesti ${id[1]}`, messages: ['a', 'b', 'c', 'd'].map((letter, i) => message(id[1] + letter, 10 + i, id !== 't4')) })
      const wait = (ms, value) => new Promise(resolve => setTimeout(() => resolve(value), ms))
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const calls = {
        GetConversation: id => { window.calls.push(['GetConversation', id, performance.now()]); return wait(window.slow ? 1000 : helperDelay, thread(id)) },
        FetchMessageBodyForAccount: async (_, id) => {
          window.calls.push(['body', id, performance.now()]); window.running++; window.most = Math.max(window.most, window.running)
          await wait(200); window.running--
          return { ...message(id, 10, true) }
        },
      }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row(1), row(2), row(3), row(4), row(5)], GetConversationCount: 5 }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    }, helperDelay)
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const row = n => page.locator('[data-mail-row-key]').filter({ hasText: `Viesti ${n}` })
    await row(1).waitFor()
    await page.waitForTimeout(800)
    const open = async (n, text) => {
      const box = await row(n).boundingBox()
      await page.evaluate(text => {
        window.shown = new Promise(resolve => {
          let from
          addEventListener('mousedown', () => {
            from = performance.now()
            const look = () => document.querySelector('.conversation-viewer-content')?.innerText.includes(text) ? resolve(performance.now() - from) : requestAnimationFrame(look)
            look()
          }, { once: true, capture: true })
        })
      }, text)
      await page.mouse.move(box.x + 200, box.y + box.height / 2)
      await page.mouse.down(); await page.mouse.up()
      return page.evaluate(() => window.shown)
    }
    await t.test('no waiting for a second click', async () => {
      await open(1, 'Teksti 1d') // the dev server compiles the reader on first use
      const ms = await open(5, 'Teksti 5d')
      t.diagnostic(`first open: ${Math.round(ms)} ms, helper answers in ${helperDelay} ms`)
      assert.ok(ms < 190, `${Math.round(ms)} ms`)
    })
    await t.test('a thread whose row was pointed at is already here', async () => {
      const box = await row(2).boundingBox()
      await page.mouse.move(box.x + 200, box.y + box.height / 2); await page.mouse.move(box.x + 204, box.y + box.height / 2)
      await page.waitForTimeout(400)
      await page.evaluate(() => { window.slow = true })
      const ms = await open(2, 'Teksti 2d')
      t.diagnostic(`after pointing at the row: ${Math.round(ms)} ms`)
      assert.ok(ms < 150, `${Math.round(ms)} ms: drawn before the helper answers`)
      await page.evaluate(() => { window.slow = false })
    })
    await t.test('a double click opens one tab', async () => {
      await row(3).dblclick()
      await page.waitForTimeout(500)
      assert.equal(await page.locator('[role="tab"]').filter({ hasText: 'Viesti 3' }).count(), 1)
      await page.keyboard.press('Control+w'); await page.waitForTimeout(200)
    })
    await t.test('missing texts come newest first, a few at a time', async () => {
      await page.evaluate(() => { window.calls = []; window.most = 0 })
      const ms = await open(4, 'Teksti 4d')
      t.diagnostic(`newest of four texts to download at 200 ms each: ${Math.round(ms)} ms`)
      await page.waitForFunction(() => document.querySelector('.conversation-viewer-content').innerText.includes('Teksti 4a'))
      const bodies = await page.evaluate(() => window.calls.filter(call => call[0] === 'body').map(call => call[1]))
      assert.equal(bodies[0], '4d'); assert.deepEqual([...bodies].sort(), ['4a', '4b', '4c', '4d'])
      assert.ok(await page.evaluate(() => window.most) <= 3)
      assert.ok(ms < 450, `${Math.round(ms)} ms`)
    })
  } finally { await browser?.close(); server.kill() }
})
