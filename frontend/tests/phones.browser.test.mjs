import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { mkdirSync, readFileSync, realpathSync } from 'node:fs'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const captures = process.env.POSTI_PHONES_CAPTURES
const PORT = 5601

test('Settings: a phone is added with a QR code, listed and removed', { skip: !browserModule, timeout: 90000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  if (captures) mkdirSync(captures, { recursive: true })
  const server = await createServer({
    root, cacheDir: join(root, 'node_modules/.vite-test', String(process.pid), 'phones'), logLevel: 'error',
    plugins: [{ name: 'phones-mount', resolveId(id) { if (id === '/phones-mount.js') return id }, load(id) { if (id === '/phones-mount.js') return `export {mount,unmount} from 'svelte'` } }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : process.env.POSTI_CHROMIUM_PATH, headless: true, args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 760, height: 760 }, deviceScaleFactor: captures ? 2 : 1 })
    page.setDefaultTimeout(12000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    await page.route('**/phones-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body><div id="fixture" style="padding:24px"></div></body></html>' }))
    await page.goto(`http://127.0.0.1:${PORT}/phones-fixture`)
    const sample = process.env.POSTI_PHONES_LINK ? JSON.parse(readFileSync(process.env.POSTI_PHONES_LINK, 'utf8')) : { link: 'openmailbox://pair?code=test', qr: ['101', '011', '110'], host: 'helper.example.ts.net' }
    await page.evaluate(async sample => {
      await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
      window.helper = { problem: '', phones: [], links: 0, removed: [], minutes: 15, fail: false }
      window.runtime = new Proxy({ EventsOnMultiple: () => () => {} }, { get: (t, k) => t[k] || (() => Promise.resolve()) })
      window.go = { app: { App: new Proxy({
        GetPhones: async () => ({ problem: window.helper.problem, phones: structuredClone(window.helper.phones) }),
        NewPhoneLink: async () => { if (window.helper.fail) throw new Error('private detail'); window.helper.links++; return { ...sample, expiresAt: new Date(Date.now() + window.helper.minutes * 60000).toISOString() } },
        RemovePhone: async id => { window.helper.removed.push(id); window.helper.phones = window.helper.phones.filter(p => p.id !== id) },
      }, { get: (t, k) => t[k] || (async () => null) }) } }
      await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const { mount, unmount } = await import('/phones-mount.js')
      const Phones = (await import('/src/lib/components/settings/Phones.svelte')).default
      let shown
      window.show = async () => { if (shown) await unmount(shown); shown = mount(Phones, { target: document.querySelector('#fixture') }) }
      await window.show()
    }, sample)
    const button = name => page.getByRole('button', { name, exact: true })
    const qr = page.locator('[data-phone-qr]')
    const look = async name => {
      if (!captures) return
      for (const theme of ['light', 'dark']) {
        await page.evaluate(theme => { document.documentElement.dataset.theme = theme; document.documentElement.className = theme }, theme)
        await page.waitForTimeout(350)
        await page.getByRole('dialog').first().screenshot({ path: join(captures, `${name}-${theme}.png`) })
      }
    }

    // The first phone: the button shows the code at once, dark on white.
    await button('Lisää puhelin…').click()
    await qr.waitFor()
    await page.getByText('Osoita iPhonen kameralla').waitFor()
    await page.getByText('helper.example.ts.net').waitFor()
    assert.equal(await qr.locator('rect').getAttribute('fill'), '#fff')
    if (!process.env.POSTI_PHONES_LINK) assert.equal(await qr.locator('path').getAttribute('d'), 'M0 0h1v1h-1zM2 0h1v1h-1zM1 1h2v1h-2zM0 2h2v1h-2z')
    await look('1-qr')

    // The phone used it: the code goes away and the phone is in the list.
    await page.evaluate(() => { window.helper.phones = [{ id: 'p1', name: 'Testi-iPhone', createdAt: '2026-12-28T10:00:00Z' }] })
    await page.locator('[data-phone-connected]').waitFor()
    assert.match(await page.locator('[data-phone-connected]').innerText(), /Testi-iPhone on yhdistetty\./)
    assert.equal(await qr.count(), 0)
    assert.equal(await page.getByRole('listitem').count(), 1)
    await look('2-connected')

    // A code whose time is over is not left on screen.
    await page.evaluate(() => { window.helper.minutes = 0 })
    await button('Lisää puhelin').click()
    await page.getByText('Koodi vanheni.').waitFor()
    assert.equal(await qr.count(), 0)
    await page.evaluate(() => { window.helper.minutes = 15; window.helper.fail = true })
    await button('Tee uusi koodi').click()
    await page.getByRole('alert').getByText('Ei onnistunut. Yritä uudelleen.').waitFor()
    assert.equal(await page.getByText('private detail').count(), 0)

    // Removing asks first.
    await button('Poista puhelin Testi-iPhone').click()
    const ask = page.getByRole('alertdialog')
    await ask.getByText('Jo ajastetut viestit lähetetään silti.').waitFor()
    assert.deepEqual(await page.evaluate(() => window.helper.removed), [])
    await ask.getByRole('button', { name: 'Poista', exact: true }).click()
    await page.waitForFunction(() => !document.querySelector('[role=dialog] li'))
    assert.deepEqual(await page.evaluate(() => window.helper.removed), ['p1'])

    // With phones the button opens the list, and makes no code by itself.
    await page.evaluate(async () => { window.helper.fail = false; window.helper.links = 0; window.helper.phones = [{ id: 'p2', name: 'Toinen', createdAt: '2026-12-28T10:00:00Z' }]; await window.show() })
    await button('Puhelimet…').click()
    await page.getByRole('listitem').waitFor()
    assert.equal(await page.evaluate(() => window.helper.links), 0)

    // When no phone can be added, the row says why and has no button.
    for (const [problem, text] of [['local', 'Vaatii, että posti haetaan toiselta tietokoneelta.'], ['old_helper', 'Palvelin on liian vanha. Päivitä se.']]) {
      await page.evaluate(async problem => { window.helper.problem = problem; await window.show() }, problem)
      await page.locator(`[data-phones-problem="${problem}"]`).getByText(text).waitFor()
      assert.equal(await page.locator('#fixture').getByRole('button').count(), 0)
    }
    assert.deepEqual(errors, [])
  } finally { await browser.close(); await server.close() }
})
