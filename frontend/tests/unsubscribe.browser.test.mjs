// Leaving a mailing list from its mail. Full App with synthetic Wails
// fixtures; never accesses a mailbox or a list.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5433

test('a newsletter can be unsubscribed from, and its older mail archived', { skip: !browserModule, timeout: 240000 }, async () => {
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
    // One page per way of leaving; each opens the only mail in the list.
    const open = async ({ kind = 'oneClick', category = 'news', fail = false, folderType = 'folder', mode = 'conversation' } = {}) => {
      const page = await browser.newPage({ viewport: { width: 1360, height: 800 } })
      page.errors = []; page.on('pageerror', err => page.errors.push(err.message))
      await page.addInitScript(({ kind, category, fail, folderType, mode }) => {
        window.asked = []
        window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
        const row = { threadId: 't1', accountId: 'demo', folderId: 'inbox', subject: 'Uutiskirje', snippet: 'Hei', latestDate: '2026-12-11T11:09:00Z', messageIds: ['m1'], messageCount: 1, unreadCount: 0, participants: [{ name: 'Retkilehti', email: 'uutiset@list.example' }] }
        const message = { id: 'm1', accountId: 'demo', folderId: 'inbox', threadId: 't1', messageId: '<m1@list.example>', subject: 'Uutiskirje', fromName: 'Retkilehti', fromEmail: 'uutiset@list.example', toList: '[{"name":"","email":"demo@example.test"}]', ccList: '', date: '2026-12-11T11:09:00Z', isRead: true, bodyFetched: true, bodyText: 'Hei!', inboxCategory: category }
        const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: folderType, path: 'INBOX' }
        const way = kind === 'mail' ? { kind, address: 'leave@other.example' } : { kind, url: 'https://list.example/u/1' }
        const calls = {
          GetUnsubscribe: async id => { window.asked.push(['how', id]); return way },
          Unsubscribe: async (...args) => { window.asked.push(['leave', ...args]); if (fail) throw new Error('404'); return way },
          GetInboxIDsFromSameSender: async () => ['m1', 'm2', 'm3'],
          ArchiveWithUndo: async ids => { window.asked.push(['archive', ids]); return { operationId: 'op1' } },
          OpenURL: async url => { window.asked.push(['open', url]) },
        }
        const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
          GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: folderType, readerMode: mode }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }],
          GetConversations: [row], GetConversationCount: 1, GetConversation: { id: 't1', subject: 'Uutiskirje', messages: [message] } }
        window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
      }, { kind, category, fail, folderType, mode })
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      await page.locator('[data-mail-row-key]').click()
      await page.locator('[data-message-id="m1"]').waitFor()
      return page
    }
    const link = page => page.locator('[data-unsubscribe]')
    const asked = (page, what) => page.evaluate(what => window.asked.filter(([name]) => name === what).map(call => call.slice(1)), what)

    let page = await open()
    await link(page).waitFor(); await page.waitForTimeout(400)
    assert.equal((await link(page).textContent()).trim(), 'Peru tilaus')
    assert.deepEqual(await asked(page, 'leave'), [], 'nothing is sent before the click')
    if (captures) await page.screenshot({ path: `${captures}/unsubscribe-before.png` })
    await link(page).focus(); await page.keyboard.press('Enter')
    await page.getByText('Perumispyyntö lähetetty: Retkilehti.').waitFor()
    await page.getByText('Pyyntö lähetetty', { exact: true }).waitFor()
    assert.equal(await link(page).count(), 0, 'cannot be sent twice')
    assert.deepEqual(await asked(page, 'leave'), [['demo', 'm1', '[{"name":"","email":"demo@example.test"}]']])
    await page.waitForTimeout(600)
    const toast = page.getByText('Perumispyyntö lähetetty: Retkilehti.')
    assert.ok(await toast.evaluate(e => e.scrollWidth <= e.clientWidth + 1 && e.scrollHeight <= e.clientHeight + 1), 'the toast shows the whole text')
    if (captures) await page.screenshot({ path: `${captures}/unsubscribe-after.png` })
    assert.deepEqual(await asked(page, 'archive'), [], 'older mail stays until asked')
    await page.getByRole('button', { name: 'Arkistoi lähettäjän 3 viestiä' }).click()
    await page.getByText('3 viestiä arkistoitu').waitFor()
    assert.deepEqual(await asked(page, 'archive'), [[['m1', 'm2', 'm3']]])
    await page.getByRole('button', { name: 'Kumoa', exact: true }).waitFor()
    assert.deepEqual(page.errors, []); await page.close()

    page = await open({ kind: 'page', mode: 'traditional' })
    await link(page).click()
    await page.waitForFunction(() => window.asked.some(([name]) => name === 'open'))
    assert.deepEqual(await asked(page, 'open'), [['https://list.example/u/1']])
    assert.equal(await link(page).count(), 1, 'opening a page is not a request sent')
    if (captures) await page.screenshot({ path: `${captures}/unsubscribe-traditional.png` })
    assert.deepEqual(page.errors, []); await page.close()

    page = await open({ kind: 'mail' })
    await link(page).waitFor()
    assert.equal(await link(page).getAttribute('title'), 'Lähettää perumisviestin osoitteeseen leave@other.example', 'the mail chooses the address, so it is shown before the click')
    await page.close()

    page = await open({ fail: true })
    await link(page).click()
    await page.getByText('Perumispyynnön lähettäminen epäonnistui').waitFor()
    assert.equal(await link(page).count(), 1, 'can be tried again')
    await page.getByRole('button', { name: 'Avaa sivu' }).click()
    assert.deepEqual(await asked(page, 'open'), [['https://list.example/u/1']])
    await page.close()

    for (const [name, options, questions] of [['the mail does not say how', { kind: '' }, 1], ['ordinary mail', { category: 'people' }, 0], ['spam', { folderType: 'spam' }, 0]]) {
      page = await open(options)
      await page.waitForTimeout(300)
      assert.equal(await link(page).count(), 0, name)
      assert.equal((await asked(page, 'how')).length, questions, `${name}: questions to the helper`)
      await page.close()
    }
  } finally { await browser?.close(); server.kill() }
})
