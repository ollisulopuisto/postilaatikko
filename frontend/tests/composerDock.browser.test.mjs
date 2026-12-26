import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR

// Owner request 2026-12-22: collapse the compose panel, or move it, to see the
// message being answered.
test('the compose panel collapses to a bar and moves, and keeps the draft', { skip: !browserModule, timeout: 240000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5401, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
    await page.route('**/dock-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body style="margin:0"><div id="fixture"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5401/dock-fixture')
    await page.evaluate(async () => {
      window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich')
      const identity = { id: 'i1', accountId: 'fixture', email: 'me@example.test', name: 'Me', isDefault: true }
      window.sends = 0; window.closeCalls = 0
      const api = new Proxy({
        getIdentities: async () => [identity], getAllAccountIdentities: async () => [{ account: { id: 'fixture', name: 'Fixture', email: 'me@example.test' }, identities: [identity] }],
        getAccount: async () => ({}), draftHistoryTree: async () => ({ nodes: [] }), draftHistoryState: async () => '', draftHistoryCommit: async () => '',
        getSendLaterSetup: async () => ({ configured: false }), saveDraft: async () => ({ id: 'd1', syncStatus: 'synced' }),
        queuePendingSend: async () => { window.sends++ }, openComposerWindow: async () => {},
      }, { get: (target, key) => target[key] || (async () => []) })
      const { mount } = await import('/test-mount.js')
      mount((await import('/tests/fixtures/ComposerDockFixture.svelte')).default, { target: document.querySelector('#fixture'), props: { api, onClose: () => { window.closeCalls++ }, initialMessage: { from: { address: 'me@example.test' }, to: [{ address: 'to@example.test' }], cc: [], bcc: [], subject: 'Re: Retki', html_body: '<p>Moi</p>', text_body: 'Moi', attachments: [], reply_mode: 'reply' } } })
    })
    const editor = page.locator('.composer-editor')
    await editor.waitFor()
    await page.waitForTimeout(500)
    const panel = page.locator('.compact-composer-host')
    const shot = name => captures ? page.screenshot({ path: `${captures}/${name}.png` }) : null
    const settle = () => page.waitForTimeout(100)
    const drag = async (from, dx, dy) => {
      await page.mouse.move(from.x, from.y); await page.mouse.down()
      await page.mouse.move(from.x + dx / 2, from.y + dy / 2, { steps: 4 }); await page.mouse.move(from.x + dx, from.y + dy, { steps: 4 })
      await page.mouse.up()
      await settle()
    }
    const middle = box => ({ x: box.x + box.width / 2, y: box.y + box.height / 2 })
    const grip = page.getByRole('button', { name: 'Move message', exact: true })
    await editor.click(); await page.keyboard.type('Tulen mukaan. ')
    await shot('dock-open')

    await t.test('collapses, and the draft and cursor come back', async () => {
      await page.getByRole('button', { name: 'Collapse to a bar', exact: true }).click()
      await settle()
      assert.ok((await panel.boundingBox()).height < 60)
      assert.ok(await editor.isHidden())
      assert.ok(await page.getByRole('button', { name: 'Restore message: Re: Retki', exact: true }).isVisible())
      await shot('dock-collapsed')
      await page.keyboard.press('ControlOrMeta+Enter'); await page.keyboard.press('Escape')
      await page.waitForTimeout(300)
      assert.deepEqual(await page.evaluate(() => [window.sends, window.closeCalls]), [0, 0], 'a hidden draft must not be sent or closed by a key')
      assert.equal(await page.getByRole('alertdialog').count(), 0)
      await page.getByRole('button', { name: 'Restore message: Re: Retki', exact: true }).click()
      await editor.waitFor()
      await settle()
      await page.keyboard.type('Terveisin')
      assert.match(await editor.innerText(), /Tulen mukaan\. Terveisin/)
    })
    await t.test('moves by its title bar and stays inside the window', async () => {
      const before = await panel.boundingBox()
      await drag(middle(await grip.boundingBox()), -300, -80)
      const moved = await panel.boundingBox()
      assert.ok(Math.abs(moved.x - before.x + 300) < 2 && Math.abs(moved.y - before.y + 80) < 2, JSON.stringify([before, moved]))
      await shot('dock-moved')
      await drag(middle(await grip.boundingBox()), -3000, -3000)
      const corner = await panel.boundingBox()
      assert.ok(corner.x >= 0 && corner.y >= 0, JSON.stringify(corner))
    })
    await t.test('the arrow keys move it', async () => {
      const before = await panel.boundingBox()
      await grip.focus(); await page.keyboard.press('ArrowRight'); await page.keyboard.press('ArrowDown')
      await settle()
      const after = await panel.boundingBox()
      assert.deepEqual([after.x - before.x, after.y - before.y], [40, 40])
    })
    await t.test('dragging the bar does not open it, and opening it near an edge keeps it in view', async () => {
      await page.getByRole('button', { name: 'Collapse to a bar', exact: true }).click()
      await settle()
      const title = page.getByRole('button', { name: 'Restore message: Re: Retki', exact: true })
      await drag(middle(await title.boundingBox()), 3000, 3000)
      assert.ok(await editor.isHidden(), 'the drag must not count as a click')
      await drag(middle(await title.boundingBox()), -3000, 3000)
      await title.click()
      await editor.waitFor()
      await page.waitForTimeout(200)
      const box = await panel.boundingBox()
      assert.ok(box.x >= 0 && box.y >= 0 && box.x + box.width <= 1280 && box.y + box.height <= 800, JSON.stringify(box))
    })
    await t.test('typing and selecting in the subject does not move it', async () => {
      const before = await panel.boundingBox()
      await drag(middle(await page.locator('#composer-subject').boundingBox()), 60, 30)
      assert.deepEqual(await panel.boundingBox(), before)
    })
  } finally { await browser.close(); await server.close() }
})
