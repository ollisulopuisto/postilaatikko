import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { writeFile, rm } from 'node:fs/promises'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH

test('a helper pairing code previews the helper, reports failures and pairs', { skip: !browserModule, timeout: 120000 }, async () => {
  const { chromium } = await import(browserModule)
  const root = fileURLToPath(new URL('..', import.meta.url))
  const harness = new URL('../.pairing-test.html', import.meta.url)
  await writeFile(harness, '<html class="dark"><body><main style="max-width:760px;padding:24px;margin:auto"></main><script type="module">import "/src/app.css";import {mount} from "svelte";import {initI18n} from "/src/lib/i18n/index.ts";import View from "/src/lib/components/settings/MailboxServiceAccess.svelte";await initI18n();mount(View,{target:document.querySelector("main")});</script></body></html>')
  const server = spawn(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '5189', '--strictPort'], { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] })
  let log = ''
  server.stdout.on('data', data => { log += data })
  server.stderr.on('data', data => { log += data })
  let browser
  try {
    for (let i = 0; i < 100; i++) {
      try { if ((await fetch('http://127.0.0.1:5189/.pairing-test.html')).ok) break } catch { /* starting */ }
      if (server.exitCode !== null || i === 99) throw new Error(log)
      await delay(100)
    }
    browser = await chromium.launch({ ...(process.env.POSTI_CHROMIUM_BUNDLED ? {} : { executablePath: process.env.CHROME_BIN || '/usr/bin/google-chrome-stable' }), headless: true, args: ['--no-sandbox'] })
    const page = await browser.newPage({ viewport: { width: 1050, height: 1100 } })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.addInitScript(() => {
      window.calls = []
      let attempts = 0
      const status = { connected: true, writeAuthorized: false, accountManagementAuthorized: false, draftAccessAuthorized: false, sendAuthorized: false }
      window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => {
        window.calls.push([key, ...args])
        if (key === 'GetLanguage') return 'en'
        if (key === 'GetMailboxServiceEndpoint') return status.accountManagementAuthorized ? 'https://helper.example:8029' : 'http://127.0.0.1:8029'
        if (key === 'GetMailboxServiceLifecycleStatus') return { supported: false }
        if (key === 'GetMailboxServiceStatus') return { ...status }
        if (key === 'PreviewMailboxPairingCode') return { address: 'helper.example:8029', fingerprint: 'AB12 CD34 EF56 7890', expiresAt: '' }
        if (key === 'PairRemoteMailboxService') {
          attempts++
          if (attempts === 1) throw new Error('the helper rejected this code')
          status.accountManagementAuthorized = true
          return { ...status }
        }
        return null
      } }) } }
    })
    await page.goto('http://127.0.0.1:5189/.pairing-test.html')
    const pair = page.getByRole('button', { name: 'Pair', exact: true })
    // First render waits on a cold Vite start; the shared CI runner can take over 30 s.
    await pair.waitFor({ timeout: 60000 })
    assert.ok(await pair.isDisabled(), 'Pair is disabled until a code is entered')
    await page.getByLabel('Pairing code').fill('PLK-ABCDE-FGHJK')
    await page.getByText(/Helper helper\.example:8029, certificate AB12 CD34 EF56 7890/).waitFor()
    await page.getByLabel('Name for this desktop (optional)').fill('Work laptop')
    await pair.click()
    await page.getByText('Pairing failed: the helper rejected this code', { exact: true }).waitFor()
    await pair.click()
    await page.getByText(/^Paired\. Mail and accounts now come from the helper/).waitFor()
    const pairCalls = await page.evaluate(() => window.calls.filter(call => call[0] === 'PairRemoteMailboxService'))
    assert.deepEqual(pairCalls[1], ['PairRemoteMailboxService', 'PLK-ABCDE-FGHJK', 'Work laptop'])
    assert.equal(await page.getByLabel('Pairing code').inputValue(), '')
    if (process.env.POSTI_PAIRING_SCREENSHOT) await page.screenshot({ path: process.env.POSTI_PAIRING_SCREENSHOT, fullPage: true })
    assert.deepEqual(errors, [])
  } finally {
    if (browser) await browser.close()
    server.kill()
    await rm(harness, { force: true })
  }
})
