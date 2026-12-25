// The app's own windows can reach every command of the app. If a piece of mail
// ever got into one as HTML, it must not run there or send anything out.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5345

test('only the app\'s own scripts run in its windows', { skip: !browserModule, timeout: 180000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/windowPolicy`, import.meta.url)),
    root,
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [join(root, '..'), realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    for (const name of ['index', 'composer', 'mail-window', 'reader']) {
      await t.test(name, async () => {
        const page = await browser.newPage()
        const outside = []
        await page.route(url => url.hostname.endsWith('.example.test'), route => { outside.push(route.request().url()); return route.fulfill({ body: '', headers: { 'access-control-allow-origin': '*' } }) })
        await page.addInitScript(() => {
          window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
          window.go = { app: new Proxy({}, { get: () => new Proxy({}, { get: (_, key) => async () => key === 'IsReady' ? true : null }) }) }
        })
        await page.goto(`http://127.0.0.1:${PORT}/${name}.html`)
        await page.waitForTimeout(1500)
        const result = await page.evaluate(async () => {
          window.ran = []
          const box = document.createElement('div')
          box.innerHTML = '<img src="data:x" onerror="window.ran.push(\'handler\')"><a id="js" href="javascript:void window.ran.push(\'link\')">x</a><form id="out" action="https://form.example.test/" target="_self"><input name="a" value="1"></form>'
          document.body.append(box)
          const script = document.createElement('script')
          script.textContent = 'window.ran.push("script")'
          document.body.append(script)
          const remote = document.createElement('script')
          remote.src = 'https://script.example.test/x.js'
          document.body.append(remote)
          document.querySelector('#js').click()
          const sent = await fetch('https://fetch.example.test/').then(() => true, () => false)
          document.querySelector('#out').submit()
          await new Promise(resolve => setTimeout(resolve, 400))
          return { ran: window.ran, sent }
        })
        assert.deepEqual(result, { ran: [], sent: false })
        assert.deepEqual(outside, [])
        assert.ok(page.url().startsWith(`http://127.0.0.1:${PORT}/`))
        await page.close()
      })
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
