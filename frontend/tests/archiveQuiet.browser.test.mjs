// Owner report 2026-12-23: archiving redrew the list and then claimed "3 new",
// although a refresh brought nothing. Full App with a slow synthetic helper;
// never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5264

test('an archived row leaves at once, nothing else moves and no new mail is claimed', { skip: !browserModule, timeout: 240000 }, async t => {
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
    for (const mode of ['chronological', 'categories', 'virtual', 'search']) await t.test(mode, async () => {
      const page = await browser.newPage({ viewport: { width: 1360, height: 900 } })
      const errors = []; page.on('pageerror', err => errors.push(err.message))
      await page.addInitScript(mode => {
        localStorage.setItem('eterno-mail:inbox-display', mode === 'categories' ? mode : 'chronological')
        const handlers = new Map(), wait = ms => new Promise(resolve => setTimeout(resolve, ms))
        window.__emit = (name, data) => { for (const fn of handlers.get(name) || []) fn(data) }
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, fn) => { handlers.set(name, [...handlers.get(name) || [], fn]); return () => {} } : () => Promise.resolve() })
        const make = (n, minutes) => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Aihe ${n}.`, snippet: 'Hei', latestDate: new Date(Date.UTC(2026, 11, 22, 12, 0) - minutes * 60000).toISOString(), messageIds: [`m${n}`], messageCount: 1, unreadCount: 1, participants: [{ name: 'Fixture', email: 'fixture@gmail.com' }] })
        window.__rows = Array.from({ length: 70 }, (_, i) => make(i + 1, i))
        window.__make = make; window.__fail = false; window.__pills = []
        const synced = () => window.__emit('folder:synced', { accountId: 'demo', folderId: 'inbox' })
        const archive = async ids => {
          await wait(1500) // the owner's helper: 0.6 s typically, up to 2 s
          if (window.__fail) throw new Error('helper is away')
          const operationId = `op-${ids[0]}`; window.__undo = window.__rows
          window.__rows = window.__rows.filter(row => !ids.includes(row.messageIds[0]))
          window.__emit('mail:reconciled', { operationId, state: 'sent', affected: ids.map(messageId => ({ accountId: 'demo', folderId: 'inbox', messageId })) })
          setTimeout(synced, 500)
          return { operationId, atomic: true }
        }
        // A virtual folder and a search page through the provider, whose answer can
        // still hold a row for a while after the helper has confirmed the action.
        const search = async ({ cursor, limit }) => {
          window.__asked = (window.__asked || 0) + 1
          const held = window.__stale || window.__rows, from = Number(cursor || 0)
          await wait(120)
          return { conversations: structuredClone(held.slice(from, from + limit)), cursor: from + limit < held.length ? String(from + limit) : '', issues: [] }
        }
        const calls = {
          UndoOperation: async operationId => { window.__rows = window.__undo; window.__emit('mail:reconciled', { operationId, state: 'undone', affected: [{ accountId: 'demo', folderId: 'inbox' }] }); return 'arkistointi' },
          SearchMail: search, GetVirtualFolderCachedView: async () => null,
          GetUnifiedFolderConversations: async (_, offset, limit) => { await wait(60); return structuredClone(window.__rows.slice(offset, offset + limit)) },
          GetUnifiedFolderCount: async () => window.__rows.length,
          GetConversation: async (...args) => { const row = window.__rows.find(item => args.includes(item.threadId)); return row && { threadId: row.threadId, subject: row.subject, messages: [{ id: row.messageIds[0], accountId: 'demo', folderId: 'inbox', threadId: row.threadId, subject: row.subject, fromName: 'Fixture', fromEmail: 'fixture@gmail.com', toList: '[]', ccList: '[]', date: row.latestDate, bodyText: `Teksti ${row.threadId}.`, bodyFetched: true, isRead: !row.unreadCount }] } },
          MarkAsRead: async ids => { for (const row of window.__rows) if (ids.includes(row.messageIds[0])) row.unreadCount = 0; window.__emit('messages:readChanged', { messageIds: ids, isRead: true }) },
          ResolveMailActionTarget: async target => (target?.messages || []).map(ref => ref.messageId),
          ArchiveWithUndo: archive, ArchiveFromFolderWithUndo: archive, ArchiveAndMarkReadWithUndo: archive, ArchiveAndMarkReadFromFolderWithUndo: archive,
        }
        const folder = { id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }
        const virtual = mode === 'virtual'
        const data = { IsReady: true, GetVirtualFolders: [{ id: 'v1', name: 'Kaikki', folderIds: ['inbox'] }], GetThemeMode: 'dark', GetLanguage: 'fi', GetMarkAsReadDelay: 0, GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: virtual ? { selectedAccountId: 'virtual', selectedFolderId: 'v1', selectedFolderName: 'Kaikki', selectedFolderType: 'virtual' } : { selectedAccountId: 'unified', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }] }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
        document.addEventListener('DOMContentLoaded', () => new MutationObserver(() => { for (const node of document.querySelectorAll('.spark-message-list [role="status"] button')) { const text = node.textContent.trim(); if (window.__pills.at(-1) !== text) window.__pills.push(text) } }).observe(document.body, { subtree: true, childList: true, characterData: true }))
      }, mode)
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
      const row = n => rows.filter({ hasText: `Aihe ${n}.` })
      const order = () => rows.evaluateAll(nodes => nodes.map(node => node.textContent.match(/Aihe (\d+)\./)[1]))
      const pane = page.locator('.spark-viewer-scroll')
      if (mode === 'search') { await searchResults(page, { rows, row, order, pane }); assert.deepEqual(errors, []); await page.close(); return }
      await row(3).click()
      await pane.getByText('Teksti t3.').waitFor()
      await page.waitForTimeout(600)
      await page.evaluate(() => { window.__pills = []; for (const node of document.querySelectorAll('[data-mail-row-key]')) node.__same = true })
      const before = await order()
      if (mode === 'virtual') await page.evaluate(() => { window.__stale = structuredClone(window.__rows) })

      await page.keyboard.press('e')
      // Well before the helper's answer.
      await page.waitForTimeout(1050)
      assert.deepEqual(await order(), before.filter(id => id !== '3'), 'only the archived row left')
      await pane.getByText('Teksti t4.').waitFor({ timeout: 150 })
      // The next one can be archived without waiting for the first.
      await page.keyboard.press('e')
      await page.waitForTimeout(3200)
      const after = await order()
      assert.ok(!after.includes('3') && !after.includes('4'))
      const kept = before.filter(id => !['3', '4'].includes(id))
      assert.deepEqual(after.slice(0, kept.length), kept, 'the rest stay in their order')
      assert.equal(await rows.evaluateAll(nodes => nodes.filter(node => node.__same).length), kept.length, 'and are the same elements, not drawn anew')
      await pane.getByText('Teksti t5.').waitFor()
      assert.deepEqual((await page.evaluate(() => window.__pills)).filter(text => /\d/.test(text)), [], 'no new mail is claimed')
      if (mode !== 'categories') assert.deepEqual(await page.evaluate(() => window.__pills), [], 'nor a changed list')

      // The provider catches up: the archived rows are gone for good.
      if (mode === 'virtual') {
        await page.evaluate(() => { window.__stale = null; window.__emit('virtualfolder:cacheUpdated', { virtualFolderId: 'v1' }) })
        await page.waitForTimeout(1000)
        assert.deepEqual((await order()).slice(0, kept.length), kept)
        assert.deepEqual(await page.evaluate(() => window.__pills), [], 'still quiet')
      }

      // Mail that really is new is counted, once.
      await page.evaluate(() => { window.__rows = [window.__make(101, -5), ...window.__rows]; window.__emit('folder:synced', { accountId: 'demo', folderId: 'inbox' }) })
      await page.getByRole('button', { name: '1 uusi, näytä' }).click()
      await row(101).waitFor()

      // A failed archive puts the row back where it was.
      await page.evaluate(() => { window.__fail = true })
      const intact = await order()
      await row(8).hover()
      await page.keyboard.press('t'); await page.keyboard.press('e')
      // It leaves before the answer comes.
      await row(8).waitFor({ state: 'detached', timeout: 1350 })
      await page.waitForTimeout(300)
      await page.waitForTimeout(1200)
      // Going back to the open mail at the end of the list can load older mail.
      assert.deepEqual((await order()).filter(id => intact.includes(id)), intact)
      if (mode === 'virtual') await longVirtualList(page, { row, order })
      assert.deepEqual(errors, [])
      await page.close()
    })
  } finally { await browser?.close(); server.kill() }
})

// Search results are a list of their own over the folder.
async function searchResults(page, { rows, row, order, pane }) {
  const folder = await order()
  await page.keyboard.press('ControlOrMeta+Shift+f')
  const box = page.getByRole('searchbox').first()
  await box.fill('aihe')
  await page.waitForTimeout(900)
  await box.press('Enter')
  const found = await order()
  await row(12).click()
  await pane.getByText('Teksti t12.').waitFor()
  await page.waitForTimeout(600)
  await page.evaluate(() => { window.__asked = 0; window.__pills = []; for (const node of document.querySelectorAll('[data-mail-row-key]')) node.__same = true })
  await page.keyboard.press('e')
  await page.waitForTimeout(1050)
  const left = found.filter(id => id !== '12')
  assert.deepEqual(await order(), left, 'the result left at once')
  assert.equal(await rows.evaluateAll(nodes => nodes.filter(node => node.__same).length), left.length, 'the others are not drawn anew')
  await pane.getByText('Teksti t13.').waitFor({ timeout: 150 })
  await page.waitForTimeout(1500)
  assert.deepEqual(await order(), left)
  assert.equal(await page.evaluate(() => window.__asked), 0, 'nothing was searched again')
  await page.evaluate(() => { window.__fail = true })
  await page.keyboard.press('e')
  // It leaves before the answer comes.
  await row(13).waitFor({ state: 'detached', timeout: 1350 })
  await page.waitForTimeout(300)
  await page.waitForTimeout(1200)
  assert.deepEqual(await order(), left, 'a failure puts the result back in its place')
  await page.evaluate(() => { window.__fail = false })
  // Undo does too.
  await row(15).hover()
  await page.keyboard.press('t'); await page.keyboard.press('e')
  await page.waitForTimeout(1900) // past the answer, so that Undo is this mail's
  assert.ok(!(await order()).includes('15'))
  await undo(page).click()
  await page.waitForTimeout(600)
  assert.deepEqual(await order(), left, 'undo puts the result back in its place')
  // The menu of a row works the same way.
  await row(20).click({ button: 'right' })
  await page.getByRole('menuitem', { name: /^Arkistoi(?! ja)/ }).first().click()
  await page.waitForTimeout(1050)
  assert.deepEqual(await order(), left.filter(id => id !== '20'), 'archived from the menu, it left at once')
  await page.waitForTimeout(1200)
  // Back to the folder: it lost the row too, and says nothing about it.
  await page.getByRole('button', { name: 'Sulje haku' }).click()
  await page.waitForTimeout(300)
  await page.evaluate(() => window.__emit('folder:synced', { accountId: 'demo', folderId: 'inbox' }))
  await page.waitForTimeout(1200)
  assert.equal(await box.isVisible(), false)
  const rest = folder.filter(id => !['12', '20'].includes(id))
  assert.deepEqual((await order()).slice(0, rest.length), rest)
  assert.deepEqual(await page.evaluate(() => window.__pills), [])
}

const undo = page => page.getByRole('button', { name: 'Kumoa' }).first() // the newest is on top

// The refresh after an archive asks a virtual folder for its first page only.
async function longVirtualList(page, { row, order }) {
  await page.evaluate(() => { window.__fail = false; window.__pills = [] })
  await page.getByRole('button', { name: 'Lataa lisää' }).click()
  await row(70).waitFor()
  await page.waitForTimeout(300)
  const all = await order()
  await row(60).hover()
  await page.keyboard.press('t'); await page.keyboard.press('e')
  await page.waitForTimeout(3000)
  assert.deepEqual(await order(), all.filter(id => id !== '60'), 'mail below the first page stays')
  await undo(page).click()
  await page.waitForTimeout(1000)
  assert.deepEqual((await order()).slice(0, 50), all.slice(0, 50), 'and after an undo')
  assert.ok((await order()).includes('60'))
  assert.deepEqual(await page.evaluate(() => window.__pills), [])
}
