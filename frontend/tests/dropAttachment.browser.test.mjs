import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

// Owner report 2026-12-22: a file dropped on the message did not become an
// attachment, and nothing said so.
test('a file dropped on the message is attached in every format', { skip: !browserModule, timeout: 240000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5405, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    for (const format of ['rich', 'markdown', 'plain']) for (const [name, type, bytes] of [['sopimus.pdf', 'application/pdf', [37, 80, 68, 70, 0, 1, 2, 3, 255]], ['muistio.txt', 'text/plain', [72, 101, 105]]]) {
      await t.test(`${name}, ${format}`, async () => {
        const page = await browser.newPage({ viewport: { width: 900, height: 700 } })
        await page.route('**/drop-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body style="margin:0"><div id="fixture" style="height:100vh"></div></body></html>' }))
        await page.goto('http://127.0.0.1:5405/drop-fixture')
        await page.evaluate(async format => {
          window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
          window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
          await import('/src/app.css')
          await (await import('/src/lib/i18n/index.ts')).initI18n('en')
          ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat(format)
          const api = new Proxy({ getAccount: async () => ({}), draftHistoryTree: async () => ({ nodes: [] }), draftHistoryState: async () => '', draftHistoryCommit: async () => '', putDraftAttachmentBlob: async () => 'h', getSendLaterSetup: async () => ({ configured: false }) }, { get: (target, key) => target[key] || (async () => []) })
          const { mount } = await import('/test-mount.js')
          mount((await import('/src/lib/components/composer/Composer.svelte')).default, { target: document.querySelector('#fixture'), props: { accountId: 'fixture', api, variant: 'compact', initialMessage: { from: { address: 'me@example.test' }, to: [], cc: [], bcc: [], subject: 'liitetesti', html_body: '', text_body: '', attachments: [] } } })
        }, format)
        await page.waitForTimeout(900)
        const target = await page.evaluate(({ name, type, bytes }) => {
          const root = document.querySelector('[data-composer-root]').getBoundingClientRect()
          const x = root.left + root.width / 2, y = root.top + root.height * 0.45
          const node = document.elementFromPoint(x, y)
          const dataTransfer = new DataTransfer()
          dataTransfer.items.add(new File([new Uint8Array(bytes)], name, { type }))
          for (const event of ['dragenter', 'dragover', 'drop']) node.dispatchEvent(new DragEvent(event, { bubbles: true, cancelable: true, clientX: x, clientY: y, dataTransfer }))
          return node.outerHTML.slice(0, 120)
        }, { name, type, bytes })
        await page.waitForTimeout(500)
        assert.equal(await page.locator(`[title="${name}"]`).count(), 1, `one attachment; dropped on ${target}`)
        const text = await page.evaluate(() => [...document.querySelectorAll('[contenteditable],textarea')].map(node => node.value ?? node.innerText).join('|'))
        assert.ok(!text.includes('Hei'), 'the file is not pasted into the text')
        assert.equal(await page.locator('[data-composer-root].ring-2').count(), 0, 'the drop outline is gone')
        await page.close()
      })
    }
  } finally { await browser.close(); await server.close() }
})
