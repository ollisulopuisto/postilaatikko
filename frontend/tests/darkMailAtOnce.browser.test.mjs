// In the dark theme a mail is darkened inside its frame. That waited for the
// frame's load event, which comes after the last picture: until then the mail
// was white. The colours need only the mail itself.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('a mail is dark before its pictures have come', { skip: !browserModule, timeout: 60000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/darkMailAtOnce`, import.meta.url)),
    root,
    plugins: [{ name: 'mount', resolveId: id => id === '/dark-mount.js' ? id : null, load: id => id === '/dark-mount.js' ? `export {mount} from 'svelte'` : null }],
    server: { host: '127.0.0.1', port: 5522, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 800, height: 600 } })
    // The mail's pictures are still coming: its load event is held back.
    await page.addInitScript(() => {
      if (window === window.top) return
      let held = true
      window.addEventListener('load', event => { if (held) event.stopImmediatePropagation() }, true)
      window.addEventListener('message', event => { if (event.data === 'pictures') { held = false; window.dispatchEvent(new Event('load')) } })
    })
    await page.route('**/dark-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body><div id="fixture" style="width:700px;background:rgb(40,51,60)"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5522/dark-fixture')
    // `block` is the part that fills the mail; the bubble takes its colour.
    const look = async block => {
      await page.evaluate(async block => {
        document.querySelector('#fixture').replaceChildren()
        window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
        window.told = []; window.isReady = false
        window.addEventListener('message', e => { if (e.data?.type === 'iframe-ready') window.isReady = true })
        await import('/src/app.css')
        await (await import('/src/lib/i18n/index.ts')).initI18n('en')
        const { mount } = await import('/dark-mount.js')
        const Body = (await import('/src/lib/components/viewer/EmailBody.svelte')).default
        mount(Body, { target: document.querySelector('#fixture'), props: { messageId: 'm', accountId: 'a', conversationId: 'c', darken: true, onBackground: colour => window.told.push(colour), bodyHtml: `<table width="100%" style="background:${block}"><tr><td id="text" style="height:400px;color:#1f2328;background:#ffffff">Hei</td></tr><tr><td style="height:500px">Moi</td></tr></table>` } })
      }, block)
      const frame = page.frameLocator('iframe')
      const colours = async () => ({
        text: await frame.locator('#text').evaluate(cell => `${getComputedStyle(cell).color} on ${getComputedStyle(cell).backgroundColor}`),
        page: await frame.locator('body').evaluate(body => getComputedStyle(body).backgroundColor),
        bubble: await page.evaluate(() => window.told.at(-1)),
      })
      await frame.locator('#text').waitFor()
      await page.waitForTimeout(300)
      const before = await colours()
      assert.equal(await page.evaluate(() => window.isReady), false, 'the pictures have not come yet')
      await page.locator('iframe').evaluate(element => element.contentWindow.postMessage('pictures', '*'))
      await page.waitForFunction(() => window.isReady)
      await page.waitForTimeout(100)
      return { before, after: await colours() }
    }
    const light = await look('#ffffff')
    assert.deepEqual(light.before, { text: 'rgb(228, 231, 236) on rgb(40, 51, 60)', page: 'rgb(40, 51, 60)', bubble: '' })
    assert.deepEqual(light.after, light.before, 'nothing changes when they come')
    const dark = await look('#101820')
    assert.deepEqual(dark.before, { text: 'rgb(228, 231, 236) on rgb(16, 24, 32)', page: 'rgb(16, 24, 32)', bubble: 'rgb(16, 24, 32)' })
    assert.deepEqual(dark.after, dark.before)
  } finally {
    await browser.close()
    await server.close()
  }
})
