// The composer, the settings and the other parts that the first list does not
// need come after it, in the background. Opening one before it has come, or
// after its load failed, must work all the same. Full App with synthetic Wails
// fixtures; never accesses a mailbox.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const port = 5520

function fixture() {
  if (window !== window.top) return
  window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
  const folder = { id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }
  const account = { id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }
  const row = n => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Viesti ${n}`, snippet: 'Hei', latestDate: `2026-12-${20 - n}T11:09:00Z`, messageIds: [`m${n}`], messageCount: 1, unreadCount: 0, participants: [{ name: 'Esimerkki', email: 'a@example.test' }] })
  const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [account], GetAccount: account, GetTermsAccepted: true, GetAppInfo: { version: '1' }, GetLastSeenVersion: '1',
    ListEnabledExtensions: ['calendar'], ListExtensionRailTabs: [{ extensionId: 'calendar', label: 'Kalenteri', icon: 'lucide:calendar', order: 1 }],
    GetUIState: { selectedAccountId: 'demo', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' },
    GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }], GetConversations: window.empty ? [] : [row(1), row(2)], GetConversationCount: 2 }
  window.go = { app: { App: new Proxy({}, { get: (_, key) => async () => key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
}

test('parts that come after the first list', { skip: !browserModule, timeout: 180000 }, async t => {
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
    // `refuse(name)` says whether this request for a part fails.
    const open = async (refuse = () => false, before = () => {}) => {
      const page = await browser.newPage({ viewport: { width: 1360, height: 800 } })
      const asked = []
      await page.route(/(Composer|SettingsDialog|CalendarPane)\.svelte$/, route => {
        const name = route.request().url().match(/(\w+)\.svelte$/)[1]
        const refused = refuse(name, asked.filter(a => a.name === name).length)
        asked.push({ name, refused, at: Date.now() })
        return refused ? route.abort() : route.continue()
      })
      await page.addInitScript(before); await page.addInitScript(fixture)
      await page.goto(`http://127.0.0.1:${port}`, { waitUntil: 'domcontentloaded' })
      return { page, asked, rows: page.locator('[data-mail-row-key]'), composer: page.locator('[data-composer-root]'), settings: page.getByRole('dialog').filter({ hasText: 'Asetukset' }) }
    }

    const came = async (asked, name) => { for (let i = 0; i < 600 && !asked.some(a => a.name === name); i++) await delay(100); assert.ok(asked.some(a => a.name === name), `${name} was never asked for`) }

    await t.test('the list is drawn before their code is asked for', async () => {
      const { page, asked, rows } = await open(() => false, () => {
        const seen = new MutationObserver(() => { if (document.querySelector('[data-mail-row-key]')) { seen.disconnect(); window.listAt = Date.now() } })
        seen.observe(document, { subtree: true, childList: true })
      })
      await rows.first().waitFor({ timeout: 60000 })
      await came(asked, 'CalendarPane')
      assert.deepEqual([...new Set(asked.map(a => a.name))], ['Composer', 'SettingsDialog', 'CalendarPane'], 'the most used first')
      const listAt = await page.evaluate(() => window.listAt)
      assert.deepEqual(asked.filter(a => a.at < listAt), [])
      await page.close()
    })
    await t.test('they come to an empty mailbox too', async () => {
      const { page, asked } = await open(() => false, () => { window.empty = true })
      await came(asked, 'CalendarPane')
      await page.close()
    })
    await t.test('a load that failed in the background works when the part is opened', async () => {
      const until = Date.now() + 9000
      const { page, asked, rows, composer, settings } = await open(() => Date.now() < until)
      await rows.first().waitFor({ timeout: 60000 })
      await page.waitForTimeout(Math.max(0, until - Date.now()) + 100)
      assert.ok(asked.some(a => a.name === 'Composer' && a.refused) && asked.some(a => a.name === 'SettingsDialog' && a.refused), 'both failed')
      assert.equal(await composer.count(), 0)
      await page.keyboard.press('c')
      await composer.waitFor({ timeout: 30000 })
      await page.locator('[data-sidebar-settings]').evaluate(button => button.click())
      await settings.waitFor({ timeout: 30000 })
      await page.close()
    })
    await t.test('opened before it has come: it opens when it comes', async () => {
      const { page, rows, composer } = await open((name, tries) => name === 'Composer' && tries < 2)
      await rows.first().waitFor({ timeout: 60000 })
      await page.keyboard.press('c')
      await composer.waitFor({ timeout: 30000 })
      assert.equal(await page.getByText('ei auennut').count(), 0, 'nothing to tell')
      await page.close()
    })
    await t.test('a part that never comes says so, and the next try works', async () => {
      let broken = true
      const { page, rows, composer } = await open(name => name === 'Composer' && broken)
      await rows.first().waitFor({ timeout: 60000 })
      await page.keyboard.press('c')
      await page.getByText('Tämä osa sovellusta ei auennut').waitFor({ timeout: 30000 })
      assert.equal(await composer.count(), 0)
      broken = false
      await page.keyboard.press('c')
      await composer.waitFor({ timeout: 30000 })
      await page.close()
    })
  } finally { await browser?.close(); server.kill() }
})
