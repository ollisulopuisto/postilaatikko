// A reply draft is saved with the quoted mail's real picture addresses. Opening
// it again must not fetch them: that would tell the sender. Synthetic mail only.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR
const PORT = 5344
const TRACKER = 'https://t.example.test/open.png?a=1&b=2'
const LOGO = 'https://own.example.test/logo.png'
const quoted = '<p>My answer</p><p>On Friday, Anna wrote:</p><blockquote type="cite"><p>Offer</p><img alt="a > b" src="https://t.example.test/open.png?a=1&amp;b=2"></blockquote>'

test('a reopened reply draft asks before it loads pictures', { skip: !browserModule, timeout: 180000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/draftRemoteImages`, import.meta.url)),
    root,
    plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  const open = async ({ html, history = '', always = false }) => {
    const page = await browser.newPage({ viewport: { width: 900, height: 640 } })
    const outside = []
    await page.route(url => url.hostname !== '127.0.0.1', route => {
      // The bare page has no icons of its own; the app does.
      if (route.request().url().includes('.example.test/')) outside.push(route.request().url())
      return route.abort()
    })
    await page.route('**/draft-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html data-theme="dark" class="dark"><body class="bg-background text-foreground"><div id="fixture" style="height:600px"></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/draft-fixture`)
    await page.evaluate(async ({ html, history, always, logo }) => {
      window.saved = []
      window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const settings = await import('/src/lib/stores/settings.svelte.ts')
      settings.setComposerFormat('rich')
      if (always) settings.setAlwaysLoadImages(true)
      const identity = { id: 'i1', accountId: 'fixture', email: 'me@example.test', name: 'Me', isDefault: true, signatureEnabled: true, signatureHtml: `<p>Me <img src="${logo}"></p>` }
      const state = history && JSON.stringify({ subject: 'Re: Offer', to: [], cc: [], bcc: [], html: history })
      const base = {
        getIdentities: async () => [identity],
        getAllAccountIdentities: async () => [{ account: { id: 'fixture', name: 'Fixture', email: 'me@example.test' }, identities: [identity] }],
        getAccount: async () => ({}),
        draftHistoryTree: async () => history ? { currentNodeId: 'n1', nodes: [{ id: 'n1', parentId: '', label: 'x' }] } : { nodes: [] },
        draftHistoryState: async () => state, draftHistoryCommit: async () => '', getSendLaterSetup: async () => ({ configured: false }),
        saveDraft: async (_account, message) => { window.saved.push(message.html_body); return { id: 'd1' } },
      }
      const api = new Proxy(base, { get: (t, k) => t[k] || (async () => []) })
      const { mount } = await import('/test-mount.js')
      const Composer = (await import('/src/lib/components/composer/Composer.svelte')).default
      mount(Composer, { target: document.querySelector('#fixture'), props: { accountId: 'fixture', api, draftId: 'd1', initialMessage: { from: { address: 'me@example.test' }, to: [{ address: 'anna@example.test' }], cc: [], bcc: [], subject: 'Re: Offer', text_body: 'My answer', html_body: html, attachments: [] } } })
    }, { html, history, always, logo: LOGO })
    await page.locator('.composer-editor').getByText('My answer').waitFor()
    await page.waitForTimeout(600)
    return { page, outside, load: page.getByRole('button', { name: /load.* images/i }) }
  }
  try {
    await t.test('nothing is fetched before the button, and the saved draft keeps the address', async () => {
      const { page, outside, load } = await open({ html: quoted })
      if (captures) await page.screenshot({ path: `${captures}/draft-images.png` })
      assert.deepEqual(outside, [])
      assert.equal(await load.count(), 1)
      await page.locator('.composer-editor').getByText('My answer').click()
      await page.keyboard.type('More ')
      await page.waitForFunction(() => window.saved.length > 0, null, { timeout: 15000 })
      const saved = await page.evaluate(() => window.saved.at(-1))
      assert.ok(saved.includes('src="https://t.example.test/open.png?a=1&amp;b=2"'), saved)
      assert.ok(!/data-original-src|Image%20blocked|Image blocked/.test(saved), saved)
      assert.deepEqual(outside, [])
      await load.click()
      await page.waitForTimeout(300)
      assert.deepEqual([...new Set(outside)], [TRACKER])
      assert.equal(await load.count(), 0)
      await page.close()
    })
    await t.test('nothing is fetched when the text comes from the draft\'s history', async () => {
      const { page, outside } = await open({ html: quoted, history: quoted })
      assert.deepEqual(outside, [])
      await page.close()
    })
    await t.test('the picture in the own signature shows as before', async () => {
      const { page, outside, load } = await open({ html: `<p>My answer</p><p>\u200B\u200B\u200BMe <img src="${LOGO}"></p>` })
      assert.deepEqual([...new Set(outside)], [LOGO])
      assert.equal(await load.count(), 0)
      await page.close()
    })
    await t.test('pictures load when the user always loads them', async () => {
      const { page, outside, load } = await open({ html: quoted, always: true })
      assert.deepEqual([...new Set(outside)], [TRACKER])
      assert.equal(await load.count(), 0)
      await page.close()
    })
  } finally {
    await browser.close()
    await server.close()
  }
})
