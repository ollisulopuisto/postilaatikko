// The two searches of a folder, on this computer and on the mail server: late
// answers, removed results, opening a result that is only on the server. The
// real list with a synthetic backend whose answers the test gives one by one.
import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { fileURLToPath } from 'node:url'
import { readFileSync, realpathSync } from 'node:fs'
import { join } from 'node:path'

const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const PORT = 5529
const skip = !browserModule
const fi = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/fi.json', import.meta.url), 'utf8'))
let server, browser

before(async () => {
  if (skip) return
  const root = fileURLToPath(new URL('..', import.meta.url))
  server = await createServer({
    root,
    cacheDir: join(root, 'node_modules/.vite-test', String(process.pid), 'searchSources'),
    plugins: [{ name: 'fixture-mount', resolveId(id) { if (id === '/fixture-mount.js') return id }, load(id) { if (id === '/fixture-mount.js') return `import {mount} from 'svelte'; import {writable} from 'svelte/store'; import {createClassComponent} from 'svelte/legacy'; export {mount, writable, createClassComponent}` } }],
    server: { host: '127.0.0.1', port: PORT, strictPort: true, fs: { allow: [root, realpathSync(join(root, 'node_modules'))] } },
    logLevel: 'error',
  })
  await server.listen()
  const { chromium } = await import(browserModule)
  browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome-stable', headless: true, args: ['--no-sandbox'] })
})
after(async () => { await browser?.close(); await server?.close() })

async function open({ gmail }) {
  const page = await browser.newPage({ viewport: { width: 700, height: 900 } })
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  await page.route('**/one-list', route => route.fulfill({ contentType: 'text/html', body: '<html class="dark" data-theme="dark"><body style="margin:0"><div id="app" style="height:900px"></div></body></html>' }))
  await page.goto(`http://127.0.0.1:${PORT}/one-list`)
  await page.evaluate(async gmail => {
    await import('/src/app.css'); await import('/src/lib/iconify-offline.ts')
    localStorage.setItem('eterno-mail:inbox-display', 'chronological')
    const listeners = new Map()
    window.emit = (name, data) => { for (const callback of listeners.get(name) || []) callback(data) }
    window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? (name, callback) => { listeners.set(name, [...listeners.get(name) || [], callback]); return () => {} } : () => Promise.resolve() })
    window.row = (n, more = {}) => ({ threadId: `c${n}`, accountId: 'demo', folderId: 'inbox', subject: `Aihe ${n}.`, snippet: 'Hei', latestDate: new Date(Date.UTC(2026, 10, 29) - n * 60000).toISOString(), messageCount: 1, unreadCount: 0, participants: [{ name: 'Matti', email: 'matti@example.test' }], messageIds: [`m${n}`], ...more })
    window.hit = (n, more = {}) => ({ accountId: 'demo', folderId: 'inbox', uid: n, messageId: `m${n}`, isLocal: true, isRead: true, subject: `Aihe ${n}.`, snippet: 'Hei', fromName: 'Matti', fromEmail: 'matti@example.test', date: new Date(Date.UTC(2026, 10, 29) - n * 60000).toISOString(), ...more })
    // The questions the test answers itself.
    window.asked = []
    const held = ['IMAPSearchFolder', 'SearchMail', 'SearchConversations', 'GetSearchCount', 'FetchServerMessage', 'GetMessage']
    window.go = { app: { App: new Proxy({}, { get: (_, name) => (...args) => {
      if (held.includes(name)) return new Promise((resolve, reject) => window.asked.push({ name, args, resolve, reject: text => reject(new Error(text)) }))
      if (name === 'GetConversations') return Promise.resolve([window.row(90), window.row(91)])
      if (name === 'GetConversationCount') return Promise.resolve(2)
      return Promise.resolve([])
    } }) } }
    await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
    window.undo = await import('/src/lib/components/list/undoMutationEvents.ts')
    const { accountStore } = await import('/src/lib/stores/accounts.svelte.ts')
    const account = (id, gmail) => ({ account: { id, name: id, email: `${id}@example.test`, enabled: true, authType: gmail ? 'oauth2' : 'password', imapHost: gmail ? 'imap.gmail.com' : 'imap.example.test' }, folders: [], loading: false, syncing: false, error: null, lastSync: null })
    accountStore.accounts = [account('demo', gmail), account('other', !gmail)]
    const { createClassComponent } = await import('/fixture-mount.js')
    const List = (await import('/src/lib/components/list/MessageList.svelte')).default
    window.opened = []
    const { toasts } = await import('/src/lib/stores/toast.ts')
    window.said = () => { let last; toasts.subscribe(all => { last = all.at(-1)?.message })(); return last }
    window.list = createClassComponent({ component: List, target: document.querySelector('#app'), props: { accountId: 'demo', folderId: 'inbox', folderName: 'Saapuneet', folderType: 'folder', onConversationSelect: (...args) => window.opened.push(args) } })
  }, gmail)
  const rows = page.locator('[data-mail-row-key]')
  await rows.nth(1).waitFor({ timeout: 30000 })
  await page.evaluate(() => window.list.toggleSearchFocus())
  const box = page.getByRole('searchbox')
  await box.waitFor()
  const row = n => rows.filter({ hasText: `Aihe ${n}.` })
  const shown = () => rows.evaluateAll(nodes => nodes.map(node => Number(node.textContent.match(/Aihe (\d+)\./)[1])))
  const status = () => page.locator('[data-search-status]').innerText()
  const settle = () => page.waitForTimeout(120)
  // The next question of this name, waiting for it to be asked.
  const take = async name => {
    await page.waitForFunction(name => window.asked.some(item => item.name === name), name, { timeout: 5000 })
    const index = await page.evaluate(name => { window.taken ??= []; const at = window.asked.findIndex(item => item.name === name); window.taken.push(...window.asked.splice(at, 1)); return window.taken.length - 1 }, name)
    return {
      args: await page.evaluate(index => window.taken[index].args, index),
      answer: async value => { await page.evaluate(([index, value]) => window.taken[index].resolve(value), [index, value]); await settle() },
      fail: async text => { await page.evaluate(([index, text]) => window.taken[index].reject(text), [index, text]); await settle() },
    }
  }
  const hits = (...items) => page.evaluate(items => items.map(item => Array.isArray(item) ? window.hit(...item) : window.hit(item)), items)
  const found = async (items, totalCount) => ({ results: await hits(...items), totalCount })
  const waiting = () => page.evaluate(() => window.asked.map(item => item.name))
  // For the native menu; not on the screen.
  const refresh = () => page.locator('[data-native-action="list.refresh"]').evaluate(node => node.click())
  return { page, errors, refresh, rows, box, row, shown, status, settle, take, found, waiting, said: () => page.evaluate(() => window.said()), opened: () => page.evaluate(() => window.opened) }
}
const text = key => key.split('.').reduce((at, part) => at[part], fi)
const count = n => text('searchUI.resultCount').includes('plural') ? new RegExp(`^${n}\\b`) : new RegExp(String(n))

test('server search: only the answer to the latest question is shown', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, shown, status, take, found, waiting } = await open({ gmail: true })
  await box.pressSequentially('laskut', { delay: 20 })
  const first = await take('IMAPSearchFolder')
  assert.deepEqual(first.args, ['demo', 'inbox', 'laskut', 200])
  assert.equal(await status(), text('searchUI.searching'))
  assert.deepEqual(await waiting(), [], 'one question for the whole word, and none to the local index')
  await box.fill('lasku')
  const second = await take('IMAPSearchFolder')
  await first.answer(await found([1, 2], 2))
  assert.deepEqual(await shown(), [], 'an answer to the old question')
  await second.answer(await found([3, 4], 9))
  assert.deepEqual(await shown(), [3, 4])
  assert.match(await status(), count(9))

  // An empty field ends the search; what is under way no longer matters.
  await box.fill('laskuja')
  const third = await take('IMAPSearchFolder')
  await box.fill('')
  assert.deepEqual(await shown(), [90, 91], 'the folder is back')
  await third.answer(await found([5], 1))
  await box.fill('lasku')
  assert.deepEqual(await shown(), [], 'and nothing of the old search shows when a new one starts')
  await (await take('IMAPSearchFolder')).fail('i/o timeout')
  await page.locator('[data-list-load-error]').getByText(text('viewer.searchTimedOut')).waitFor()
  await page.locator('[data-list-load-error] button').click()
  await (await take('IMAPSearchFolder')).answer(await found([6], 1))
  assert.deepEqual(await shown(), [6])
  assert.equal(await page.locator('[data-list-load-error]').count(), 0)
  assert.deepEqual(errors, [])
  await page.close()
})

test('server search: a result that is not on this computer is fetched when it is opened', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, row, shown, status, settle, take, found, opened, said } = await open({ gmail: true })
  const away = { isLocal: false, messageId: '' }
  await box.fill('hei')
  await (await take('IMAPSearchFolder')).answer(await found([1, [2, away], [3, away], [4, away]], 9))
  await row(2).click()
  const fetch = await take('FetchServerMessage')
  assert.deepEqual(fetch.args, ['demo', 'inbox', 2])
  await fetch.answer({ id: 'm2', accountId: 'demo', threadId: 'whole-2', subject: 'Aihe 2.' })
  assert.deepEqual(await opened(), [['whole-2', 'inbox', 'demo', 'Aihe 2.']])
  // It is here now: opening it again asks for nothing.
  await row(2).click(); await settle()
  assert.equal((await opened()).length, 2)

  // The one clicked last wins, whichever answers first.
  await row(3).click()
  const slow = await take('FetchServerMessage')
  await row(1).click()
  const known = await take('GetMessage')
  assert.deepEqual(known.args, ['m1'])
  await known.answer({ id: 'm1', accountId: 'demo', threadId: 'whole-1' })
  await slow.answer({ id: 'm3', accountId: 'demo', threadId: 'whole-3', subject: 'Aihe 3.' })
  assert.deepEqual((await opened()).slice(2), [['whole-1', 'inbox', 'demo', 'Aihe 1.']])

  // Another account's message is never opened in its place.
  await row(3).click()
  await (await take('FetchServerMessage')).answer({ id: 'mx', accountId: 'other', threadId: 'whole-x' })
  assert.equal((await opened()).length, 3)
  // One that cannot be fetched now stays, and the user is told.
  await row(4).click()
  await (await take('FetchServerMessage')).fail('connection reset')
  assert.deepEqual(await shown(), [1, 2, 3, 4])
  assert.equal(await said(), text('messageList.serverResultFailed'))
  // A message that is gone from the server leaves the results.
  await row(4).click()
  await (await take('FetchServerMessage')).fail('message not found on server')
  assert.deepEqual(await shown(), [1, 2, 3])
  assert.match(await status(), count(8))
  assert.deepEqual(errors, [])
  await page.close()
})

test('server search: a result that was archived stays away, also from a late answer, until it is undone', { skip, timeout: 90000 }, async () => {
  const { page, errors, refresh, box, shown, status, settle, take, found, waiting } = await open({ gmail: true })
  await box.fill('hei')
  await (await take('IMAPSearchFolder')).answer(await found([1, 2, 3], 7))
  await refresh()
  const late = await take('IMAPSearchFolder')
  await page.evaluate(() => { window.emit('messages:moved', { messageIds: ['m2'] }); window.undo.publishUndoOperationCreated('op-2', ['m2'], 'archive') })
  await settle()
  assert.deepEqual(await shown(), [1, 3])
  assert.match(await status(), count(6), 'and no longer says that it is searching')
  await late.answer(await found([1, 2, 3], 7))
  assert.deepEqual(await shown(), [1, 3], 'an answer from before the action')
  await refresh()
  await (await take('IMAPSearchFolder')).answer(await found([1, 2, 3], 7))
  assert.deepEqual(await shown(), [1, 3], 'the server can lag behind')
  assert.match(await status(), count(6))
  await page.evaluate(() => window.undo.publishUndoOperationCompleted('op-2'))
  await settle()
  assert.deepEqual(await shown(), [1, 2, 3])
  assert.match(await status(), count(7))
  assert.deepEqual(await waiting(), [], 'undo asks nothing')
  assert.deepEqual(errors, [])
  await page.close()
})

test('the two searches keep their own results; switching stops the other one', { skip, timeout: 90000 }, async () => {
  const { page, errors, refresh, box, shown, take, found } = await open({ gmail: true })
  const local = numbers => page.evaluate(numbers => numbers.map(n => window.row(n)), numbers)
  await box.fill('hei')
  await (await take('IMAPSearchFolder')).answer(await found([1, 2], 2))
  await refresh()
  const abandoned = await take('IMAPSearchFolder')
  await page.getByRole('button', { name: text('searchUI.searchLocalInstead') }).click()
  const search = await take('SearchConversations'), counted = await take('GetSearchCount')
  assert.deepEqual(search.args, ['demo', 'inbox', 'hei', 0, 50, ''])
  await abandoned.answer(await found([8, 9], 2))
  await counted.answer(2); await search.answer(await local([5, 4]))
  assert.deepEqual(await shown(), [4, 5], 'newest first')
  // Back on the server: it is asked again, and nothing of the local search shows meanwhile.
  await page.getByRole('button', { name: text('searchUI.searchServerToo') }).click()
  const again = await take('IMAPSearchFolder')
  assert.deepEqual(await shown(), [])
  // A filter exists only on this computer.
  await page.evaluate(() => window.list.setQuickFilter('unread'))
  const filtered = await take('SearchConversations')
  assert.deepEqual(filtered.args, ['demo', 'inbox', 'hei', 0, 50, 'unread'])
  await again.answer(await found([1], 1))
  await (await take('GetSearchCount')).answer(1); await filtered.answer(await local([6]))
  assert.deepEqual(await shown(), [6])
  assert.deepEqual(errors, [])
  await page.close()
})

test('local search: pages, a removed result and its undo, and answers that come too late', { skip, timeout: 90000 }, async () => {
  const { page, errors, refresh, box, rows, shown, status, settle, take } = await open({ gmail: false })
  const local = numbers => page.evaluate(numbers => numbers.map(n => window.row(n)), numbers)
  const range = (from, to) => Array.from({ length: to - from + 1 }, (_, i) => from + i)
  await box.fill('he')
  const early = await take('SearchConversations'); await (await take('GetSearchCount')).answer(1)
  await box.fill('hei')
  const search = await take('SearchConversations'); await (await take('GetSearchCount')).answer(53)
  await early.answer(await local([77]))
  assert.deepEqual(await shown(), [])
  await search.answer(await local(range(1, 50)))
  assert.deepEqual(await shown(), range(1, 50))
  assert.match(await status(), count(53))

  await page.evaluate(() => { window.emit('messages:deleted', ['m2']); window.undo.publishUndoOperationCreated('op-2', ['m2'], 'trash') })
  await settle()
  assert.equal(await rows.count(), 49)
  assert.match(await status(), count(52))

  await page.getByRole('button', { name: text('messageList.loadMore').split('{')[0].trim() }).last().click()
  const more = await take('SearchConversations')
  assert.deepEqual(more.args, ['demo', 'inbox', 'hei', 50, 50, ''])
  await more.answer(await local([50, 51, 52, 53]))
  assert.deepEqual(await shown(), [1, ...range(3, 53)], 'a row that is there already is not listed twice')
  await page.evaluate(() => window.undo.publishUndoOperationCompleted('op-2'))
  await settle()
  assert.deepEqual(await shown(), range(1, 53))
  assert.match(await status(), count(53))

  // Closing goes back to the folder, and an answer that comes then is dropped.
  await refresh()
  const last = await take('SearchConversations')
  await page.getByRole('button', { name: text('searchUI.closeSearch') }).click()
  await last.answer(await local([1])); await settle()
  assert.deepEqual(await shown(), [90, 91])
  assert.deepEqual(errors, [])
  await page.close()
})

test('undo while the server is asked again brings the result back at once', { skip, timeout: 90000 }, async () => {
  const { page, errors, refresh, box, shown, settle, take, found } = await open({ gmail: true })
  await box.fill('hei')
  await (await take('IMAPSearchFolder')).answer(await found([1, 2], 2))
  await page.evaluate(() => { window.emit('messages:moved', { messageIds: ['m2'] }); window.undo.publishUndoOperationCreated('op-2', ['m2'], 'archive') })
  await refresh()
  const late = await take('IMAPSearchFolder')
  await page.evaluate(() => window.undo.publishUndoOperationCompleted('op-2'))
  await settle()
  assert.deepEqual(await shown(), [1, 2])
  await late.answer(await found([1], 1))
  assert.deepEqual(await shown(), [1, 2], 'an answer from before the undo')
  assert.deepEqual(errors, [])
  await page.close()
})

for (const gmail of [true, false]) test(`a search left running in ${gmail ? 'a Gmail' : 'another'} folder does not keep the next folder's search waiting`, { skip, timeout: 90000 }, async () => {
  const { page, errors, box, shown, take, found, settle } = await open({ gmail })
  const local = numbers => page.evaluate(numbers => numbers.map(n => window.row(n)), numbers)
  await box.fill('hei')
  const left = await take(gmail ? 'IMAPSearchFolder' : 'SearchConversations')
  await page.evaluate(() => window.list.$set({ accountId: 'other', folderId: 'inbox-2', folderName: 'Toinen' }))
  await settle()
  await page.evaluate(() => window.list.toggleSearchFocus())
  await box.fill('moi')
  if (gmail) { await (await take('SearchConversations')).answer(await local([1])); await (await take('GetSearchCount')).answer(1) }
  else await (await take('IMAPSearchFolder')).answer(await found([1], 1))
  assert.deepEqual(await shown(), [1])
  await left.answer(gmail ? await found([2], 1) : await local([2]))
  assert.deepEqual(await shown(), [1])
  assert.deepEqual(errors, [])
  await page.close()
})

test('a filter chosen while the server is searching shows the local results at once', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, shown, take, found } = await open({ gmail: true })
  await box.fill('hei')
  const slow = await take('IMAPSearchFolder')
  await page.evaluate(() => window.list.setQuickFilter('unread'))
  const filtered = await take('SearchConversations')
  await (await take('GetSearchCount')).answer(1); await filtered.answer(await page.evaluate(() => [window.row(6)]))
  assert.deepEqual(await shown(), [6])
  await slow.answer(await found([1], 1))
  assert.deepEqual(await shown(), [6])
  assert.deepEqual(errors, [])
  await page.close()
})

test('mail moved elsewhere does not drop a server search that is under way, and is not among its results', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, shown, status, settle, take, found } = await open({ gmail: true })
  await box.fill('hei')
  const search = await take('IMAPSearchFolder')
  await page.evaluate(() => window.emit('messages:moved', { messageIds: ['m2', 'unrelated'] }))
  await settle()
  assert.equal(await status(), text('searchUI.searching'))
  await search.answer(await found([1, 2, 3], 3))
  assert.deepEqual(await shown(), [1, 3])
  assert.match(await status(), count(2))
  assert.deepEqual(errors, [])
  await page.close()
})

test('emptying the search box while the server is searching ends the search', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, status, settle, take, found } = await open({ gmail: true })
  await box.fill('hei')
  const search = await take('IMAPSearchFolder')
  await box.fill('')
  await settle()
  assert.equal((await status()).trim(), '')
  await search.answer(await found([1], 1))
  assert.equal((await status()).trim(), '')
  assert.deepEqual(errors, [])
  await page.close()
})

test('all mail: emptying the search box leaves nothing to load', { skip, timeout: 90000 }, async () => {
  const { page, errors, box, shown, settle, take } = await open({ gmail: false })
  await page.evaluate(() => window.list.startAllMailSearch('hei'))
  await (await take('SearchMail')).answer({ conversations: await page.evaluate(() => [window.row(1), window.row(2)]), cursor: 'page-2', issues: [] })
  assert.deepEqual(await shown(), [1, 2])
  const more = page.getByRole('button', { name: text('messageList.loadMore').split('{')[0].trim() })
  assert.equal(await more.count(), 1)
  await box.fill('')
  await settle()
  assert.deepEqual([await shown(), await more.count()], [[], 0])

  // What a mail server said about a search goes away with it.
  for (const close of [() => box.fill(''), () => box.press('Escape')]) {
    await box.fill('hei')
    await (await take('SearchMail')).answer({ conversations: [], cursor: '', issues: [{ accountId: 'demo', accountName: 'Koti', message: 'hidas', warning: true }, { accountId: 'other', accountName: 'Muu', message: 'poissa' }] })
    const said = page.getByRole('status').filter({ hasText: /Koti: hidas|Muu: poissa/ })
    assert.equal(await said.count(), 2)
    await close()
    await settle()
    assert.equal(await said.count(), 0)
  }
  assert.deepEqual(errors, [])
  await page.close()
})
