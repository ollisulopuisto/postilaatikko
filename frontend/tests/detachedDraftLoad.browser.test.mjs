import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR

// Owner report 2026-12-22: the popped-out window came up empty but still tied
// to the saved draft. It must say the draft did not load and offer a retry,
// and never save or delete the draft it does not have.
for (const [name, first] of [['fails', 'reject'], ['comes back empty', 'null']]) {
  test(`compose window whose draft load ${name} offers a retry, not an empty editor`, { skip: !browserModule, timeout: 240000 }, async () => {
    const root = fileURLToPath(new URL('..', import.meta.url))
    const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5398, strictPort: true }, logLevel: 'error' })
    await server.listen()
    const { chromium } = await import(browserModule)
    const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
    try {
      const page = await browser.newPage({ viewport: { width: 900, height: 700 } })
      await page.route('**/window-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body class="bg-background text-foreground"><div id="fixture"></div></body></html>' }))
      await page.goto('http://127.0.0.1:5398/window-fixture')
      await page.evaluate(async first => {
        window.calls = []
        let loads = 0
        const answers = {
          GetComposeMode: async () => ({ accountId: 'acc', mode: 'new', messageId: '', draftId: 'd1' }),
          GetDraft: async () => {
            loads++
            if (loads > 1) return { from: { address: 'me@example.test' }, to: [{ address: 'to@example.test' }], cc: [], bcc: [], subject: 'Re: Kesken', html_body: '<p>Moi</p>', text_body: 'Moi', attachments: [] }
            if (first === 'reject') throw new Error('helper timed out')
            return null
          },
          GetShowTitleBar: async () => true, GetNativeTitleBar: async () => true, GetDarkComposerBody: async () => false,
          GetWindowDecorationStatus: async () => ({ effective_mode: 'native' }),
          GetThemeMode: async () => 'light', GetSystemTheme: async () => 'light', GetAccount: async () => ({}), DraftHistoryTree: async () => ({ nodes: [] }),
        }
        const app = new Proxy({}, { get: (_, key) => async () => { window.calls.push(String(key)); return answers[key] ? answers[key]() : [] } })
        window.go = { app: { ComposerApp: app, App: app } }
        window.runtime = new Proxy({}, { get: () => () => () => {} })
        await import('/src/app.css')
        await (await import('/src/lib/i18n/index.ts')).initI18n('en')
        const { mount } = await import('/test-mount.js')
        mount((await import('/src/ComposerApp.svelte')).default, { target: document.querySelector('#fixture') })
      }, first)
      const retry = page.getByRole('button', { name: 'Retry', exact: true })
      await retry.waitFor({ timeout: 10000 })
      assert.equal(await page.locator('input, textarea, [contenteditable]').count(), 0, 'no editor without the draft')
      assert.ok(await page.getByText('The draft could not be loaded.').isVisible())
      if (captures) await page.screenshot({ path: `${captures}/draft-load-${first}.png` })
      const calls = await page.evaluate(() => window.calls)
      assert.deepEqual(calls.filter(c => /^(Save|Delete)/.test(c)), [])
      await retry.click()
      await page.waitForFunction(() => [...document.querySelectorAll('input')].some(e => e.value === 'Re: Kesken'), null, { timeout: 10000 })
    } finally { await browser.close(); await server.close() }
  })
}
