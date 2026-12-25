// A quoted mail stands in the app's own window, not in the locked frame of the
// reader. So what the composer keeps of it must not load anything from the
// network and must not be drawn over the rest of the app.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5533

// All of these pass the HTML cleaning and the address-based image blocking.
const LOADS = {
  'escaped address in a table': String.raw`<table style="background:url(\68ttps://t.example.test/a.png)"><tr><td>x</td></tr></table>`,
  'image-set in a cell': `<table><tr><td style="background-image:image-set('https://t.example.test/b.png' 1x)">x</td></tr></table>`,
  'address without a scheme': `<table><tr><th style="background:url(//t.example.test/c.png)">x</th></tr></table>`,
  'address in a variable': String.raw`<table style="--a:url(\68ttps://t.example.test/d.png);background:var(--a)"><tr><td>x</td></tr></table>`,
  'address in the default of a variable': String.raw`<table style="background:var(--none, u\72l(https://t.example.test/f.png))"><tr><td style="background-image:var(--none, u\72l(https://t.example.test/g.png))">x</td></tr></table>`,
  'style in a font colour': String.raw`<p><font color="red;background:url(\68ttps://t.example.test/e.png)">x</font></p>`,
}
const COVERS = {
  'fixed table': '<table style="position:fixed;top:0;left:0;width:800px;height:600px;background:red"><tr><td>x</td></tr></table>',
  'table pulled up': '<table style="margin-top:-400px;margin-left:-300px;width:800px;height:600px;background:red"><tr><td>x</td></tr></table>',
  'fixed font': '<p><font color="red;position:fixed;top:0;left:0;width:800px;height:600px;background:red">x</font></p>',
  'link with the app\'s own classes': '<p><a class="fixed inset-0 z-50 bg-primary" href="https://x.example.test/">x</a></p>',
}

test('a quoted mail loads nothing and stays inside the composer', { skip: !browserModule, timeout: 240000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({
    cacheDir: fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/composerQuoteSafety`, import.meta.url)),
    root,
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
    await page.route('**/quote-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body style="margin:0"><div id="toolbar" style="height:300px">app</div><div id="scroller" style="margin-left:200px;width:400px;height:250px;overflow:auto"><div id="fixture" style="height:100%"></div></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/quote-fixture`)
    await page.evaluate(async () => {
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { createComposerEditor } = await import('/src/lib/components/composer/composerEditor.ts')
      window.editor = createComposerEditor(document.querySelector('#fixture'), { onUpdate: () => {} })
    })
    const quote = async html => {
      outside.length = 0
      await page.evaluate(content => window.editor.commands.setContent(`<p>Hi</p><blockquote type="cite">${content}</blockquote>`), html)
      await page.waitForTimeout(150)
    }
    for (const [name, html] of Object.entries(LOADS)) {
      await t.test(name, async () => { await quote(html); assert.deepEqual(outside, []) })
    }
    for (const [name, html] of Object.entries(COVERS)) {
      await t.test(name, async () => {
        await quote(html)
        const over = await page.evaluate(() => [[10, 10], [400, 150], [100, 400]].map(([x, y]) => !!document.elementFromPoint(x, y)?.closest('.composer-editor')))
        assert.deepEqual(over, [false, false, false], 'drawn over the app')
      })
    }
    await t.test('a wide table can be scrolled to its end', async () => {
      await quote(`<table><tr>${'<td>column</td>'.repeat(30)}</tr></table>`)
      const last = page.locator('#fixture td').last()
      const visible = () => last.evaluate(cell => {
        const box = cell.getBoundingClientRect()
        return cell.contains(document.elementFromPoint(box.right - 5, box.top + 5))
      })
      assert.equal(await visible(), false)
      await last.evaluate(cell => cell.scrollIntoView({ inline: 'end' }))
      assert.equal(await visible(), true)
    })
    await t.test('ordinary looks are kept', async () => {
      const table = '<table style="width: 300px; background: #eee url(data:image/gif;base64,R0lGODlhAQABAAAAACw=)"><tr><td style="padding: 4px; border: 1px solid #ccc">x</td></tr></table>'
      await quote(`${table}<p><font color="#c00">red</font> <font color="navy">blue</font></p>`)
      const html = await page.evaluate(() => window.editor.getHTML())
      for (const kept of ['width: 300px', 'rgb(238, 238, 238)', 'data:image/gif', 'padding: 4px', '1px solid rgb(204, 204, 204)', 'color: rgb(204, 0, 0)', 'color: navy']) assert.ok(html.includes(kept), `${kept} in ${html}`)
    })
  } finally {
    await browser.close()
    await server.close()
  }
})
