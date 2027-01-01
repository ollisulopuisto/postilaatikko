// Owner 2026-12-23, sketch A: a person's mail opens in the message list. Full
// App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5262

test('mail with one person opens in the list, and closing it brings the list back', { skip: !browserModule, timeout: 240000 }, async () => {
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
    const errors = []; page.on('pageerror', err => errors.push(err.message))
    await page.addInitScript(() => {
      window.asked = []; window.mutated = []
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const mirja = { name: 'Mirja Demo', email: 'mirja@example.test' }, petri = { name: 'Petri Esimerkki', email: 'petri@example.test' }, me = { name: 'Demo', email: 'demo@example.test' }
      const date = day => `2026-12-${String(day).padStart(2, '0')}T09:12:00Z`
      const row = (id, day, person, extra = {}) => ({ threadId: id, accountId: 'demo', folderId: 'inbox', folderName: 'Fixture folder', folderType: 'folder', subject: `Aihe ${id}`, snippet: 'Hei', latestDate: date(day), messageIds: [`${id}-1`], messageCount: 1, unreadCount: 0, participants: [person], ...extra })
      const inbox = Array.from({ length: 30 }, (_, i) => row(`t${i + 1}`, 28 - Math.floor(i / 2), i === 19 ? mirja : petri))
      const message = (id, thread, day, from, text) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: thread, messageId: `<${id}@example.test>`, subject: `Aihe ${thread}`, fromName: from.name, fromEmail: from.email, toList: JSON.stringify([from === me ? mirja : me]), ccList: '[]', date: date(day), isRead: true, bodyFetched: true, bodyText: text })
      const long = 'Rivi tekstiä.\n'.repeat(60)
      const attachment = { id: 'a1', filename: 'Tarjous.pdf', contentType: 'application/pdf', size: 245760 }
      const threads = { plan: ['1', '2', '3', '4'].map((n, i) => message(`plan-${n}`, 'plan', 10 + i, i % 2 ? me : mirja, `Viesti ${n}\n${long}`)) }
      threads.plan[2].hasAttachments = true
      const file = (id, messageId, filename, day, thread = 'plan') => ({ id, accountId: 'demo', folderId: 'inbox', threadId: thread, messageId, filename, contentType: 'application/pdf', size: 245760, subject: 'Remontin aikataulu', date: date(day) })
      const calls = {
        GetMessageAttachments: async (account, id) => id === 'plan-3' ? [attachment] : [],
        GetConversation: async (...args) => { const id = args.find(arg => typeof arg === 'string' && (threads[arg] || /^t\d+$/.test(arg))); return { id, threadId: id, subject: `Aihe ${id}`, messages: threads[id] || [message(`${id}-1`, id, 20, id === 't20' ? mirja : petri, 'Moi')] } },
        GetPersonThreads: async (...args) => { window.asked.push(['threads', ...args]); return { total: 2, conversations: [row('plan', 18, me, { subject: 'Remontin aikataulu', messageCount: 4, sentLast: true }), row('t20', 11, mirja, { subject: 'Kuvia kohteesta', sentLast: false })] } },
        GetPersonAttachments: async (email, cursor, provider) => {
          window.asked.push(['files', email, cursor, provider])
          if (!provider) return { items: [file('x1', 'plan-3', 'Tarjous.pdf', 12)], pending: 9, cursor: '', issues: [] }
          if (cursor) return { items: [file('', 'plan-1', 'Vanha.pdf', 2)], pending: 0, cursor: '', issues: [] }
          return { items: [file('x1', 'plan-3', 'Tarjous.pdf', 12), file('', 'plan-4', 'Kulut.xlsx', 13)], pending: 3, cursor: 'c2', issues: [] }
        },
      }
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }],
        GetConversations: inbox, GetConversationCount: 30, GetShowViewerCircles: true }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => /ResolveMailActionTarget|Archive|Trash/.test(key) && !key.startsWith('Get') ? (window.mutated.push([key, JSON.stringify(args)]), []) : key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const rows = page.locator('[data-mail-row-key]')
    const mirjas = rows.filter({ hasText: 'Mirja Demo' }).first()
    await mirjas.scrollIntoViewIfNeeded()
    await mirjas.click()
    await page.locator('.conversation-bubble').first().waitFor()
    await page.waitForTimeout(300)
    const scroller = () => page.evaluate(() => { let el = document.querySelector('[data-mail-row-key]'); while (el && el.scrollHeight <= el.clientHeight + 1) el = el.parentElement; return el?.scrollTop })
    const before = await scroller()
    assert.ok(before > 100, 'the list is scrolled down')

    await page.keyboard.press('ControlOrMeta+Alt+p')
    const panel = page.getByRole('region', { name: 'Posti: Mirja Demo' })
    await panel.waitFor()
    await panel.getByText('2 ketjua').waitFor()
    assert.equal(await rows.count(), 2, 'only the mail with this person')
    await rows.first().getByText('Sinä → Mirja Demo').waitFor()
    assert.deepEqual((await page.evaluate(() => window.asked))[0].slice(0, 3), ['threads', 'mirja@example.test', 0])
    assert.ok(await page.locator('.conversation-bubble').first().isVisible(), 'the open conversation stays')
    if (captures) await page.screenshot({ path: `${captures}/person-threads.png` })

    await panel.getByRole('button', { name: 'Liitteet' }).click()
    const files = page.locator('[data-person-file]')
    await page.getByRole('button', { name: 'Näytä vanhempia' }).waitFor()
    assert.deepEqual(await files.locator('.font-medium').allTextContents(), ['Kulut.xlsx', 'Tarjous.pdf'], 'downloaded and provider names, once each, newest first')
    await page.getByText('3 viestiä ei ole ladattu').waitFor()
    await page.getByRole('button', { name: 'Näytä vanhempia' }).click()
    await files.nth(2).waitFor()
    if (captures) await page.screenshot({ path: `${captures}/person-files.png` })
    await page.evaluate(() => document.activeElement?.blur())
    await page.keyboard.press('e')
    await page.waitForTimeout(300)
    // The list of files hides the rows; the open conversation is the one on screen.
    const acted = (await page.evaluate(() => window.mutated)).filter(([key]) => key === 'ResolveMailActionTarget').flatMap(([, args]) => args.match(/"messageId":"[^"]+"/g))
    assert.deepEqual(acted, ['"messageId":"t20-1"'], 'a key never archives a conversation that is not on screen')
    await files.nth(1).click()
    await page.locator('[data-message-id="plan-3"]').waitFor()
    await page.waitForFunction(() => {
      const card = document.querySelector('[data-message-id="plan-3"]').getBoundingClientRect()
      return card.top > 0 && card.top < 350
    }, null, { timeout: 5000 })
    await page.evaluate(() => document.activeElement?.blur())
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => {
      const card = document.querySelector('[data-message-id="plan-1"]')?.getBoundingClientRect()
      return card && card.top > 0 && card.top < 350
    }, null, { timeout: 5000 })

    await page.keyboard.press('Escape')
    await panel.waitFor({ state: 'detached' })
    assert.equal(await rows.count() > 2, true, 'the folder is back')
    await page.waitForTimeout(200)
    assert.ok(Math.abs(await scroller() - before) < 5, 'at the same place')
    assert.ok(await page.locator('[data-message-id="plan-1"]').isVisible(), 'Esc closes the person, not the conversation')

    await page.locator('.conversation-bubble-row').first().getByRole('button', { name: 'Posti: Mirja Demo' }).first().click()
    await panel.waitFor()
    await panel.getByRole('button', { name: 'Takaisin listaan' }).click()
    await panel.waitFor({ state: 'detached' })
    // The list of attachments has its own header; the message adds no second one.
    const card = page.locator('[data-message-id="plan-3"]')
    const attachments = card.locator('.attachment-set')
    const shot = async name => { if (captures) { await attachments.scrollIntoViewIfNeeded(); await page.screenshot({ path: `${captures}/${name}.png` }) } }
    await card.scrollIntoViewIfNeeded()
    await attachments.waitFor()
    await shot('attachments-folded')
    assert.equal(await card.getByText(/Liitteet/).count(), 0, 'a short folded list shows only its files')
    await attachments.locator('.attachment-toggle').click()
    await shot('attachments-open')
    assert.deepEqual((await card.getByText(/Liitteet/).allTextContents()).map(text => text.trim()), ['Liitteet (1)'])
    assert.deepEqual(errors, [])
  } finally { await browser?.close(); server.kill() }
})
