// How long the owner waits: click to an open mail, E to the row gone, and how
// evenly the list scrolls. Same start and end points as Hyperbox publishes
// (docs/bench in daedlock/hyperbox): from the action to the first screen frame
// that shows its result. The production build with made-up mail; the helper's
// answers are delayed by --delay ms. Not covered: the Wails bridge, the real
// network and the Mac app's own window.
//
//   npm run build
//   POSTI_PLAYWRIGHT_PATH=.../playwright/index.mjs node bench/speed.mjs [--engine webkit|chromium] [--opens 30] [--trips 1,0,0] [--json file]
//
// --trips: how many helper trips in a row the app makes for the thread, for its
// text and for the split. 1,0,0 since 2026-12-24; 5,3,1 before it.
import { parseArgs } from 'node:util'
import { writeFile } from 'node:fs/promises'
import { preview } from 'vite'

const { values: arg } = parseArgs({ options: { engine: { type: 'string', default: 'webkit' }, opens: { type: 'string', default: '30' }, trips: { type: 'string', default: '1,0,0' }, json: { type: 'string' } } })
const playwright = await import(process.env.POSTI_PLAYWRIGHT_PATH)
const opens = Number(arg.opens)
const summary = (list) => {
  const v = [...list].sort((a, b) => a - b), q = p => +v[Math.min(v.length - 1, Math.floor(v.length * p))].toFixed(1)
  return { n: v.length, median: q(0.5), p95: q(0.95), max: q(1) }
}

function fixture() {
  // The mail's own frame: tell the app's page about the first frame with text.
  const painted = fn => requestAnimationFrame(() => { const c = new MessageChannel(); c.port1.onmessage = fn; c.port2.postMessage(0) })
  if (window !== window.top) {
    // `bench`: its text is laid out. `drawn`: its own first frame after that; WebKit
    // gives a mail's frame fewer of those, so this is the late end of the truth.
    const look = () => { const id = document.body?.textContent.match(/Merkki-(\d+)-/)?.[1]; if (!id) return requestAnimationFrame(look); void document.body.offsetHeight; parent.postMessage({ bench: id }, '*'); painted(() => parent.postMessage({ drawn: id }, '*')) }
    addEventListener('DOMContentLoaded', look)
    return
  }
  const wait = ms => new Promise(resolve => setTimeout(resolve, ms))
  window.delay = 3; window.trips ??= [1, 0, 0]; window.shown = {}; window.drawn = {}
  addEventListener('message', e => { if (e.data?.bench) painted(() => { window.shown[e.data.bench] ??= performance.now() }); if (e.data?.drawn) window.drawn[e.data.drawn] ??= performance.now() })
  window.runtime = new Proxy({}, { get: (_, key) => key === 'EventsOnMultiple' ? () => () => {} : () => Promise.resolve() })
  const people = ['Aino Esimerkki', 'Kauppa Oy', 'Uutiskirje', 'Matti Malli', 'Pankki']
  const make = n => ({ threadId: `t${n}`, accountId: 'demo', folderId: 'inbox', subject: `Aihe ${n}.`, snippet: 'Tämä on keksitty viesti nopeuden mittaamiseen.', latestDate: new Date(Date.UTC(2026, 11, 22, 12) - n * 600000).toISOString(), messageIds: [`m${n}`], messageCount: 1, unreadCount: 0, participants: [{ name: people[n % 5], email: `a${n % 5}@example.test` }] })
  const words = 'Hei, tässä on tavallisen pituinen viesti, jossa on muutama lause ja jokunen kappale luettavaksi. '
  // Every third mail is a newsletter: nested tables, 60 blocks, about 40 kB.
  const newsletter = n => `<table width="600" align="center" style="background:#fff"><tr><td><h1>Merkki-${n}- Uutiskirje</h1></td></tr>${Array.from({ length: 60 }, (_, i) => `<tr><td style="padding:12px;border-bottom:1px solid #ddd;font-family:Arial"><table width="100%"><tr><td width="80" bgcolor="#eeeeee">${i}</td><td><b>Otsikko ${i}</b><p style="color:#333;line-height:1.5">${words.repeat(4)}</p><a href="https://example.test/${i}">Lue lisää</a></td></tr></table></td></tr>`).join('')}</table>`
  const body = n => n % 3 === 0 ? { bodyHtml: newsletter(n) } : n % 3 === 1 ? { bodyHtml: `<div>Merkki-${n}- ${`<p>${words.repeat(3)}</p>`.repeat(4)}</div>` } : { bodyText: `Merkki-${n}- ${`${words.repeat(3)}\n\n`.repeat(4)}` }
  let rows = Array.from({ length: 10000 }, (_, i) => make(i + 1))
  const archive = async ids => { await wait(800); rows = rows.filter(row => !ids.includes(row.messageIds[0])); return { operationId: ids[0], atomic: true } }
  const page = async (offset, limit) => { await wait(window.delay); return rows.slice(offset, offset + limit) }
  const calls = {
    GetConversations: (_a, _f, offset, limit) => page(offset, limit), GetUnifiedFolderConversations: (_, offset, limit) => page(offset, limit),
    GetConversationCount: async () => rows.length, GetUnifiedFolderCount: async () => rows.length,
    GetConversation: async (...args) => { await wait(window.delay * window.trips[0]); const id = args.find(a => /^t\d+$/.test(a)), n = Number(id.slice(1)); return { threadId: id, id, subject: `Aihe ${n}.`, messages: [{ id: `m${n}`, accountId: 'demo', folderId: 'inbox', threadId: id, subject: `Aihe ${n}.`, fromName: people[n % 5], fromEmail: `a${n % 5}@example.test`, toList: '[]', ccList: '[]', date: '2026-12-20T11:09:00Z', isRead: true, ...(window.trips[1] ? { bodyFetched: false } : { bodyFetched: true, ...body(n) }) }] } },
    FetchMessageBodyForAccount: async (accountId, id) => { await wait(window.delay * window.trips[1]); return { id, accountId, bodyFetched: true, ...body(Number(id.slice(1))) } },
    // The reader asks this for every mail before it draws the text.
    GetReplyContent: async () => { await wait(window.delay * window.trips[2]); return [] },
    ResolveMailActionTarget: async target => (target?.messages || []).map(ref => ref.messageId),
    ArchiveWithUndo: archive, ArchiveFromFolderWithUndo: archive, ArchiveAndMarkReadWithUndo: archive, ArchiveAndMarkReadFromFolderWithUndo: archive,
  }
  const folder = { id: 'inbox', accountId: 'demo', name: 'Inbox', type: 'inbox', path: 'INBOX' }
  const data = { IsReady: true, GetThemeMode: 'dark', GetLanguage: 'fi', GetAccounts: [{ id: 'demo', name: 'Demo', email: 'demo@example.test', type: 'imap', enabled: true }],
    GetUIState: { selectedAccountId: 'unified', selectedFolderId: 'inbox', selectedFolderName: 'Inbox', selectedFolderType: 'inbox' }, GetFolderTree: [{ folder, children: [] }], GetFolders: [{ ...folder, children: [] }] }
  window.go = { app: { App: new Proxy({}, { get: (_, key) => async (...args) => key in calls ? calls[key](...args) : key in data ? data[key] : key.startsWith('Get') || key.startsWith('List') ? [] : null }) } }
  const rowOf = n => [...document.querySelectorAll('[data-mail-row-key]')].find(el => el.textContent.includes(`Aihe ${n}.`))
  const readerHas = n => document.querySelector('.conversation-viewer-content')?.textContent.includes(`Merkki-${n}-`)
  const until = (done, from) => new Promise((resolve, reject) => { const look = () => { if (done()) painted(() => resolve(performance.now() - from)); else if (performance.now() - from > 5000) reject(new Error('nothing shown in 5 s')); else requestAnimationFrame(look) }; look() })
  // Armed before the press; the clock starts at the press itself.
  window.arm = (type, n, goal) => { window.result = new Promise((resolve, reject) => addEventListener(type, () => {
    const from = performance.now()
    if (goal === 'gone') { const old = rowOf(n), look = () => old.className + old.getAttribute('style') + getComputedStyle(old).opacity + getComputedStyle(old).transform + old.getBoundingClientRect().height, was = look(); const first = until(() => !old.isConnected || look() !== was, from); const nextMail = until(() => readerHas(n + 1) || window.shown[n + 1], from); delete window.shown[n + 1]; until(() => !old.isConnected || old.getBoundingClientRect().height < 1 || getComputedStyle(old).opacity === '0' || getComputedStyle(old).visibility === 'hidden', from).then(async gone => resolve({ gone, first: await first, nextMail: await nextMail })).catch(reject); return }
    delete window.shown[n]; delete window.drawn[n]
    let last = from
    const height = () => { const f = document.querySelector('.conversation-viewer-content iframe'); return f ? f.offsetHeight : 0 }
    let was = height()
    const watch = () => { const now = height(); if (now !== was) { was = now; last = performance.now() } if (performance.now() - from < 600) requestAnimationFrame(watch) }
    watch()
    Promise.race([until(() => readerHas(n), from).catch(() => new Promise(() => {})), until(() => window.shown[n], from).then(() => window.shown[n] - from)]).then(async ms => { await wait(650 - (performance.now() - from)); resolve({ ms, settled: Math.max(ms, last - from), late: window.drawn[n] ? Math.max(ms, window.drawn[n] - from) : ms }) }, reject)
  }, { once: true, capture: true })) }
  window.frames60 = ms => new Promise(resolve => { const gaps = [], start = performance.now(); let was = start; const tick = () => { const now = performance.now(); gaps.push(now - was); was = now; if (now - start < ms) requestAnimationFrame(tick); else resolve(gaps.slice(1)) }; requestAnimationFrame(tick) })
}

const server = await preview({ preview: { host: '127.0.0.1', port: 5599, strictPort: true }, logLevel: 'error' })
const browser = await playwright[arg.engine].launch()
const out = { engine: `${arg.engine} ${browser.version()}`, date: new Date().toISOString() }
try {
  const page = await browser.newPage({ viewport: { width: 1600, height: 1000 } })
  const errors = []; page.on('pageerror', e => errors.push(e.message))
  await page.addInitScript(trips => { window.trips = trips }, arg.trips.split(',').map(Number))
  await page.addInitScript(fixture)
  await page.goto('http://127.0.0.1:5599/', { waitUntil: 'domcontentloaded' })
  const rows = page.locator('[data-mail-row-key]'); await rows.first().waitFor({ timeout: 15000 })
  await page.waitForTimeout(1500)
  const row = n => rows.filter({ hasText: `Aihe ${n}.` })
  let next = 1
  const open = async (point) => {
    const n = next++
    await row(n).scrollIntoViewIfNeeded(); const box = await row(n).boundingBox()
    await page.evaluate(n => window.arm('mousedown', n), n)
    await page.mouse.move(box.x + 180, box.y + box.height / 2)
    if (point) await page.waitForTimeout(point)
    await page.mouse.down(); await page.mouse.up()
    const got = await page.evaluate(() => window.result)
    return { ...got, kind: n % 3 === 0 ? 'newsletter' : n % 3 === 1 ? 'html' : 'text' }
  }
  for (let i = 0; i < 6; i++) await open(0) // warm up, as Hyperbox's bench does
  for (const [name, delay, point] of [['open, helper on this machine', 3, 0], ['open, helper 70 ms away', 70, 0], ['open, 70 ms away, pointed at for 0.25 s', 70, 250]]) {
    await page.evaluate(d => { window.delay = d }, delay)
    const got = []; for (let i = 0; i < opens; i++) got.push(await open(point))
    out[name] = { ...summary(got.map(g => g.ms)), settled: summary(got.map(g => g.settled)), late: summary(got.map(g => g.late)), byKind: Object.fromEntries(['text', 'html', 'newsletter'].map(k => [k, summary(got.filter(g => g.kind === k).map(g => g.ms)).median])) }
  }
  // With the rows loaded so far, then in a fresh list of 50.
  const archive = async (label, n) => {
    const gone = []
    await page.evaluate(d => { window.delay = d }, 3)
    for (let i = 0; i < 15; i++, n++) {
      await page.evaluate(n => window.arm('keydown', n, 'gone'), n)
      await page.keyboard.press('e'); gone.push(await page.evaluate(() => window.result)); await page.waitForTimeout(500)
    }
    for (const what of ['first', 'nextMail', 'gone']) out[`archive, ${label}, ${what}`] = summary(gone.map(g => g[what]))
  }
  await archive(`${await rows.count()} rows`, next - 1)
  const scrollList = async () => {
    await page.waitForTimeout(1500)
    const box = await rows.nth(5).boundingBox(); await page.mouse.move(box.x + 100, box.y + 20)
    const frames = page.evaluate(() => window.frames60(5000))
    for (let i = 0; i < 320; i++) { await page.mouse.wheel(0, i % 80 < 40 ? 60 : -60); await page.waitForTimeout(12) }
    const gaps = await frames
    out['scroll'] = { ...summary(gaps), missed: gaps.filter(g => g > 25).length, rowsLoaded: await rows.count() }
  }
  await scrollList()
  await page.reload({ waitUntil: 'domcontentloaded' }); await rows.first().waitFor(); await page.waitForTimeout(1500)
  next = 1; await open(0); await open(0)
  await archive(`${await rows.count()} rows`, 2)
  out.errors = errors
} finally { await browser.close(); await new Promise(r => server.httpServer.close(r)) }
console.log(JSON.stringify(out, null, 1))
if (arg.json) await writeFile(arg.json, JSON.stringify(out, null, 1) + '\n')
process.exit(0)
