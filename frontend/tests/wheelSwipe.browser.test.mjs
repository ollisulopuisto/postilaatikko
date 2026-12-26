// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Two fingers sideways on a trackpad select a mail or delete it. The list reads
// the wheel once, and never makes scrolling wait for the page: a listener on
// each row cost WebKit half of every arrow key press in a long list.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5523, URL_ = `http://127.0.0.1:${PORT}`

test('a sideways swipe selects or deletes the row it is on, and one listener reads the wheel', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', String(PORT), '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch(URL_)).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 149) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.CHROME_BIN || '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
    const page = await browser.newPage({ viewport: { width: 1360, height: 900 } })
    const errors = []; page.on('pageerror', err => errors.push(err.message))
    await page.addInitScript(() => {
      const listen = EventTarget.prototype.addEventListener
      window.__wheels = []
      EventTarget.prototype.addEventListener = function (type, handler, options) {
        if (type === 'wheel') window.__wheels.push({ target: this, passive: options?.passive === true })
        return listen.call(this, type, handler, options)
      }
      window.runtime = new Proxy({}, { get: () => () => Promise.resolve() })
      const make = (id, minutes) => ({ threadId: id, accountId: 'demo', folderId: 'inbox', subject: `Fixture ${id}`, snippet: 'Synthetic row', latestDate: new Date(Date.UTC(2026, 10, 18, 12, 60 - minutes)).toISOString(), messageIds: [`msg-${id}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Fixture sender', email: 'from@example.test' }] })
      const rows = [make('one', 1), make('two', 2), make('three', 3), make('four', 4)]
      window.__trashed = []
      const data = {
        IsReady: true, GetThemeMode: 'dark', GetLanguage: 'en', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }],
        GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }],
      }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => {
        if (key === 'GetConversations') return Promise.resolve(structuredClone(rows.slice(args[2] || 0, (args[2] || 0) + (args[3] || 50))))
        if (key === 'GetConversationCount') return Promise.resolve(rows.length)
        if (key === 'TrashWithUndo') { window.__trashed.push(...args[0]); return Promise.resolve({ operationId: 'op-1', atomic: true }) }
        return Promise.resolve(key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null)
      } }) } }
    })
    await page.goto(URL_, { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const wheel = (name, ...moves) => row(name).locator('span').first().evaluate((node, moves) => {
      for (const [deltaX, deltaY = 0, more = {}] of moves) node.dispatchEvent(new WheelEvent('wheel', { deltaX, deltaY, bubbles: true, cancelable: true, ...more }))
    }, moves)
    const checked = () => rows.evaluateAll(nodes => nodes.filter(node => node.dataset.bulkChecked === 'true').map(node => node.textContent.match(/Fixture (\w+)/)[1]).join(' '))
    const trashed = () => page.evaluate(() => window.__trashed)
    // A swipe acts 700 ms after it, and counts only after 300 ms without scrolling.
    const settle = () => page.waitForTimeout(900)

    await wheel('one', [0, 40], [30], [30], [30]); await settle()
    assert.equal(await checked(), '', 'sideways drift right after scrolling is not a swipe')
    await wheel('one', [126]); await settle()
    assert.equal(await checked(), '', 'one notch of a mouse is not a swipe')
    await wheel('one', ...Array(4).fill([30, 0, { shiftKey: true }])); await settle()
    assert.equal(await checked(), '', 'Shift and the wheel scroll sideways')
    await wheel('one', [30], [30]); await wheel('two', [30], [30]); await settle()
    assert.equal(await checked(), '', 'each row counts for itself')
    await wheel('one', [30], [30], [-30], [-30]); await settle()
    assert.deepEqual([await checked(), await trashed()], ['', []], 'turning back starts over')

    // The rest of the same movement does not reach the next row.
    await wheel('two', [30], [30], [30]); await wheel('three', [30], [30], [30]); await settle()
    assert.equal(await checked(), 'two')
    await wheel('two', [2, 0, { deltaMode: 1 }], [2, 0, { deltaMode: 1 }], [2, 0, { deltaMode: 1 }]); await settle()
    assert.equal(await checked(), '', 'again takes the choice back; lines count as 16 px')
    await wheel('four', [-30], [-30], [-30]); await settle()
    assert.deepEqual([await checked(), await trashed()], ['', ['msg-four']], 'to the left deletes that row only')

    const listeners = await page.evaluate(() => window.__wheels.filter(({ target }) => target instanceof Element && document.querySelector('.message-list-scroll')?.parentElement.contains(target)).map(({ target, passive }) => `${target.matches('.message-list-scroll') ? 'list' : 'row'} ${passive ? 'passive' : 'blocking'}`))
    assert.deepEqual(listeners, ['list passive'])
    assert.equal(errors.length, 0, errors.join('\n'))
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
