// Owner 2026-12-24: archiving got slower the more rows were loaded. Two things
// went through the whole page again and again: the menu bar's "is a composer
// open" question, asked for every command, and the open row's marker, which
// restyled every row to colour one. Counted here, because times vary by machine.
// Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5516

test('archiving a mail does not go through the whole page', { skip: !browserModule, timeout: 120000 }, async t => {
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
      window.searches = 0; window.menuStates = 0; window.archived = 0
      for (const [owner, name] of [[Document.prototype, 'querySelector'], [Document.prototype, 'querySelectorAll']]) {
        const find = owner[name]
        owner[name] = function (selector) { if (selector === '[data-composer-root]') window.searches++; return find.call(this, selector) }
      }
      // The menu bar reads the page once per state it works out.
      const views = Document.prototype.querySelector
      Document.prototype.querySelector = function (selector) { if (selector === '[data-native-view]') window.menuStates++; return views.call(this, selector) }
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      let rows = Array.from({ length: 12 }, (_, i) => ({ threadId: `t${i + 1}`, accountId: 'demo', folderId: 'inbox', subject: `Viesti ${i + 1}.`, snippet: 'Hei', latestDate: new Date(Date.UTC(2026, 11, 20) - i * 3600000).toISOString(), messageIds: [`m${i + 1}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] }))
      const archive = async ids => { window.archived++; rows = rows.filter(row => !ids.includes(row.messageIds[0])); return { operationId: ids[0], atomic: true } }
      const calls = {
        GetConversations: async () => rows, GetConversationCount: async () => rows.length,
        GetConversation: async id => ({ id, subject: `Viesti ${id.slice(1)}.`, messages: [{ id: `m${id.slice(1)}`, accountId: 'demo', folderId: 'inbox', threadId: id, subject: `Viesti ${id.slice(1)}.`, fromName: 'Esimerkki', fromEmail: 'a@example.test', toList: '[]', ccList: '[]', date: '2026-12-19T11:09:00Z', isRead: true, bodyFetched: true, bodyText: `Teksti ${id}` }] }),
        ResolveMailActionTarget: async target => (target?.messages || []).map(ref => ref.messageId),
        ArchiveWithUndo: archive, ArchiveFromFolderWithUndo: archive, ArchiveAndMarkReadWithUndo: archive, ArchiveAndMarkReadFromFolderWithUndo: archive,
      }
      const folder = { id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' },
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }] }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const row = n => page.locator('[data-mail-row-key]').filter({ hasText: `Viesti ${n}.` })
    await row(1).click()
    await page.getByText('Teksti t1').waitFor() // the dev server compiles the reader on first use
    await page.waitForTimeout(500)
    // Written to the list, the colour restyles every row in it.
    await page.evaluate(() => {
      window.listWrites = 0
      const write = CSSStyleDeclaration.prototype.setProperty
      CSSStyleDeclaration.prototype.setProperty = function (name, ...rest) {
        if (name === '--open-marker-fade' && [...document.querySelectorAll('*')].some(el => el.style === this && el.querySelector('[data-mail-row-key]'))) window.listWrites++
        return write.call(this, name, ...rest)
      }
      window.searches = 0; window.menuStates = 0
    })
    await page.keyboard.press('e')
    await page.getByText('Teksti t2').waitFor()
    await page.waitForTimeout(600)

    await t.test('the menu bar looks for a composer once per state', async () => {
      const { searches, menuStates, archived } = await page.evaluate(() => ({ searches: window.searches, menuStates: window.menuStates, archived: window.archived }))
      assert.equal(archived, 1); assert.ok(menuStates > 0)
      assert.ok(searches <= 2 * menuStates + 5, `${searches} searches for ${menuStates} menu states`)
    })
    await t.test('the open row is coloured without touching the others', async () => {
      assert.equal(await page.evaluate(() => window.listWrites), 0)
      await page.keyboard.press('ArrowDown') // active and open part: the colour shows on the open one
      await page.waitForTimeout(500)
      assert.equal(await page.evaluate(() => window.listWrites), 0)
      // The open row has the accent; the fade it has while mail is selected is
      // measured and written, and only on that row.
      const look = n => row(n).evaluate(el => ({ fill: getComputedStyle(el).backgroundColor, fade: el.style.getPropertyValue('--open-marker-fade') }))
      const [open, other] = [await look(2), await look(4)]
      assert.match(open.fade, /linear-gradient/, 'open row')
      assert.notEqual(open.fill, 'rgba(0, 0, 0, 0)', 'open row')
      assert.deepEqual(other, { fill: 'rgba(0, 0, 0, 0)', fade: '' })
    })
    await t.test('an open composer still turns the mail commands off', async () => {
      const off = await page.evaluate(async () => {
        const { actionTarget } = await import('/src/lib/nativeMenu.ts')
        const composer = document.createElement('div')
        const before = !!actionTarget('nav.checkAll')
        await Promise.resolve()
        composer.dataset.composerRoot = ''; composer.textContent = 'x'; document.body.append(composer)
        const during = !!actionTarget('nav.checkAll')
        await Promise.resolve()
        composer.remove()
        return [before, during, !!actionTarget('nav.checkAll')]
      })
      assert.deepEqual(off, [true, false, true])
    })
  } finally { await browser?.close(); server.kill() }
})
