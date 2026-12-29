import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { readFileSync, realpathSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

const en = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'))
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

// One quiet line while a mail waits: who it goes to, and Undo. The rest comes
// with the pointer or the keyboard, and Undo never moves from under either.
test('the undo bar is one small line that opens without moving Undo', { skip: !browserModule, timeout: 60000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/pendingSendToast`,import.meta.url)),
    root,
    plugins: [{ name: 'toast-fixture', resolveId(id) { if (id === '/toast-mount.js') return id }, load(id) { if (id === '/toast-mount.js') return `export {mount, unmount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: 5194, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 1024, height: 700 } })
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    await page.route('**/toast-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html data-theme="dark"><body style="background:#18191d"><div id="fixture"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5194/toast-fixture')
    await page.evaluate(async () => {
      await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { mount } = await import('/toast-mount.js')
      const Toast = (await import('/src/lib/components/common/PendingSendToast.svelte')).default
      const person = i => `Person Number ${i} <person.with.a.long.address.${i}@example-company.example>`
      const crowd = (from, n) => Array.from({ length: n }, (_, i) => person(from + i)).join(', ')
      const summaries = {
        one: { mode: 'reply', people: ['Anna Example'], to: 'Anna Example <anna@example.test>', cc: '', bcc: '' },
        many: { mode: 'reply-all', people: Array.from({ length: 150 }, (_, i) => `Person Number ${i}`), to: crowd(0, 60), cc: crowd(60, 60), bcc: crowd(120, 30) },
      }
      const { unmount } = await import('/toast-mount.js')
      let bar
      window.done = []
      window.show = (who, more = {}) => {
        if (bar) unmount(bar)
        bar = mount(Toast, { target: document.querySelector('#fixture'), props: {
          dispatchAt: new Date(Date.now() + 20000).toISOString(), now: Date.now(), summary: summaries[who],
          onSendNow: () => window.done.push('send'), onUndo: () => window.done.push('undo'), onEditRecipients: () => window.done.push('edit'), ...more,
        } })
      }
    })
    const bar = page.locator('[data-pending-send-toast]')
    const button = name => bar.getByRole('button', { name, exact: true })
    const extras = ['Edit recipients', 'Send now']
    // What is at its middle, since a clipped button still has its own size.
    const seen = name => button(name).evaluate(element => { const box = element.getBoundingClientRect(); return element.contains(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2)) })
    const show = async (who, more) => { await page.mouse.move(5, 5); await page.evaluate(([who, more]) => window.show(who, more), [who, more]); await page.waitForTimeout(100) }

    await show('one')
    const rest = await bar.boundingBox()
    assert.ok(rest.height <= 36 && rest.width <= 300, `small at rest: ${JSON.stringify(rest)}`)
    assert.equal(await bar.getByRole('status').innerText(), 'Sending to Anna Example')
    assert.equal(await seen('Undo'), true)
    for (const name of extras) assert.equal(await seen(name), false, `${name} waits for the pointer`)

    // The pointer opens it; what it is about to press stays where it was.
    const undo = await button('Undo').boundingBox()
    await page.mouse.move(undo.x + 5, undo.y + 5); await page.waitForTimeout(200)
    for (const name of extras) assert.equal(await seen(name), true, name)
    assert.deepEqual(await button('Undo').boundingBox(), undo)
    assert.equal((await bar.boundingBox()).height, rest.height, 'one recipient fits on the line')
    assert.equal(await bar.getByRole('status').getAttribute('title'), 'Anna Example <anna@example.test>')
    await page.mouse.click(undo.x + 5, undo.y + 5)
    for (const name of extras) await button(name).click()
    assert.deepEqual(await page.evaluate(() => window.done), ['undo', 'edit', 'send'])
    await page.evaluate(() => document.activeElement.blur())
    await page.mouse.move(5, 5); await page.waitForTimeout(200)
    for (const name of extras) assert.equal(await seen(name), false, `${name} goes with the pointer`)

    // The keyboard reaches all three in the order they stand in, and sees them.
    await show('one')
    for (const name of [...extras, 'Undo']) {
      await page.keyboard.press('Tab')
      assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), name)
      for (const each of extras) assert.equal(await seen(each), true, `${each} with the focus on ${name}`)
    }

    // What needs an answer does not wait to be pointed at.
    await show('one', { manualRecovery: true })
    for (const name of extras) assert.equal(await seen(name), true, name)
    assert.equal(await bar.getByRole('status').innerText(), en.pendingSend.recoveryRequired)
    await show('one', { dispatching: true })
    for (const name of [...extras, 'Undo']) assert.equal(await button(name).isDisabled(), true, name)

    // A reply-all to a large group says how many, lists them all when opened,
    // and pushes no control out of the window.
    await show('many')
    assert.equal(await bar.getByRole('status').innerText(), 'Sending to Person Number 0 and 149 others')
    assert.ok((await bar.boundingBox()).height <= 36)
    for (const [width, height] of [[1024, 700], [320, 480], [800, 260], [320, 240]]) {
      await page.setViewportSize({ width, height })
      await button('Undo').hover(); await page.waitForTimeout(150)
      for (const name of [...extras, 'Undo']) {
        const box = await button(name).boundingBox()
        assert.ok(box, `${name} not rendered at ${width}x${height}`)
        assert.ok(box.x >= 0 && box.y >= 0 && box.x + box.width <= width && box.y + box.height <= height, `${name} outside ${width}x${height}: ${JSON.stringify(box)}`)
      }
      if (process.env.POSTI_TOAST_SHOT) await page.screenshot({ path: process.env.POSTI_TOAST_SHOT + width + 'x' + height + '.png' })
      const box = await bar.boundingBox()
      assert.ok(box.x >= 0 && box.y >= 0 && box.x + box.width <= width && box.y + box.height <= height, `bar outside ${width}x${height}: ${JSON.stringify(box)}`)
    }
    assert.match(await bar.locator('[data-pending-send-recipients]').innerText(), /Reply All[\s\S]*Person Number 0 [\s\S]*Person Number 149 /i)
    assert.deepEqual(errors, [])
  } finally {
    await browser.close()
    await server.close()
  }
})
