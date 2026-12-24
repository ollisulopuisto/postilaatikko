// Owner 2026-12-24, speed: a mail that was pointed at is drawn once, at once,
// and is not torn down when the helper confirms that nothing changed. Full App
// with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5515

test('an opened mail is drawn once', { skip: !browserModule, timeout: 120000 }, async t => {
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
    await page.addInitScript(() => {
      if (window !== window.top) return
      window.calls = []; window.wait = 20; window.version = 1; window.frames = 0
      // Every drawing of a mail puts a new document into its frame.
      const srcdoc = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, 'srcdoc')
      Object.defineProperty(HTMLIFrameElement.prototype, 'srcdoc', { ...srcdoc, set(value) { window.frames++; srcdoc.set.call(this, value) } })
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const row = n => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Viesti ${n}`, snippet: 'Hei', latestDate: `2026-12-${20 - n}T11:09:00Z`, messageIds: [`m${n}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] })
      // Mail 2 cannot be split, so its original is shown; the helper cannot
      // tell about mail 4 yet, so it is asked about at every opening.
      const html = n => `<table width="600"><tr><td bgcolor="#eeeeee"><b>Teksti ${n} versio ${window.version}</b></td></tr></table>`
      const later = (name, id, make) => { window.calls.push(`${name} ${id}`); return new Promise(resolve => setTimeout(() => resolve(make()), name === 'split' ? Math.min(window.wait, 20) : window.wait)) }
      const calls = {
        GetConversation: id => later('thread', id, () => ({ id, subject: `Viesti ${id[1]}`, messages: [{ id: `m${id[1]}`, accountId: 'demo', folderId: 'inbox', threadId: id, subject: `Viesti ${id[1]}`, fromName: 'Esimerkki', fromEmail: 'a@example.test', toList: '[]', ccList: '[]', date: '2026-12-19T11:09:00Z', isRead: true, bodyFetched: true, bodyHtml: html(id[1]) }] })),
        GetReplyContent: (_, id) => later('split', id, () => id === 'm2' || id === 'm4' ? { result: { status: id === 'm2' ? 'fallback' : 'unavailable' } } : { result: { status: 'extracted', blocks: [{ id: 'b0', kind: 'authored', format: 'html', content: html(id[1]) }] } }),
      }
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row(1), row(2), row(3), row(4)], GetConversationCount: 4 }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const row = n => page.locator('[data-mail-row-key]').filter({ hasText: `Viesti ${n}` })
    await row(1).waitFor()
    await page.waitForTimeout(800)
    const mail = text => page.frameLocator('.conversation-viewer-content iframe').getByText(text)
    const point = async n => {
      const box = await row(n).boundingBox()
      await page.mouse.move(box.x + 200, box.y + box.height / 2); await page.mouse.move(box.x + 204, box.y + box.height / 2)
      await page.waitForFunction(n => window.calls.includes(`split m${n}`), n)
      await page.waitForTimeout(150)
      await page.evaluate(() => { window.calls = []; window.frames = 0; window.wait = 700 })
    }
    await row(4).click(); await mail('Teksti 4').waitFor() // the dev server compiles the reader on first use

    for (const [n, name] of [[1, 'split'], [2, 'original']]) {
      await t.test(`pointed at, then opened: ${name}`, async () => {
        await page.evaluate(() => { window.wait = 20 })
        await point(n)
        await page.mouse.down(); await page.mouse.up()
        await mail(`Teksti ${n} versio 1`).waitFor({ timeout: 500 }) // before the helper answers
        await page.waitForTimeout(1100)
        assert.deepEqual(await page.evaluate(() => window.calls), [`thread t${n}`], 'checked once, split not asked again')
        assert.equal(await page.evaluate(() => window.frames), 1, 'drawn once')
      })
    }
    await t.test('opened again without a kept split: still drawn once', async () => {
      await page.evaluate(() => { window.wait = 20 })
      await row(1).click(); await mail('Teksti 1').waitFor()
      await page.mouse.move(5, 5); await page.waitForTimeout(300)
      await page.evaluate(() => { window.calls = []; window.frames = 0; window.wait = 300 })
      await row(4).evaluate(el => el.dispatchEvent(new MouseEvent('click', { bubbles: true })))
      await mail('Teksti 4').waitFor()
      await page.waitForTimeout(700)
      assert.deepEqual((await page.evaluate(() => window.calls)).sort(), ['split m4', 'thread t4'])
      assert.equal(await page.evaluate(() => window.frames), 1, 'drawn once')
    })
    await t.test('a text that did change is drawn again', async () => {
      await page.evaluate(() => { window.wait = 20 })
      await point(3)
      await page.evaluate(() => { window.version = 2; window.wait = 50 })
      await page.mouse.down(); await page.mouse.up()
      await mail('Teksti 3 versio 2').waitFor({ timeout: 3000 })
    })
  } finally { await browser?.close(); server.kill() }
})
