// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Owner 2026-12-14: Done's fill sat off its icon. Owner 2026-12-23: at most
// nine commands are visible, on a level of their own (Selkeä).
// The list has two states: the ACTIVE row (list keys act on it; mouse
// movement and arrow keys move it) and the OPEN message (the reading pane;
// only click or Enter changes it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('reading-pane toolbar: nine soft buttons on one row and the rest in the menu', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5229', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5229')).ok) break } catch { /* starting */ }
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
      window.__rows = [make('one', 1), { ...make('two', 2), isStarred: true }, make('three', 3), make('four', 4)]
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
          return Promise.resolve({ id: row.threadId, subject: row.subject, messages: [{ id: `msg-${row.threadId}`, accountId: 'demo', folderId: 'inbox', threadId: row.threadId, subject: row.subject, fromName: 'Fixture sender', fromEmail: 'fixture@example.test', toList: [], ccList: [], date: row.latestDate, bodyText: `Body ${row.threadId}`, isRead: true, isStarred: !!row.isStarred }] })
        }
        if (key === 'ResolveMailActionTarget') { const t = args[0] || {}; return Promise.resolve((t.messages || []).map(ref => ref.messageId)) }
        if (key === 'ArchiveAndMarkReadWithUndo' || key === 'ArchiveAndMarkReadFromFolderWithUndo' || key === 'ArchiveWithUndo' || key === 'ArchiveFromFolderWithUndo') return archive(args[0])
        return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
      } }) } }
    })
    await page.goto('http://127.0.0.1:5229', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const pane = page.locator('.spark-viewer-scroll')
    await row('one').click()
    await pane.getByText('Body one').waitFor()
    if (process.env.POSTI_TOOLBAR_SHOT) await page.locator('.spark-viewer-toolbar').screenshot({ path: process.env.POSTI_TOOLBAR_SHOT })
    const offCentre = await page.evaluate(() => [...document.querySelectorAll('.spark-viewer-toolbar button')].filter(b => b.offsetWidth && b.querySelector('svg')).map(b => {
      const r = b.getBoundingClientRect(); const i = b.querySelector('svg').getBoundingClientRect()
      return { label: b.getAttribute('aria-label'), dx: Math.abs((r.left + r.right) / 2 - (i.left + i.right) / 2), dy: Math.abs((r.top + r.bottom) / 2 - (i.top + i.bottom) / 2) }
    }).filter(x => x.dx > 1 || x.dy > 1).map(x => x.label))
    assert.deepEqual(offCentre, [], 'every icon centred in its button')
    const toolbar = page.getByRole('toolbar', { name: 'Message actions' })
    const buttons = () => toolbar.getByRole('button').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label')))
    assert.equal((await buttons()).length, 10, 'nine commands and the menu')
    // The controls stand on a level of their own beside the list.
    const colours = () => page.evaluate(() => ['.spark-viewer-toolbar', '.spark-message-list', '.viewer-toolbar-action'].map(name => getComputedStyle(document.querySelector(name)).backgroundColor))
    for (const theme of ['dark', 'light']) {
      await page.evaluate(name => document.documentElement.setAttribute('data-theme', name), theme)
      assert.equal(new Set(await colours()).size, 3, `${theme}: toolbar, list and button differ`)
      assert.equal(await rows.first().evaluate(node => getComputedStyle(node).borderTopLeftRadius), '6px', `${theme}: rows are cards`)
    }
    // Everything else is in the menu, and works from there.
    await toolbar.getByRole('button', { name: 'More actions' }).click()
    const items = await page.getByRole('menuitem').allInnerTexts()
    for (const name of ['Star', 'Conversation', 'Traditional', 'Focus thread', 'Print']) assert.ok(items.some(text => text.includes(name)), `${name} in ${items}`)
    await page.getByRole('menuitem', { name: 'Traditional' }).click()
    await page.locator('.conversation-bubble').waitFor({ state: 'detached' })
    await toolbar.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Conversation' }).click()
    await page.locator('.conversation-bubble').waitFor()
    // One date per message: beside the avatar.
    assert.equal(await page.locator('.bubble-heading').getByText(/2026/).evaluateAll(nodes => nodes.filter(node => node.getBoundingClientRect().width > 2).length), 0)
    // All rows are in one folder, so none says so.
    assert.equal(await rows.locator('[title^="In "]').count(), 0)
    // Star has no button, so a starred message says so itself.
    assert.equal(await rows.getByRole('img', { name: 'Starred' }).count(), 1)
    assert.equal(await pane.getByRole('img', { name: 'Starred' }).count(), 0)
    await row('two').click(); await pane.getByText('Body two').waitFor()
    await pane.getByRole('heading', { name: /Fixture two/ }).getByRole('img', { name: 'Starred' }).waitFor()
    // A focused thread shows its way out.
    await toolbar.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Focus thread' }).click()
    await toolbar.getByRole('button', { name: 'Exit focus mode' }).click()
    // Narrow: one row, and what does not fit is in the menu.
    const height = (await toolbar.boundingBox()).height
    await page.setViewportSize({ width: 800, height: 900 })
    await page.waitForTimeout(400)
    const narrow = await buttons()
    assert.ok(narrow.length < 10 && narrow.includes('Done') && narrow.includes('Reply') && narrow.at(-1) === 'More actions', String(narrow))
    assert.equal((await toolbar.boundingBox()).height, height, 'still one row')
    assert.equal(await toolbar.evaluate(node => node.scrollWidth <= node.clientWidth), true)
    await toolbar.getByRole('button', { name: 'More actions' }).click()
    assert.ok((await page.getByRole('menuitem').allInnerTexts()).some(text => text.includes('unread')), 'the button that left is in the menu')
    assert.equal(errors.length, 0, errors.join('\n'))
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
