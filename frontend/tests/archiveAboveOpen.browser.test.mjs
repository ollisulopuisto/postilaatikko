// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Owner report 2026-12-14: reading a message, archiving the row above it
// (hover + E) reloaded the reading pane and lost focus.
// The list has two states: the ACTIVE row (list keys act on it; mouse
// movement and arrow keys move it) and the OPEN message (the reading pane;
// only click or Enter changes it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('archiving the row just above the open message leaves the reading pane alone', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5227', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5227')).ok) break } catch { /* starting */ }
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
      window.__rows = [make('one', 1), make('two', 2), make('three', 3), make('four', 4), make('five', 5), make('six', 6)]
      window.__archived = []
      const archive = ids => { window.__archived.push(...ids); window.__rows = window.__rows.filter(row => !ids.includes(`msg-${row.threadId}`)); return Promise.resolve({ operationId: 'op-1', atomic: true }) }
      const data = {
        IsReady: true, GetThemeMode: 'dark', GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }],
        GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }],
      }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => {
        if (key === 'GetConversations') { const offset = args[2] || 0; const limit = args[3] || 50; return Promise.resolve(structuredClone(window.__rows.slice(offset, offset + limit))) }
        if (key === 'GetConversationCount') return Promise.resolve(window.__rows.length)
        if (key === 'GetConversation') {
          const id = args[0]; const row = window.__rows.find(row => row.threadId === id)
          if (!row) return Promise.resolve(null)
          return Promise.resolve({ id: row.threadId, subject: row.subject, messages: [{ id: `msg-${row.threadId}`, accountId: 'demo', folderId: 'inbox', threadId: row.threadId, subject: row.subject, fromName: 'Fixture sender', fromEmail: 'fixture@example.test', toList: [], ccList: [], date: row.latestDate, bodyFetched: false, isRead: true }] })
        }
        if (key === 'FetchMessageBodyForAccount') {
          window.__bodyFetches = (window.__bodyFetches || 0) + 1
          const id = args[1].replace('msg-', ''); const row = window.__rows.find(row => row.threadId === id)
          return Promise.resolve({ id: args[1], accountId: 'demo', folderId: 'inbox', threadId: id, subject: row?.subject, fromName: 'Fixture sender', fromEmail: 'fixture@example.test', toList: [], ccList: [], date: row?.latestDate, bodyText: `Body ${id}`, bodyFetched: true, isRead: true })
        }
        if (key === 'SnoozeConversationWithUndo') { window.__rows = window.__rows.filter(row => row.threadId !== args[1]); return Promise.resolve({ changed: true, operationId: 'op-2' }) }
        if (key === 'ResolveMailActionTarget') { const t = args[0] || {}; return Promise.resolve((t.messages || []).map(ref => ref.messageId)) }
        if (key === 'ArchiveAndMarkReadWithUndo' || key === 'ArchiveAndMarkReadFromFolderWithUndo' || key === 'ArchiveWithUndo' || key === 'ArchiveFromFolderWithUndo') return archive(args[0])
        return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
      } }) } }
    })
    await page.goto('http://127.0.0.1:5227', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const state = () => rows.evaluateAll(nodes => nodes.map(node => `${node.textContent.match(/Fixture (\w+)/)[1]}${node.dataset.active === 'true' ? '*' : ''}${node.dataset.open === 'true' ? '!' : ''}`).join(' '))
    const pane = page.locator('.spark-viewer-scroll')

    await row('two').click()
    await pane.getByText('Body two').waitFor()
    await page.evaluate(() => {
      window.__spinner = false
      new MutationObserver(() => { if (/Downloading message content/.test(document.querySelector('.spark-viewer-scroll')?.textContent || '')) window.__spinner = true }).observe(document.body, { subtree: true, childList: true, characterData: true })
    })
    const fetchesBefore = await page.evaluate(() => window.__bodyFetches)
    const box = await row('one').boundingBox()
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 4 })
    await page.waitForTimeout(250)
    assert.equal(await state(), 'one* two! three four five six', 'hover activates the row above')
    await page.keyboard.press('t'); await page.keyboard.press('e')
    await page.waitForTimeout(1200)
    assert.deepEqual(await page.evaluate(() => window.__archived), ['msg-one'])
    assert.equal(await state(), 'two*! three four five six', 'the open row becomes active too')
    assert.equal(await page.evaluate(() => window.__spinner), false, 'the open message never falls back to "Downloading message content"')
    assert.equal(await page.evaluate(() => window.__bodyFetches), fetchesBefore, 'its body is not downloaded again')
    await pane.getByText('Body two').waitFor()
    // The list stays with the mail while its row says what was done, but a quick second E takes the next one.
    await page.keyboard.press('e'); await page.waitForTimeout(120)
    assert.match(await state(), /^two\*! /, 'the mail acted on is active while its row says what was done')
    assert.equal(await page.locator('[data-row-stamp]').count(), 1)
    await page.keyboard.press('e'); await page.waitForTimeout(1200)
    assert.deepEqual(await page.evaluate(() => window.__archived), ['msg-one', 'msg-two', 'msg-three'])
    assert.equal(await state(), 'four*! five six')
    // Snoozed mail goes the same way, and the list moves on by one mail, not two.
    await page.keyboard.press('h')
    await page.getByRole('dialog').getByRole('button', { name: 'Snooze', exact: true }).click()
    await page.waitForTimeout(150)
    assert.equal(await page.locator('[data-row-stamp=snooze]').count(), 1)
    await page.waitForTimeout(1200)
    assert.equal(await state(), 'five*! six')
    assert.equal(errors.length, 0, errors.join('\n'))
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
