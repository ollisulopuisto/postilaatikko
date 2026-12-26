// A mail opens in a box of 200 px until its frame tells how tall it is. The
// frame used to tell it in its next animation frame, and WebKit gives those to a
// closed-off frame only every 33 ms: the mail was first cut, then jumped.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('a mail has its own height without waiting for an animation frame', { skip: !browserModule, timeout: 60000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/bodyHeight`, import.meta.url)),
    root,
    plugins: [{ name: 'mount', resolveId: id => id === '/height-mount.js' ? id : null, load: id => id === '/height-mount.js' ? `export {mount} from 'svelte'` : null }],
    server: { host: '127.0.0.1', port: 5521, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 800, height: 600 } })
    // The mail's frame gets no animation frame until it is let to.
    await page.addInitScript(() => {
      if (window === window.top) return
      const real = window.requestAnimationFrame.bind(window)
      const waiting = []
      window.requestAnimationFrame = run => waiting.push(run)
      window.addEventListener('message', event => { if (event.data === 'frames') { window.requestAnimationFrame = real; for (const run of waiting.splice(0)) real(run) } })
    })
    await page.route('**/height-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body><div id="fixture" style="width:700px"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5521/height-fixture')
    await page.evaluate(async () => {
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      window.ready = new Promise(resolve => window.addEventListener('message', e => { if (e.data?.type === 'iframe-ready') resolve() }))
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { mount } = await import('/height-mount.js')
      const Body = (await import('/src/lib/components/viewer/EmailBody.svelte')).default
      mount(Body, { target: document.querySelector('#fixture'), props: { messageId: 'm', accountId: 'a', conversationId: 'c', bodyHtml: '<div id="tall" style="height:900px">Hei</div>' } })
      await window.ready
    })
    const height = () => page.locator('iframe').evaluate(frame => frame.getBoundingClientRect().height)
    const first = await height()
    assert.ok(first > 900 && first < 1000, `${first} px for a mail of about 930`)
    // What changes later still counts, once per animation frame as before.
    await page.locator('iframe').evaluate(frame => frame.contentWindow.postMessage('frames', '*'))
    await page.frameLocator('iframe').locator('#tall').evaluate(tall => { tall.style.height = '1500px' })
    await page.waitForFunction(() => document.querySelector('iframe').getBoundingClientRect().height > 1500, null, { timeout: 5000 })
  } finally {
    await browser.close()
    await server.close()
  }
})
