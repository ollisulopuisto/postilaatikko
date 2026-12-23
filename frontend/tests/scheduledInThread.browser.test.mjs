// Owner 2026-12-22: "scheduled messages should show up in threads!"
// Full App with synthetic Wails fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const port = 5253

test('a scheduled reply shows in its thread, and can be moved or edited there', { skip: !browserModule, timeout: 240000 }, async () => {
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
      const listeners = {}
      window.fire = name => (listeners[name] || []).forEach(run => run())
      window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, run) => { (listeners[name] ||= []).push(run); return () => {} } : () => Promise.resolve() })
      const row = (n, subject) => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject, snippet: 'Hei', latestDate: `2026-12-1${n}T11:09:00Z`, messageIds: [`${n}a`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'asa@example.test' }] })
      const message = (id, day, from, text) => ({ id, accountId: 'demo', folderId: 'inbox', threadId: 't1', messageId: `<${id}@example.test>`, subject: 'Retki', fromName: from, fromEmail: from === 'Demo' ? 'demo@example.test' : 'asa@example.test', toList: '[]', ccList: '[]', date: `2026-12-${day}T11:09:00Z`, isRead: true, bodyFetched: true, bodyText: text })
      const threads = {
        t1: { id: 't1', subject: 'Retki', messages: [message('1a', '10', 'Åsa', 'Lähdetkö retkelle lauantaina?'), message('1b', '11', 'Demo', 'Katson kalenterin.')] },
        t2: { id: 't2', subject: 'Toinen', messages: [message('2a', '12', 'Åsa', 'Muuta asiaa.')] },
      }
      window.queue = [{ job: { id: 'job', accountId: 'demo', state: 'queued', dueAt: new Date(Date.now() + 36e5 * 10).toISOString(), subject: 'Re: Retki', previewAvailable: true }, replyTo: '1b@example.test',
        contentAvailable: true, fromName: 'Demo', fromEmail: 'demo@example.test', bodyHtml: '', bodyText: 'Tulen mukaan!\n\nTerveisin Demo', attachmentCount: 1 }]
      window.asked = []; window.edited = []; window.moved = []
      const folder = { id: 'inbox', accountId: 'demo', name: 'Fixture folder', type: 'folder', path: 'INBOX' }
      const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
        GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Fixture folder', selectedFolderType: 'folder' }, GetReaderIdentityEmails: ['demo@example.test'],
        GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: [row(1, 'Retki'), row(2, 'Toinen')], GetConversationCount: 2 }
      const calls = {
        GetConversation: (...args) => threads[args.find(arg => arg in threads)],
        GetScheduledInThread: (account, ids) => { window.asked.push([account, ids]); return window.queue.filter(item => ids.some(id => id === `<${item.replyTo}>`)) },
        RescheduleMessage: (id, due) => { window.moved.push([id, due]); window.queue[0].job.dueAt = due; return { job: window.queue[0].job } },
        DraftHistoryTree: () => ({ nodes: [] }),
        EditScheduledMessage: id => { window.edited.push(id); window.queue = []; return 'draft-9' },
        GetDraftForEdit: id => ({ draftId: id, revision: 'r1', message: { from: { address: 'demo@example.test' }, to: [{ address: 'asa@example.test' }], cc: [], bcc: [], subject: 'Re: Retki', html_body: '<p>Tulen mukaan!</p>', text_body: 'Tulen mukaan!', attachments: [] } }),
      }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
    })
    await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
    const openRow = text => page.locator('[data-mail-row-key]').filter({ hasText: text }).click()
    await openRow('Retki')
    const bubble = page.locator('[data-scheduled-id="job"]')
    await bubble.waitFor()
    await bubble.getByText('Tulen mukaan!').waitFor()
    assert.match(await bubble.innerText(), /Lähtee [\s\S]*Liitteitä: 1/)
    assert.equal(await bubble.evaluate(node => getComputedStyle(node).borderStyle), 'dashed')
    const last = page.locator('.conversation-bubble').last()
    assert.ok((await bubble.boundingBox()).y > (await last.boundingBox()).y, 'after the sent messages')
    const edge = async locator => { const box = await locator.boundingBox(); return box.x + box.width }
    assert.ok(Math.abs(await edge(bubble) - await edge(last)) < 3, 'lined up with my other messages')
    if (captures) { await page.waitForTimeout(500); await page.screenshot({ path: `${captures}/scheduled-in-thread.png` }) }

    await openRow('Toinen')
    await page.getByText('Muuta asiaa.').first().waitFor()
    await page.waitForTimeout(300)
    assert.equal(await bubble.count(), 0, 'only in its own thread')
    await openRow('Retki')
    await bubble.waitFor()

    await bubble.getByRole('button', { name: 'Vaihda aika' }).click()
    const time = bubble.locator('input[type="datetime-local"]')
    await time.fill('2020-01-01T10:00')
    await bubble.locator('button[type="submit"]').click()
    await bubble.getByRole('alert').waitFor()
    assert.equal(await page.evaluate(() => window.moved.length), 0, 'a past time is refused')
    await time.fill('2031-03-04T10:00')
    if (captures) await page.screenshot({ path: `${captures}/scheduled-change-time.png` })
    await bubble.locator('button[type="submit"]').click()
    await bubble.locator('input').waitFor({ state: 'detached' })
    await page.waitForFunction(() => document.querySelector('[data-scheduled-id]')?.textContent.includes('2031'))

    await bubble.getByRole('button', { name: 'Muokkaa' }).click()
    await page.locator('#composer-subject').waitFor()
    assert.equal(await page.locator('#composer-subject').inputValue(), 'Re: Retki')
    assert.deepEqual(await page.evaluate(() => window.edited), ['job'])
    await bubble.waitFor({ state: 'detached' })

    // With a message open, editing would hide the new draft behind it.
    await page.evaluate(() => { window.queue = [{ job: { id: 'job', accountId: 'demo', state: 'queued', dueAt: new Date(Date.now() + 36e5).toISOString() }, replyTo: '1b@example.test', contentAvailable: true, bodyText: 'Toinen vastaus', bodyHtml: '', attachmentCount: 0 }]; window.fire('scheduled:changed') })
    await bubble.waitFor()
    await bubble.getByRole('button', { name: 'Muokkaa' }).dispatchEvent('click')
    await bubble.getByRole('alert').waitFor()
    assert.deepEqual(await page.evaluate(() => window.edited), ['job'], 'the message stays scheduled')
    assert.deepEqual(errors, [])
  } finally { await browser?.close(); server.kill() }
})
