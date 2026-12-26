// How files get into a mail, and the pictures inside its text.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { get } from 'svelte/store'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { FileIntake } = await load('components/composer/fileIntake.svelte.ts')
const { InlineImages, pictureFrom } = await load('components/composer/inlineImages.ts')
const { toasts } = await load('stores/toast.ts')
await (await load('i18n/index.ts')).initI18n('en')

const MB = 1024 * 1024
const PNG = 'data:image/png;base64,iVBORw0='
globalThis.FileReader ??= class {
  readAsDataURL(file) {
    if (file.unreadable) { queueMicrotask(() => this.onerror?.(new Error('unreadable'))); return }
    this.result = `data:${file.type || 'application/octet-stream'};base64,${file.content ?? 'YQ=='}`
    queueMicrotask(() => this.onload?.({ target: this }))
  }
}
const file = (name, type, size = 1, over = {}) => ({ name, type, size, ...over })

function mail(onDisk = {}, isFlatpak = false) {
  const attached = [], inserted = []
  const seen = { attached, inserted, changes: 0, images: new InlineImages() }
  seen.intake = new FileIntake({
    readFileAsAttachment: async path => { if (onDisk[path] === undefined) throw new Error('no access'); return onDisk[path] },
    isFlatpak: async () => isFlatpak,
  }, {
    body: { insertImage: (src, alt) => inserted.push([src, alt]) },
    attachments: { add: (...files) => attached.push(...files) },
    images: seen.images,
    changed: () => { seen.changes++ },
  })
  return seen
}
let heard = 0
const said = () => { const fresh = get(toasts).slice(heard); heard += fresh.length; return fresh.map(toast => toast.message).join() }
const picture = { filename: 'dot.png', contentType: 'image/png', size: 5, data: 'iVBORw0=' }
const pdf = { filename: 'plan.pdf', contentType: 'application/pdf', size: 3, data: 'YWJj' }

test('dropped files are attached together; one too large or unreadable does not stop the others', async t => {
  t.mock.method(console, 'error', () => {})
  const m = mail()
  await m.intake.attachDropped(file('a.txt', 'text/plain'), file('big.iso', '', 100 * MB + 1), file('bad', '', 1, { unreadable: true }), file('b', '', 100 * MB))
  assert.deepEqual(m.attached.map(f => [f.filename, f.contentType]), [['a.txt', 'text/plain'], ['b', 'application/octet-stream']])
  assert.equal(m.changes, 1)
  assert.match(said(), /too large \(max 100 MB\)/)
})

test('a path dropped on the text: a picture goes into it, another file is attached', async () => {
  const onDisk = { '/dot.png': picture, '/plan.pdf': pdf, '/none': null }
  const m = mail(onDisk)
  await m.intake.dropPathsOnText(['/dot.png', '/none', '/plan.pdf', '/dot.png'])
  assert.deepEqual(m.inserted, [[PNG, 'dot.png'], [PNG, 'dot.png']])
  assert.equal(m.images.list.length, 1); assert.deepEqual(m.attached, [pdf]); assert.equal(m.changes, 1)

  const outside = mail(onDisk)
  await outside.intake.drop({ files: [], getData: type => type === 'text/uri-list' ? 'file:///dot.png\r\nfile:///plan.pdf' : '' })
  assert.deepEqual(outside.inserted, []); assert.deepEqual(outside.attached, [picture, pdf])
})

test('too large pictures and files are refused with a reason', async () => {
  const m = mail({ '/huge.png': { ...picture, data: 'A'.repeat(14 * MB) }, '/big.iso': { ...pdf, size: 100 * MB + 1 } })
  await m.intake.dropPathsOnText(['/huge.png'])
  assert.match(said(), /10 MB/)
  await m.intake.insertPicture(file('huge.png', 'image/png', 10 * MB + 1))
  assert.match(said(), /10 MB/)
  await m.intake.dropPathsOnText(['/big.iso'])
  assert.match(said(), /100 MB/)
  assert.deepEqual([m.attached, m.inserted, m.images.list], [[], [], []])
})

test('a path that cannot be read is explained in Flatpak only', async () => {
  for (const isFlatpak of [true, false]) {
    const m = mail({ '/plan.pdf': pdf }, isFlatpak)
    await m.intake.dropPathsOnText(['/plan.pdf', '/secret', '/plan.pdf'])
    assert.equal(m.intake.refusedByFlatpak, isFlatpak); assert.equal(m.attached.length, 1)
  }
})

test('text dropped on the composer is not a file', async () => {
  const m = mail()
  await m.intake.drop({ files: [], getData: type => type === 'text/plain' ? 'just words' : '' })
  await m.intake.drop(null)
  assert.deepEqual([m.attached, m.changes], [[], 0])
})

test('a picture is one attachment however often it is used, with its own Content-ID', () => {
  const images = new InlineImages()
  images.open([{ cid: 'old', dataUrl: 'data:image/gif;base64,R0lG', contentType: 'image/gif', data: 'R0lG', filename: 'old.gif' }])
  const first = images.add(pictureFrom(PNG))
  assert.equal(images.add(pictureFrom(PNG), 'again.png'), first)
  assert.equal(first.filename, 'image2.png'); assert.match(first.cid, /^image2-\d+@aerion$/)
  assert.equal(images.toContentIds(`<img src="${PNG}"><img src="data:image/gif;base64,R0lG"><img src="${PNG}">`), `<img src="cid:${first.cid}"><img src="cid:old"><img src="cid:${first.cid}">`)
})

test('pictures the editor shows are taken in, but not those that wait or are elsewhere', () => {
  const images = new InlineImages()
  const img = (src, over = {}) => ({ getAttribute: () => src, hasAttribute: name => name in over, complete: false, ...over })
  const html = `<img src="${PNG}">`
  assert.equal(images.collect(html, [img(PNG), img('cid:x'), img('https://t.example.test/1.png'), img(PNG.replace('Rw0', 'Rw1'), { 'data-original-src': 'x' }), img('data:image/svg+xml,<svg/>'), img('webkit-fake-url://1')]), html)
  assert.deepEqual(images.list.map(i => i.filename), ['pasted-image1.png'])
})
