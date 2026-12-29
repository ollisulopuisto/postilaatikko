// Selkeä's Settings page: a window drawn over the app's own, dragged by its
// title row and never modal. While it has the focus, its keys are its own.
// Full App with a made-up backend; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { join } from 'node:path'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const ARCHIVE = 'mail.archiveAndMarkRead'

test('Settings is a window beside the mail: dragged, never in the way, and its keys are its own', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5605', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5605')).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 149) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 } })
    const errors = []; page.on('pageerror', err => errors.push(err.message))
    await page.addInitScript(() => {
      const handlers = new Map()
      window.__emit = (name, data) => { for (const fn of handlers.get(name) || []) fn(data) }
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, fn) => { handlers.set(name, [...handlers.get(name) || [], fn]); return () => {} } : () => Promise.resolve() })
      const make = (id, minutes) => ({ threadId: id, accountId: 'demo', folderId: 'inbox', subject: `Fixture ${id}`, snippet: 'Synthetic row', latestDate: new Date(Date.UTC(2026, 10, 18, 12, 60 - minutes)).toISOString(), messageIds: [`msg-${id}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Fixture sender', email: 'fixture@example.test' }] })
      window.__rows = [make('one', 1), make('two', 2), make('three', 3), make('four', 4)]
      window.__archived = []
      const archive = ids => { window.__archived.push(...ids); window.__rows = window.__rows.filter(row => !ids.includes(`msg-${row.threadId}`)); return Promise.resolve({ operationId: 'op-1', atomic: true }) }
      const data = {
        IsReady: true, DraftHistoryTree: { nodes: [], draftKey: 'fixture', headNodeId: '' }, GetMessageListDensity: 'standard', GetThemeMode: 'dark', GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }],
        GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }],
      }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => {
        window.__calls?.push(key)
        if (key === 'GetConversations') { const offset = args[2] || 0; const limit = args[3] || 50; return Promise.resolve(structuredClone(window.__rows.slice(offset, offset + limit))) }
        if (key === 'GetConversationCount') return Promise.resolve(window.__rows.length)
        if (key === 'GetConversation') {
          const id = args[0]; const row = window.__rows.find(row => row.threadId === id)
          if (!row) return Promise.resolve(null)
          return Promise.resolve({ id: row.threadId, subject: row.subject, messages: [{ id: `msg-${row.threadId}`, accountId: 'demo', folderId: 'inbox', threadId: row.threadId, subject: row.subject, fromName: 'Fixture sender', fromEmail: 'fixture@example.test', toList: [], ccList: [], date: row.latestDate, bodyText: `Body ${row.threadId}`, isRead: true }] })
        }
        if (key === 'ResolveMailActionTarget') { const t = args[0] || {}; return Promise.resolve((t.messages || []).map(ref => ref.messageId)) }
        if (key === 'ArchiveAndMarkReadWithUndo' || key === 'ArchiveAndMarkReadFromFolderWithUndo' || key === 'ArchiveWithUndo' || key === 'ArchiveFromFolderWithUndo') return archive(args[0])
        return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
      } }) } }
    })
    await page.goto('http://127.0.0.1:5605', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const reader = page.locator('.spark-viewer-scroll')
    const panel = page.locator('.settings-window')
    const archived = () => page.evaluate(() => window.__archived)
    const place = async () => { const box = await panel.boundingBox(); return [Math.round(box.x), Math.round(box.y)] }
    const focusInside = () => panel.evaluate(element => element.contains(document.activeElement))
    const drag = async (from, dx, dy) => { await page.mouse.move(...from); await page.mouse.down(); await page.mouse.move(from[0] + dx / 2, from[1] + dy / 2); await page.mouse.move(from[0] + dx, from[1] + dy); await page.mouse.up() }
    const grip = async () => { const box = await panel.locator('.settings-title').boundingBox(); return [box.x + 200, box.y + 15] }
    const capture = async name => { if (process.env.POSTI_BROWSER_CAPTURE_DIR) await page.screenshot({ path: join(process.env.POSTI_BROWSER_CAPTURE_DIR, `${name}.png`) }) }

    await row('one').click()
    await reader.getByText('Body one').waitFor()
    await page.keyboard.press('Meta+Comma')
    await panel.waitFor(); await panel.getByRole('tab').first().waitFor()
    await page.waitForFunction(() => document.activeElement?.getAttribute('role') === 'tab')
    await capture('open')

    // Nothing is laid over the mail: it can be read and used beside the window.
    assert.equal(await panel.getAttribute('aria-modal'), 'false')
    assert.equal(await page.evaluate(() => document.elementFromPoint(5, innerHeight - 5)?.closest('[data-dialog-overlay]') ?? null), null, 'nothing dims the app')
    assert.ok(await panel.getAttribute('aria-labelledby'))

    // The title row moves it, by exactly as much as the pointer.
    const start = await place()
    assert.ok(Math.abs(start[0] * 2 + (await panel.boundingBox()).width - 1360) <= 2, 'it opens in the middle')
    await drag(await grip(), 180, 90)
    assert.deepEqual(await place(), [start[0] + 180, start[1] + 90], 'the title row drags the window')
    await capture('moved')
    const search = await panel.getByRole('searchbox').boundingBox()
    await drag([search.x + 20, search.y + 10], 60, 60)
    assert.deepEqual(await place(), [start[0] + 180, start[1] + 90], 'the search field does not')
    // It cannot be lost outside the app's window.
    await drag(await grip(), 3000, 3000)
    const title = await panel.locator('.settings-title').boundingBox()
    assert.ok(title.x < 1360 - 100 && title.y + 30 < 900, 'its title row stays in sight')
    await drag([title.x + 60, title.y + 15], -3000, -3000)
    assert.equal((await place())[1], 0, 'nor above the top')
    const left = await panel.boundingBox(); assert.ok(left.x + left.width > 300)
    await drag([20, 15], 700, 100)
    assert.ok((await place())[0] > 0, 'and it can be dragged back')

    // While it has the focus its keys do nothing to the mail behind it.
    await panel.getByRole('tab', { selected: true }).focus()
    await page.keyboard.press('e'); await page.keyboard.press('Delete'); await page.keyboard.press('ArrowDown')
    assert.deepEqual(await archived(), [])
    await page.keyboard.press('Meta+2')
    const density = panel.locator('#settings-density'); await density.waitFor()
    assert.equal(await focusInside(), true)
    const menu = id => page.evaluate(async id => !!(await import('/src/lib/nativeMenu.ts')).actionTarget(id), id)
    assert.equal(await menu(ARCHIVE), false, 'nor does the menu bar')
    // A control that goes away under the focus does not hand the keys over.
    await page.evaluate(() => document.activeElement.blur())
    await page.keyboard.press('e'); await page.keyboard.press('Delete'); await page.waitForTimeout(300)
    assert.deepEqual(await archived(), [], 'keys still belong to Settings when nothing has the focus')
    await reader.getByText('Body one').waitFor()

    // A change is seen in the list at once.
    const height = async () => (await row('two').boundingBox()).height
    const before = await height()
    await density.selectOption('compact')
    await page.waitForFunction(old => [...document.querySelectorAll('[data-mail-row-key]')].at(1).getBoundingClientRect().height < old, before, { timeout: 3000 })
    await capture('changed')

    // A click on the mail gives the keys to the mail, and Settings stays open.
    await row('two').click(); await reader.getByText('Body two').waitFor()
    await page.waitForFunction(() => !document.querySelector('.settings-window').hasAttribute('data-has-keys'))
    await capture('mail-has-keys')
    assert.equal(await menu(ARCHIVE), true)
    await page.keyboard.press('e'); await page.waitForFunction(() => window.__archived.length === 1)
    assert.deepEqual(await archived(), ['msg-two'])
    assert.equal(await panel.count(), 1)

    // The same command brings the keys back to the open window.
    await page.keyboard.press('Meta+Comma')
    await page.waitForFunction(() => document.querySelector('.settings-window').contains(document.activeElement))
    assert.equal(await panel.count(), 1)
    await page.keyboard.press('e'); await page.waitForTimeout(200); assert.deepEqual(await archived(), ['msg-two'])
    // F6 goes to the mail without closing it.
    await page.keyboard.press('F6')
    assert.equal(await focusInside(), false); assert.equal(await panel.count(), 1)
    await page.keyboard.press('Meta+Comma')
    await page.waitForFunction(() => document.querySelector('.settings-window').contains(document.activeElement))

    // What it opens has the keys too, and Esc closes one thing at a time.
    const sheetButton = panel.locator('button', { hasText: '…' }).first(); await sheetButton.click()
    const sheet = page.locator('.settings-sheet'); await sheet.waitFor(); await page.waitForTimeout(250)
    await page.keyboard.press('e'); await page.keyboard.press('Delete')
    assert.deepEqual(await archived(), ['msg-two'])
    await page.keyboard.press('Escape'); await sheet.waitFor({ state: 'detached' })
    assert.equal(await panel.count(), 1); await reader.locator('[data-message-id]').first().waitFor()
    await page.waitForFunction(() => document.querySelector('.settings-window').contains(document.activeElement))
    const last = await place()
    await page.keyboard.press('Escape'); await panel.waitFor({ state: 'detached' })
    assert.equal(await reader.locator('[data-message-id]').count(), 1, 'the open mail stays open')

    // It opens where it was left, and ⌘W closes it too.
    await page.keyboard.press('Meta+Comma'); await panel.waitFor(); assert.deepEqual(await place(), last)
    await page.waitForFunction(() => document.querySelector('.settings-window').contains(document.activeElement))
    // A smaller app window keeps it in sight.
    await page.setViewportSize({ width: 700, height: 500 })
    await page.waitForFunction(() => { const box = document.querySelector('.settings-title').getBoundingClientRect(); return box.left < innerWidth - 100 && box.top < innerHeight - 30 && box.top >= 0 })
    await page.setViewportSize({ width: 1360, height: 900 })
    await page.keyboard.press('Meta+w'); await panel.waitFor({ state: 'detached' })

    // Beside a letter that is being written, ⌘Enter in Settings or in what it
    // opened does not send, and Esc does not close the letter.
    await page.keyboard.press('c'); const letter = page.locator('[data-composer-root]'); await letter.waitFor()
    await page.evaluate(() => { window.__calls = [] })
    await letter.locator('input[type=email]').first().fill('someone@example.test')
    await page.keyboard.press('Meta+Comma'); await panel.waitFor()
    await page.waitForFunction(() => document.querySelector('.settings-window').contains(document.activeElement))
    // Leaving the address asks for a sender suggestion, which sends nothing.
    await page.waitForFunction(() => window.__calls.includes('SuggestSender'))
    await page.keyboard.press('Meta+Enter')
    await sheetButton.click(); await sheet.waitFor(); await page.waitForTimeout(250); await page.keyboard.press('Meta+Enter')
    await page.keyboard.press('Escape'); await sheet.waitFor({ state: 'detached' }); assert.equal(await letter.count(), 1)
    await page.keyboard.press('Escape'); await panel.waitFor({ state: 'detached' }); assert.equal(await letter.count(), 1)
    await page.waitForTimeout(300)
    assert.deepEqual(await page.evaluate(() => window.__calls.filter(name => /Send|Dispatch/i.test(name) && !/^(Get|List|Is|Suggest)/.test(name))), [])
    assert.equal(await page.getByRole('alertdialog').count(), 0, 'nor does it ask anything')
    assert.deepEqual(errors, [])
  } finally { await browser?.close(); server.kill() }
})
