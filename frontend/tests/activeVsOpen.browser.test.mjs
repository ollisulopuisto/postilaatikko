// Full App with deterministic Wails fixtures; never accesses a mailbox.
// The list has two states: the ACTIVE row (T and Enter act on it; mouse
// movement and arrow keys move it) and the OPEN message (the reading pane;
// only click or Enter changes it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('hover and arrows move the active row without opening; T and E archive the active row and the active row returns to the open message', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5223', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5223')).ok) break } catch { /* starting */ }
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
        GetFolderTree: [{ folder: { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }, children: [] }],
        GetFolders: [{ id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', children: [] }],
      }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => {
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
    await page.goto('http://127.0.0.1:5223', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: `Fixture ${name}` })
    const state = () => rows.evaluateAll(nodes => nodes.map(node => `${node.textContent.match(/Fixture (\w+)/)[1]}${node.dataset.active === 'true' ? '*' : ''}${node.dataset.open === 'true' ? '!' : ''}`).join(' '))
    const pane = page.locator('.spark-viewer-scroll')

    await row('one').click()
    await pane.getByText('Body one').waitFor()
    assert.equal(await state(), 'one*! two three four', 'click opens and activates')

    // Real mouse movement over a row makes it active; nothing opens.
    const box = await row('three').boundingBox()
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 4 })
    await page.waitForTimeout(250)
    if (process.env.POSTI_ACTIVE_OPEN_SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.POSTI_ACTIVE_OPEN_SCREENSHOT_DIR}/active-open-hover.png` })
    assert.equal(await state(), 'one! two three* four', 'hover activates without opening')
    // Only the active row shows the quick actions (owner 2026-12-13: two rows
    // with icons left it unclear which row a key acts on).
    const withActions = () => rows.evaluateAll(nodes => nodes.filter(node => getComputedStyle(node.querySelector('[data-quick-actions]')).opacity !== '0').map(node => node.textContent.match(/Fixture (\w+)/)[1]).join(' '))
    await page.waitForTimeout(200)
    assert.equal(await withActions(), 'three', 'quick actions only on the active row')
    // The open message: the list pane's edge bulges into a chevron at that row,
    // pointing at the reading pane. It is drawn outside the row, across the edge.
    const marker = () => page.evaluate(() => [...document.querySelectorAll('[data-open-marker]')].filter(node => node.getBoundingClientRect().width > 0).map(node => {
      const m = node.getBoundingClientRect()
      const openRow = document.querySelector('[data-conversation-row][data-open="true"]')
      const r = openRow.getBoundingClientRect()
      const pane = (openRow.closest('.spark-mail-list-pane') || openRow.closest('.spark-message-list')).getBoundingClientRect()
      // Owner 2026-12-14: the list's scrollbar lane sits by the edge, so the
      // chevron starts at the lane's left side and covers it at the open row.
      const scroller = openRow.closest('.message-list-scroll'); const s = scroller.getBoundingClientRect()
      const laneLeft = s.left + scroller.clientLeft + scroller.clientWidth
      return { name: openRow.textContent.match(/Fixture (\w+)/)[1], centred: Math.abs((m.top + m.bottom) / 2 - (r.top + r.bottom) / 2) < 2, rowTall: Math.abs(m.height - r.height) < 1, onPaneEdge: m.left <= laneLeft + 0.5 && laneLeft < pane.right, intoPane: m.right - pane.right >= 10,
        // Owner 2026-12-14: when the open row is also the active one, its
        // highlight runs into the chevron as one shape: the point takes the
        // row's fill and outline, and the row's right end goes square so the
        // point joins it without covering the row's text.
        merged: node.dataset.highlight === 'true' && m.left <= r.right && getComputedStyle(openRow).borderTopRightRadius === '0px' && node.querySelector('[data-marker-outline]').getAttribute('stroke') === getComputedStyle(openRow).borderTopColor }
    }))
    assert.deepEqual(await marker(), [{ name: 'one', centred: true, rowTall: true, onPaneEdge: true, intoPane: true, merged: true }], 'one chevron, on the list edge at the open row, pointing into the reading pane')
    // Owner 2026-12-30: the row under the mouse looked more open than the open
    // one. Only the open row has colour; the active row is a faint grey, in both
    // themes, whether the mouse or the arrows made it active.
    const looks = () => rows.evaluateAll(nodes => Object.fromEntries(nodes.map(node => {
      const paint = colour => {
        const probe = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
        probe.fillStyle = colour; probe.fillRect(0, 0, 1, 1)
        const [r, g, b, a] = probe.getImageData(0, 0, 1, 1).data
        return { colour: (Math.max(r, g, b) - Math.min(r, g, b)) * a / 255, alpha: a / 255 }
      }
      const style = getComputedStyle(node), fill = paint(style.backgroundColor), edge = paint(style.borderTopColor)
      return [node.textContent.match(/Fixture (\w+)/)[1], `${fill.alpha === 0 ? 'none' : fill.colour > 20 ? 'colour' : fill.colour < 8 ? 'grey' : '?'}${edge.alpha ? ' outlined' : ''}`]
    })))
    const checkLooks = async (want, message) => {
      for (const theme of ['light', 'dark']) {
        await page.evaluate(theme => { document.documentElement.classList.remove('light', 'dark'); document.documentElement.classList.add(theme); document.documentElement.dataset.theme = theme }, theme)
        await page.waitForTimeout(250)
        assert.deepEqual(await looks(), want, `${message}, ${theme}`)
      }
    }
    await checkLooks({ one: 'colour outlined', two: 'none', three: 'grey', four: 'none' }, 'the open row stands out more than the row under the mouse')
    assert.equal(await row('one').evaluate(node => getComputedStyle(node).boxShadow), 'none', 'the open row has no outline of its own')
    await pane.getByText('Body one').waitFor()

    // T ticks the active row for E; the open message stays open.
    await page.keyboard.press('t'); await page.keyboard.press('e')
    await page.waitForTimeout(1200)
    assert.deepEqual(await page.evaluate(() => window.__archived), ['msg-three'])
    // Owner 2026-12-17: the active row returns to the open message; only when
    // that is gone does the next row down become active.
    assert.equal(await state(), 'one*! two four', 'the active row returns to the open message')
    await pane.getByText('Body one').waitFor()

    // Arrow keys move the active row only; Enter opens it.
    await page.mouse.move(5, 5)
    await page.keyboard.press('ArrowDown')
    await page.waitForTimeout(150)
    assert.equal(await state(), 'one! two* four', 'arrow moves active only')
    await checkLooks({ one: 'colour outlined', two: 'grey', four: 'none' }, 'the same with the arrows')
    await pane.getByText('Body one').waitFor()
    await page.keyboard.press('Enter')
    await pane.getByText('Body two').waitFor()
    assert.equal(await state(), 'one two*! four', 'Enter opens the active row')
    await checkLooks({ one: 'none', two: 'colour outlined', four: 'none' }, 'open and active')
    // The marker redraws on the next frame; give it a moment.
    for (let i = 0; i < 20 && (await marker()).some(item => !item.centred || !item.onPaneEdge); i++) await page.waitForTimeout(25)
    assert.deepEqual((await marker()).map(item => item.name + (item.centred && item.onPaneEdge ? '' : '?')), ['two'], 'the chevron follows the open message')
    await page.waitForTimeout(400)
    assert.deepEqual((await marker()).map(item => item.merged), [true], 'open and active: the highlight follows the chevron shape')

    // The browser's synthetic mousemove after a scroll has no movement: a row
    // sliding under a still mouse does not become active.
    await row('four').evaluate(node => node.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, movementX: 0, movementY: 0 })))
    await page.waitForTimeout(100)
    assert.equal(await state(), 'one two*! four', 'no movement, no activation')

    // With the reader closed, T and E still return the active row to the message
    // that was last open in this view.
    await page.keyboard.press('Escape')
    await page.waitForTimeout(200)
    await page.keyboard.press('ArrowDown')
    await page.waitForTimeout(150)
    assert.equal(await state(), 'one two four*', 'reader closed; four active')
    await page.keyboard.press('t'); await page.keyboard.press('e')
    await page.waitForTimeout(1200)
    assert.deepEqual(await page.evaluate(() => window.__archived), ['msg-three', 'msg-four'])
    assert.equal(await state(), 'one two*', 'the active row returns to the last open message')

    assert.equal(errors.length, 0, errors.join('\n'))
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
