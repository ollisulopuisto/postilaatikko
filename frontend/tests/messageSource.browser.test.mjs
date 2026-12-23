// Owner 2026-12-23 (#647): 'need a "show source" command'. Full App with
// synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5261

test('the source of a message opens from the keyboard and its menu', { skip: !browserModule, timeout: 240000 }, async () => {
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
    const context = await browser.newContext({ viewport: { width: 1360, height: 800 }, permissions: ['clipboard-read', 'clipboard-write'] })
    const page = await context.newPage()
    const errors = []; page.on('pageerror', err => errors.push(err.message))
    await page.addInitScript(() => {
      window.asked = []; window.fail = false
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Retki', snippet: 'Hei', latestDate: '2026-12-11T11:09:00Z', messageIds: ['1a', '1b'], messageCount: 2, unreadCount: 0, participants: [{ name: 'Åsa', email: 'asa@example.test' }] }
      const message = (id, day, text) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: 't1', messageId: `<${id}@example.test>`, subject: 'Retki', fromName: 'Åsa', fromEmail: 'asa@example.test', toList: '[]', ccList: '[]', date: `2026-12-${day}T11:09:00Z`, isRead: true, bodyFetched: true, bodyText: text })
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const calls = {
        GetMessageSourceForAccount: async (account, id) => { window.asked.push(['show', account, id]); if (window.fail) throw new Error('helper is away'); return `Subject: Retki\r\nX-Id: ${id}\r\n\r\n<b>Moi</b>` },
        SaveMessageSource: async (...args) => { window.asked.push(['save', ...args]); return '/tmp/Retki.eml' },
      }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }],
        GetConversations: [row], GetConversationCount: 1, GetConversation: { id: 't1', subject: 'Retki', messages: [message('1a', '10', 'Vanha viesti'), message('1b', '11', 'Uusi viesti')] } }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    await page.locator('[data-mail-row-key]').click()
    await page.locator('.conversation-bubble').nth(1).waitFor()
    await page.waitForTimeout(300)
    await page.keyboard.press('ControlOrMeta+Alt+u')
    const dialog = page.getByRole('dialog', { name: 'Viestin lähdekoodi' })
    const text = dialog.getByRole('textbox', { name: 'Viestin lähdekoodi' })
    await text.waitFor()
    assert.match(await text.inputValue(), /X-Id: 1b[\s\S]*<b>Moi<\/b>/, 'the newest message, as text')
    if (captures) await page.screenshot({ path: `${captures}/message-source.png` })
    const box = await dialog.boundingBox(), cross = await dialog.locator('button:has(.sr-only)').last().boundingBox()
    assert.ok(cross.x + cross.width <= box.x + box.width && cross.y >= box.y, 'the close cross is inside the dialog')
    await dialog.getByRole('button', { name: 'Kopioi lähdekoodi' }).click()
    await page.waitForFunction(async () => (await navigator.clipboard.readText()).includes('X-Id: 1b'))
    await dialog.getByRole('button', { name: /Tallenna/ }).click()
    await page.getByText('Tallennettu: /tmp/Retki.eml').waitFor()
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'detached' })

    await page.evaluate(() => { window.fail = true })
    await page.locator('.conversation-bubble').first().click({ button: 'right', position: { x: 300, y: 18 } })
    await page.getByRole('menuitem', { name: /Näytä lähdekoodi/ }).click()
    await dialog.getByRole('alert').getByText('helper is away').waitFor()
    await page.evaluate(() => { window.fail = false })
    await dialog.getByRole('button', { name: 'Yritä uudelleen' }).click()
    await text.waitFor()
    assert.match(await text.inputValue(), /X-Id: 1a/, 'the message whose menu was opened')
    assert.deepEqual((await page.evaluate(() => window.asked)).map(call => call.slice(0, 3)), [['show', 'demo', '1b'], ['save', 'demo', '1b'], ['show', 'demo', '1a'], ['show', 'demo', '1a']])
    assert.deepEqual(errors, [])
  } finally { await browser?.close(); server.kill() }
})
