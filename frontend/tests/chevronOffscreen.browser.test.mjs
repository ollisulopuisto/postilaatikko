// Full App with deterministic Wails fixtures; never accesses a mailbox.
// Owner 2026-12-14 picked sketch B: once the open message's row leaves the
// list view, its chevron stays at the top or bottom edge, half height and
// dimmed, with an arrow toward the message; clicking it scrolls back.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('when the open message scrolls out of view, a half-height chevron with an arrow is pinned to that edge; clicking it scrolls back', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5231', '--strictPort'], { cwd: fileURLToPath(new URL('..', import.meta.url)), stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''; server.stdout.on('data', data => { log += data }); server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 150; i++) {
      try { if ((await fetch('http://127.0.0.1:5231')).ok) break } catch { /* starting */ }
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
      window.__rows = Array.from({ length: 40 }, (_, i) => make(`r${i}`, i))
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
    await page.goto('http://127.0.0.1:5231', { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor()
    const row = name => rows.filter({ hasText: new RegExp(`Fixture ${name}$|Fixture ${name}\\b`) }).first()
    const list = page.locator('.message-list-scroll')
    const marker = () => page.evaluate(() => [...document.querySelectorAll('[data-open-marker]')].map(node => {
      const m = node.getBoundingClientRect()
      const box = document.querySelector('.message-list-scroll').getBoundingClientRect()
      const openRow = document.querySelector('[data-conversation-row][data-open="true"]').getBoundingClientRect()
      return { pinned: node.dataset.pinned || '', arrow: node.querySelector('[data-marker-arrow]')?.dataset.markerArrow || '', top: m.top, bottom: m.bottom, height: m.height, boxTop: box.top, boxBottom: box.bottom, rowHeight: openRow.height, rowTop: openRow.top, rowBottom: openRow.bottom, opacity: Number(getComputedStyle(node).opacity) }
    }))

    await row('r2').click()
    await page.locator('.spark-viewer-scroll').getByText('Body r2').waitFor()
    await page.waitForTimeout(100)
    let [m] = await marker()
    assert.equal(m.pinned, '', 'in view: the normal chevron')

    // While mail is selected the open row is left plain (owner 2026-12-30). Then,
    // when it is not active either (owner 2026-12-14), the row's right end fades into the
    // reading pane's colour, which carries on into the point; only the head has a border.
    const r4 = await row('r4').boundingBox()
    await page.mouse.move(r4.x + r4.width / 2, r4.y + r4.height / 2, { steps: 4 })
    await page.waitForTimeout(400)
    const box = page.locator('[data-conversation-row]:not([data-open="true"], [data-active="true"]) [role=checkbox]').first()
    await box.evaluate(node => node.click()); await page.waitForTimeout(300)
    const fade = await page.evaluate(() => {
      const node = document.querySelector('[data-open-marker]')
      const openRow = document.querySelector('[data-conversation-row][data-open="true"]')
      const r = openRow.getBoundingClientRect(); const m = node.getBoundingClientRect()
      let el = document.querySelector('.spark-viewer-scroll')
      let paneColor = ''
      const textColor = getComputedStyle(el).color
      for (; el; el = el.parentElement) { const c = getComputedStyle(el).backgroundColor; if (c && c !== 'transparent' && !/rgba\([^)]*,\s*0\)$/.test(c)) { paneColor = c; break } }
      // The tip is the pane colour lifted 6% toward the text colour.
      const [b, t] = [paneColor, textColor].map(c => c.match(/[\d.]+/g).map(Number))
      paneColor = `rgb(${[0, 1, 2].map(i => Math.round(b[i] + (t[i] - b[i]) * 0.06)).join(', ')})`
      const listColor = getComputedStyle(openRow.closest('.spark-mail-list-pane') || openRow.closest('.spark-message-list')).backgroundColor
      const style = getComputedStyle(openRow)
      return { active: openRow.dataset.active, highlight: node.dataset.highlight, outlines: [...node.querySelectorAll('[data-marker-outline]')].map(o => o.getBoundingClientRect().left >= (openRow.closest('.spark-mail-list-pane') || openRow.closest('.spark-message-list')).getBoundingClientRect().right - 1), tip: node.querySelector('[data-marker-tip]')?.getAttribute('fill'), paneColor, image: style.backgroundImage, radius: style.borderTopRightRadius, joined: m.left <= r.right, listColor }
    })
    assert.equal(fade.active, 'false')
    assert.equal(fade.highlight, 'false')
    assert.deepEqual(fade.outlines, [true], 'only the head, past the pane edge, has a border (owner 2026-12-14)')
    assert.equal(fade.tip, fade.paneColor, 'the point takes the reading pane colour')
    assert.match(fade.image, /linear-gradient/, 'the row fades toward the point')
    assert.ok(fade.image.includes(fade.paneColor.replace(/\s/g, '').replace(/,/g, ', ')), `fade ends in the pane colour: ${fade.image} / ${fade.paneColor}`)
    assert.equal(fade.radius, '0px')
    assert.notEqual(fade.tip, fade.listColor, 'the tip differs from the list background')
    assert.ok(fade.joined, 'the point starts at the row')
    if (process.env.POSTI_CHEVRON_SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.POSTI_CHEVRON_SCREENSHOT_DIR}/chevron-open-fade.png` })
    await page.getByRole('toolbar', { name: 'Actions for selected messages' }).getByRole('button', { name: 'Close', exact: true }).click()
    await page.waitForFunction(() => document.querySelector('[data-open-marker]').dataset.highlight === 'true')

    // Partly scrolled under the list header: the chevron is clipped to the
    // list's scroll area, never drawn over the header (owner 2026-12-15).
    await list.evaluate(node => { const r = node.querySelector('[data-conversation-row][data-open="true"]').getBoundingClientRect(); node.scrollTop += r.top - node.getBoundingClientRect().top + r.height / 3 })
    await page.waitForTimeout(150)
    const clipped = await page.evaluate(() => {
      const node = document.querySelector('[data-open-marker]'); const m = node.getBoundingClientRect()
      const box = document.querySelector('.message-list-scroll').getBoundingClientRect()
      const inset = getComputedStyle(node).clipPath.match(/inset\(([\d.]+)px/)
      return { pinned: node.dataset.pinned || '', visibleTop: m.top + (inset ? Number(inset[1]) : 0), boxTop: box.top, markerTop: m.top }
    })
    assert.equal(clipped.pinned, '', 'still the row chevron while the row middle is in view')
    assert.ok(clipped.markerTop < clipped.boxTop, 'the row reaches above the scroll area')
    assert.ok(clipped.visibleTop >= clipped.boxTop - 0.5, `chevron clipped at the list top: ${clipped.visibleTop} vs ${clipped.boxTop}`)
    if (process.env.POSTI_CHEVRON_SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.POSTI_CHEVRON_SCREENSHOT_DIR}/chevron-clipped.png` })

    await list.evaluate(node => { node.scrollTop = 1200 })
    await page.waitForTimeout(150)
    ;[m] = await marker()
    assert.ok(m, 'a marker stays when the open row is above the view')
    assert.equal(m.pinned, 'top')
    assert.equal(m.arrow, 'up')
    assert.ok(Math.abs(m.top - m.boxTop) <= 1, `pinned to the top edge: ${m.top} vs ${m.boxTop}`)
    assert.ok(Math.abs(m.height - m.rowHeight / 2) <= 1, `half height: ${m.height} vs ${m.rowHeight}`)
    assert.ok(m.opacity < 1, 'dimmed')
    if (process.env.POSTI_CHEVRON_SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.POSTI_CHEVRON_SCREENSHOT_DIR}/chevron-pinned-top.png` })

    await page.locator('[data-open-marker][data-pinned="top"]').click()
    await page.waitForTimeout(600)
    ;[m] = await marker()
    assert.equal(m.pinned, '', 'clicking scrolls the open row back into view')
    assert.ok(m.rowTop >= m.boxTop - 1 && m.rowBottom <= m.boxBottom + 1)

    await row('r30').click()
    await page.locator('.spark-viewer-scroll').getByText('Body r30').waitFor()
    await list.evaluate(node => { node.scrollTop = 0 })
    await page.waitForTimeout(150)
    ;[m] = await marker()
    assert.equal(m.pinned, 'bottom')
    assert.equal(m.arrow, 'down')
    assert.ok(Math.abs(m.bottom - m.boxBottom) <= 1, `pinned to the bottom edge: ${m.bottom} vs ${m.boxBottom}`)
    if (process.env.POSTI_CHEVRON_SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.POSTI_CHEVRON_SCREENSHOT_DIR}/chevron-pinned-bottom.png` })
    assert.deepEqual(errors, [])
  } finally {
    await browser?.close()
    server.kill()
  }
})
