import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

// #634: cancelling must not lose the message without a word.
test('cancelling in the Scheduled view says where the message went, or asks', { skip: !browserModule, timeout: 240000 }, async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const server = await createServer({ root, plugins: [{ name: 'mount', resolveId: id => id === '/test-mount.js' ? id : null, load: id => id === '/test-mount.js' ? `export {mount} from 'svelte'` : null }], server: { host: '127.0.0.1', port: 5407, strictPort: true }, logLevel: 'error' })
  await server.listen()
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage({ viewport: { width: 1000, height: 700 } })
    await page.route('**/cancel-fixture', r => r.fulfill({ contentType: 'text/html', body: '<html><body><div id="fixture" style="height:100vh;display:flex"></div><div id="toasts"></div></body></html>' }))
    await page.goto('http://127.0.0.1:5407/cancel-fixture')
    await page.evaluate(async () => {
      window.asked = []; window.canKeep = true
      const job = { id: 'job', accountId: 'a', draftId: '', state: 'queued', dueAt: new Date(Date.now() + 36e5).toISOString(), code: '', subject: 'Retki', previewAvailable: true, draftCleanup: '' }
      let jobs = [job]
      const calls = {
        GetScheduledPage: () => ({ jobs, total: jobs.length, keyAvailable: true }),
        UpdateScheduledMessage: (id, action) => {
          if (action === 'refresh') return { job }
          window.asked.push(action)
          if (action === 'cancel' && !window.canKeep) return { job: {}, error: 'no', textAtRisk: true }
          jobs = []
          return { job: { ...job, state: 'cancelled' } }
        },
      }
      window.runtime = { EventsOnMultiple: (name, run) => { if (name === 'scheduled:changed') window.refreshPane = run; return () => {} }, EventsOff: () => {} }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => calls[key] ? calls[key](...args) : [] }) } }
      window.reset = keep => { window.canKeep = keep; jobs = [job] }
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const { mount } = await import('/test-mount.js')
      mount((await import('/src/lib/components/ui/toast/ToastContainer.svelte')).default, { target: document.querySelector('#toasts') })
      mount((await import('/src/lib/components/scheduled/ScheduledPane.svelte')).default, { target: document.querySelector('#fixture') })
    })
    const cancel = page.locator('[data-native-action="scheduled.cancel"]')
    await cancel.click()
    await page.getByText('The message is in Drafts').waitFor()
    await cancel.waitFor({ state: 'detached' })
    await page.evaluate(() => { window.asked = []; window.reset(false); window.refreshPane() })
    await cancel.waitFor()
    await cancel.click()
    await page.getByText('The message is still scheduled').waitFor()
    assert.deepEqual(await page.evaluate(() => window.asked), ['cancel'], 'nothing is thrown away unasked')
    await page.getByRole('button', { name: 'Keep scheduled' }).click()
    assert.equal(await page.getByText('The message is still scheduled').count(), 0)
    await cancel.click()
    await page.getByRole('button', { name: 'Cancel anyway' }).click()
    await cancel.waitFor({ state: 'detached' })
    assert.deepEqual(await page.evaluate(() => window.asked), ['cancel', 'cancel', 'cancel_discard'])
  } finally { await browser.close(); await server.close() }
})
