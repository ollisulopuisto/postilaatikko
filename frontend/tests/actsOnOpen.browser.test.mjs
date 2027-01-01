// Full App with deterministic Wails fixtures; never accesses a mailbox.
// The mail keys act on the ticked mail, else on the open one, and on nothing
// else: not on the row under the mouse or the arrows (owner 2027-01-01: mail
// was archived by accident). T ticks that row, from the list and the reader.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('the mail keys act on ticked mail, else on the open mail, never on the row under the mouse', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5616', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser; const failures = []
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5616')).ok) break } catch { /* starting */ }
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
        IsReady: true, GetThemeMode: 'dark', GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }, { folder: { id: 'work', accountId: 'demo', name: 'Projects', type: 'folder', path: 'work' }, children: [] }],
        GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }, { id: 'work', accountId: 'demo', name: 'Projects', type: 'folder', path: 'work', children: [] }],
      }
      window.__acts = []
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => {
        if (!/^(Get|List|Resolve|Prefetch|Save|Set(UI|Spell))|Fetch/.test(key) && !/^MarkAsRead$/.test(key)) { const ids = [...new Set((JSON.stringify(args).match(/"(?:msg-)?(one|two|three|four)"/g) || []).map(id => id.replace(/"|msg-/g, '')))]; if (ids.length) window.__acts.push(ids.join()) }
        // Refused, so that the mail stays in the list for the next key.
        if (/^Move/.test(key)) return Promise.reject(new Error('refused'))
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
    await page.goto('http://127.0.0.1:5616', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const state = () => rows.evaluateAll(nodes => nodes.map(node => `${node.textContent.match(/Fixture (\w+)/)[1]}${node.dataset.active === 'true' ? '*' : ''}${node.dataset.open === 'true' ? '!' : ''}`).join(' '))
    const pane = page.locator('.spark-viewer-scroll')

    const hover = async name => { const box = await row(name).boundingBox(); await page.mouse.move(box.x + 200, box.y + 12); await page.mouse.move(box.x + 220, box.y + box.height / 2, { steps: 3 }); await page.waitForTimeout(150) }
    // Every backend call that names mails or conversations, as `Call:ids`.
    const acts = () => page.evaluate(() => window.__acts.splice(0))
    const press = async (key, wait = 400) => { await acts(); await page.keyboard.press(key); await page.waitForTimeout(wait); return acts() }
    page.setDefaultTimeout(8000)
    const check = (got, want, what) => { if (JSON.stringify(got) !== JSON.stringify(want)) failures.push(`${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`) }

    for (const where of ['list', 'reader']) {
      await row('one').click(); await pane.getByText('Body one').waitFor()
      if (where === 'reader') await pane.getByText('Body one').click()
      await hover('three')
      check(await state(), 'one! two three* four', `${where}: the mouse moves its row only`)
      check(await press('s'), ['one'], `${where}: star`)
      check(await press('m'), ['one'], `${where}: toggle read`)
      check(await press('l'), ['one'], `${where}: later`)
      await page.keyboard.press('v'); await page.locator('[role=dialog] [data-folder-id="work"] [role=option]').click(); await page.waitForTimeout(400)
      check(await acts(), ['one'], `${where}: move`)
      // T ticks the row under the mouse; the keys then take that one, once.
      await hover('three'); await page.keyboard.press('t'); await page.waitForTimeout(150)
      check(await rows.evaluateAll(nodes => nodes.filter(node => node.dataset.bulkChecked === 'true').map(node => node.textContent.match(/Fixture (\w+)/)[1]).join()), 'three', `${where}: T ticks the row under the mouse`)
      check(await press('s'), ['three'], `${where}: star the ticked`)
      check(await press('s'), ['one'], `${where}: and after that the open one again`)
      await hover('three'); await page.keyboard.press('t'); check(await press('l'), ['three'], `${where}: ticked for later`)
      await hover('two'); await page.keyboard.press('t'); await page.waitForTimeout(150)
      await page.keyboard.press('Escape'); await page.waitForTimeout(150)
      check(await rows.evaluateAll(nodes => nodes.filter(node => node.dataset.bulkChecked === 'true').length), 0, `${where}: Escape unticks`)
      check(await pane.getByText('Body one').count(), 1, `${where}: and leaves the mail open`)
    }
    await row('one').click(); await hover('three'); await page.keyboard.press('x'); await page.waitForTimeout(150)
    check(await rows.evaluateAll(nodes => nodes.filter(node => node.dataset.bulkChecked === 'true').length), 0, 'X does nothing')
    // Nothing open and nothing ticked: nothing to act on.
    await row('one').click(); await page.keyboard.press('Escape'); await hover('three')
    check(await press('e'), [], 'nothing open: archive'); check(await press('#'), [], 'nothing open: delete')
    await page.keyboard.press('ArrowDown'); check(await press('e'), [], 'nothing open: archive after an arrow')
    await page.keyboard.press('t'); check(await press('e', 1200), ['four'], 'nothing open: T, then E')
    await row('one').click(); await pane.getByText('Body one').waitFor(); await hover('three')
    check(await press('e', 1200), ['one'], 'archive')
    assert.deepEqual(failures, [])
    assert.equal(errors.length, 0, errors.join('\n'))
  } catch (error) { if (failures.length) error.message += `\n${failures.join('\n')}`; throw error } finally { await browser?.close(); server.kill(); await delay(150) }
})
