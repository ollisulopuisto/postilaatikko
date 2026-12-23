import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_BROWSER_CAPTURE_DIR

// Owner 2026-12-22: moving a name from To to Cc worked, but "it was just SUPER
// particular about the location". The whole row takes the name.
test('a recipient dropped anywhere on a field\'s row moves there', { skip: !browserModule, timeout: 240000 }, async t => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5403, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  const open = async (cc = ['Mikko']) => {
    const page = await browser.newPage({ viewport: { width: 900, height: 700 } })
    await page.route('**/recipients-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body style="margin:0"><div id="fixture" style="height:100vh"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5403/recipients-fixture')
    await page.evaluate(async cc => {
      window.runtime = { EventsOnMultiple: () => () => {}, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: () => async () => [] }) } }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      ;(await import('/src/lib/stores/settings.svelte.ts')).setComposerFormat('rich')
      const api = new Proxy({ getAccount: async () => ({}), draftHistoryTree: async () => ({ nodes: [] }), draftHistoryState: async () => '', draftHistoryCommit: async () => '', getSendLaterSetup: async () => ({ configured: false }) }, { get: (target, key) => target[key] || (async () => []) })
      const people = names => names.map(name => ({ name, address: `${name.toLowerCase()}@example.test` }))
      const { mount } = await import('/test-mount.js')
      mount((await import('/src/lib/components/composer/Composer.svelte')).default, { target: document.querySelector('#fixture'), props: { accountId: 'fixture', api, variant: 'compact', initialMessage: { from: { address: 'me@example.test' }, to: people(['Tomi', 'Tanja']), cc: people(cc), bcc: [], subject: 'Re: Hei', html_body: '<p>Moi</p>', text_body: 'Moi', attachments: [] } } })
    }, cc)
    await page.locator('.composer-editor').waitFor()
    await page.waitForTimeout(400)
    return page
  }
  const row = (page, field) => page.locator(`[data-recipient-row="${field}"]`)
  const names = async (page, field) => await row(page, field).count() ? (await row(page, field).locator('[role="listitem"]').allInnerTexts()).map(text => text.trim()) : null
  const chip = (page, name) => page.locator('[role="listitem"]').filter({ hasText: name })
  const middle = box => ({ x: box.x + box.width / 2, y: box.y + box.height / 2 })
  // Real mouse input, so the browser runs its own drag and drop.
  const drag = async (page, name, target, before) => {
    const from = middle(await chip(page, name).boundingBox())
    await page.mouse.move(from.x, from.y); await page.mouse.down()
    await page.mouse.move(from.x + 6, from.y + 4, { steps: 3 })
    await page.waitForTimeout(100)
    const to = await target()
    await page.mouse.move(to.x, to.y, { steps: 6 })
    if (before) await before()
    await page.mouse.up()
    await page.waitForTimeout(150)
  }
  const spots = {
    label: async page => { const box = await row(page, 'cc').boundingBox(); return { x: box.x + 30, y: box.y + box.height / 2 } },
    'top edge': async page => { const box = await row(page, 'cc').boundingBox(); return { x: box.x + box.width / 2, y: box.y + 2 } },
    'far right': async page => { const box = await row(page, 'cc').boundingBox(); return { x: box.x + box.width - 4, y: box.y + box.height - 4 } },
  }
  try {
    for (const [name, spot] of Object.entries(spots)) await t.test(`dropped on the row's ${name}`, async () => {
      const page = await open()
      await drag(page, 'Tomi', () => spot(page), captures && name === 'label' ? () => page.screenshot({ path: `${captures}/recipient-drag.png` }) : undefined)
      assert.deepEqual(await names(page, 'to'), ['Tanja'])
      assert.deepEqual((await names(page, 'cc')).sort(), ['Mikko', 'Tomi'])
      await page.close()
    })
    await t.test('fields that are not shown appear while dragging', async () => {
      const page = await open([])
      assert.equal(await row(page, 'cc').count(), 0)
      await drag(page, 'Tomi', async () => { const box = await row(page, 'bcc').boundingBox(); return { x: box.x + 200, y: box.y + 10 } })
      assert.deepEqual([await names(page, 'to'), await names(page, 'cc'), await names(page, 'bcc')], [['Tanja'], null, ['Tomi']])
      await page.close()
    })
    await t.test('dropped in the message, the name stays where it was', async () => {
      const page = await open()
      await drag(page, 'Tomi', async () => middle(await page.locator('.composer-editor').boundingBox()))
      assert.deepEqual([await names(page, 'to'), await names(page, 'cc'), await names(page, 'bcc')], [['Tomi', 'Tanja'], ['Mikko'], null])
      assert.ok(!(await page.locator('.composer-editor').innerText()).includes('omi'))
      await page.close()
    })
    await t.test('someone already in the field is not added twice', async () => {
      const page = await open(['Tomi'])
      const from = middle(await row(page, 'to').locator('[role="listitem"]').first().boundingBox())
      await page.mouse.move(from.x, from.y); await page.mouse.down(); await page.mouse.move(from.x + 6, from.y + 4, { steps: 3 }); await page.waitForTimeout(100)
      const to = await spots.label(page); await page.mouse.move(to.x, to.y, { steps: 6 }); await page.mouse.up(); await page.waitForTimeout(150)
      assert.deepEqual([await names(page, 'to'), await names(page, 'cc')], [['Tanja'], ['Tomi']])
      await page.close()
    })
    await t.test('order within a field can be changed', async () => {
      const page = await open()
      await drag(page, 'Tomi', async () => { const box = await row(page, 'to').boundingBox(); return { x: box.x + box.width - 120, y: box.y + box.height / 2 } })
      assert.deepEqual(await names(page, 'to'), ['Tanja', 'Tomi'])
      await drag(page, 'Tomi', async () => { const box = await row(page, 'to').boundingBox(); return { x: box.x + 5, y: box.y + box.height / 2 } })
      assert.deepEqual(await names(page, 'to'), ['Tomi', 'Tanja'])
      await page.close()
    })
  } finally { await browser.close(); await server.close() }
})
