// The mail's own frame: opening a mail tells nobody, and only the app's script
// runs in it. Both hold for the real component, with images blocked or shown.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5517

test('opening a mail asks no outside server for anything, and a script in the mail does not run', { skip: !browserModule, timeout: 60000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/mailFrameLockdown`, import.meta.url)),
    root,
    plugins: [{ name: 'mount', resolveId: id => id === '/lockdown-mount.js' ? id : null, load: id => id === '/lockdown-mount.js' ? `export {mount} from 'svelte'` : null }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 800, height: 600 } })
    const outside = []
    await page.route(url => url.hostname !== '127.0.0.1', route => { outside.push(route.request().url()); return route.abort() })
    await page.route('**/lockdown-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body><div id="fixture" style="width:700px"></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/lockdown-fixture`)
    await page.evaluate(async () => {
      window.fromMail = []
      window.addEventListener('message', e => { if (e.data?.type) window.fromMail.push(e.data.type) })
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { mount } = await import('/lockdown-mount.js')
      const Body = (await import('/src/lib/components/viewer/EmailBody.svelte')).default
      // Past the sanitizer on purpose: this is the barrier behind it.
      const bodyHtml = '<p>Hello</p><a href="https://user123.track.example/offer">Offer</a>'
        + '<script>parent.postMessage({type:"hostile-script"},"*")<' + '/script>'
        + '<img src="data:," onerror="parent.postMessage({type:&quot;hostile-attribute&quot;},&quot;*&quot;)">'
      mount(Body, { target: document.querySelector('#fixture'), props: { messageId: 'm', accountId: 'a', conversationId: 'c', bodyHtml } })
    })
    // The app's own script still runs: it reports that the frame is ready.
    await page.waitForFunction(() => window.fromMail.includes('iframe-ready'))
    await page.waitForTimeout(500)
    const link = page.frameLocator('iframe').locator('a')
    assert.equal(await link.textContent(), 'Offer')
    assert.deepEqual(outside, [], 'a link must not be looked up when the mail opens')
    assert.equal(await link.locator('img').count(), 0)
    const heard = await page.evaluate(() => window.fromMail)
    assert.ok(!heard.includes('hostile-script'), 'a script element in the mail ran')
    assert.ok(!heard.includes('hostile-attribute'), 'an event attribute in the mail ran')
  } finally {
    await browser.close()
    await server.close()
  }
})
