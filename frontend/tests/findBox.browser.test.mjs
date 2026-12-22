// Owner 2026-12-22 (mock B): a small find box floats over the open thread,
// counts matches over all its messages and steps through them.
// Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdirSync } from 'node:fs'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_FIND_CAPTURES
const port = 5250

test('the find box counts and steps through matches in every message of the thread', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  if (captures) mkdirSync(captures, { recursive: true })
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
    const page = await browser.newPage({ viewport: { width: 1360, height: 700 } })
    const errors = []; page.on('pageerror', err => errors.push(err.message))
    await page.addInitScript(() => {
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
      const row = (n, subject) => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject, snippet: 'Hei', latestDate: `2026-12-1${n}T11:09:00Z`, messageIds: [`${n}a`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'noreply@example.test' }] })
      const message = (id, day, body) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: 't1', subject: 'Esimerkkiviesti', fromName: 'Esimerkki', fromEmail: 'noreply@example.test', toList: '[]', ccList: '[]', date: `2026-12-${day}T11:09:00Z`, isRead: true, bodyFetched: true, ...body })
      const filler = '<p>Täytettä.</p>'.repeat(60)
      const threads = {
        t1: { id: 't1', subject: 'Esimerkkiviesti', messages: [
          message('1a', '10', { bodyText: 'Uusi luettelo korvaa vanhan luettelon.' }),
          message('1b', '11', { bodyHtml: `<html><body><p>Tämä <b>luettelo</b> on lista.</p>${filler}<p>Lopussa on toinen Luettelo.</p></body></html>`, bodyText: '' }),
        ] },
        t2: { id: 't2', subject: 'Toinen viesti', messages: [message('2a', '12', { bodyText: 'Yksi luettelo täälläkin.' })] },
      }
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' },
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row(1, 'Esimerkkiviesti'), row(2, 'Toinen viesti')], GetConversationCount: 2 }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => (...args) => Promise.resolve(key === 'GetConversation' ? threads[args.find(arg => arg in threads)] : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null) }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    await page.locator('[data-mail-row-key]').filter({ hasText: 'Esimerkkiviesti' }).click()
    const frame = page.frameLocator('iframe')
    await frame.getByText('Lopussa on toinen').waitFor()
    await page.waitForTimeout(500)
    const bubbleTop = () => page.locator('.conversation-bubble').first().evaluate(node => node.getBoundingClientRect().top + document.querySelector('.spark-viewer-scroll').scrollTop)
    const before = await bubbleTop()
    await page.keyboard.press('Control+f')
    const box = page.getByRole('search', { name: 'Etsi viestistä' })
    const field = box.getByRole('searchbox', { name: 'Etsi viestistä' })
    await field.waitFor()
    await page.waitForFunction(() => document.activeElement?.type === 'search')
    assert.equal(await bubbleTop(), before, 'opening the box moves nothing')
    assert.ok((await box.boundingBox()).width <= 340, 'the box is small')

    const status = async text => { await box.getByRole('status').filter({ hasText: text }).waitFor({ timeout: 5000 }).catch(async () => assert.fail(`expected "${text}", got "${await box.getByRole('status').textContent()}"`)) }
    const current = async () => { await page.waitForTimeout(150); return [await page.locator('mark[data-find-current]').count(), await frame.locator('mark[data-find-current]').count()] }
    await field.fill('luettelo')
    await status('1/4')
    assert.deepEqual(await current(), [1, 0], 'the first match is in the plain-text message')
    await page.keyboard.press('Enter')
    await status('2/4')
    await box.getByRole('button', { name: 'Seuraava osuma' }).click()
    await status('3/4')
    assert.deepEqual(await current(), [0, 1], 'the third is in the HTML message')
    await box.getByRole('button', { name: 'Seuraava osuma' }).click()
    await status('4/4')
    await page.waitForTimeout(300)
    const last = await frame.locator('mark[data-find-current]').boundingBox()
    const pane = await page.locator('.spark-viewer-scroll').boundingBox()
    assert.ok(last.y > pane.y + 56 && last.y + last.height < pane.y + pane.height, `the match scrolled into view: ${JSON.stringify({ last, pane })}`)
    if (captures) await page.screenshot({ path: `${captures}/find-last.png` })
    await box.getByRole('button', { name: 'Seuraava osuma' }).click()
    await status('1/4')
    await field.focus()
    await page.keyboard.press('Shift+Enter')
    await status('4/4')
    await field.fill('luettelon')
    await status('1/1')
    await field.fill('olematon')
    await status('Ei osumia')
    assert.ok(await box.getByRole('button', { name: 'Seuraava osuma' }).isDisabled())

    // The next message keeps the search but not the cursor.
    await field.fill('luettelo')
    await status('1/4')
    if (captures) await page.screenshot({ path: `${captures}/find-first.png` })
    await page.locator('[data-mail-row-key]').filter({ hasText: 'Toinen viesti' }).click()
    await status('1/1')
    assert.notEqual(await page.evaluate(() => document.activeElement?.type), 'search', 'the box does not take the cursor')

    await field.focus()
    await page.keyboard.press('Escape')
    assert.equal(await box.count(), 0)
    assert.equal(await page.locator('mark[data-reader-find]').count(), 0, 'closing clears the highlights')
    assert.deepEqual(errors, [])
  } finally { await browser?.close(); server.kill(); await delay(150) }
})
