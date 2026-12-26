// When the pictures of a quoted mail may load: only if the user has said so.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { QuotedPictures } = await load('components/composer/quotedPictures.svelte.ts')
const settings = await load('stores/settings.svelte.ts')
const allowed = await load('stores/imageAllowlist.svelte.ts')

const settle = () => new Promise(resolve => setTimeout(resolve, 5))
function mail(over = {}, html = '<img data-original-src="https://t.example.test/1.png" src="data:x">') {
  const image = { 'data-original-src': 'https://t.example.test/1.png', src: 'data:x' }
  const img = { getAttribute: name => image[name] ?? null, setAttribute: (name, value) => { image[name] = value }, removeAttribute: name => { delete image[name] } }
  const body = { html, editor: { view: { dom: { querySelectorAll: () => 'data-original-src' in image ? [img] : [] } } } }
  const pictures = new QuotedPictures(body, { isSavedDraft: () => true, shownInReader: () => false, signatures: () => [], ...over })
  return { pictures, image }
}

test('pictures wait, and load when asked', async () => {
  const { pictures, image } = mail()
  pictures.offer('anna@example.test')
  await settle()
  assert.equal(pictures.waiting, true); assert.equal(image.src, 'data:x')
  pictures.load()
  assert.equal(pictures.waiting, false)
  assert.deepEqual(image, { src: 'https://t.example.test/1.png' })
})

test('once the user has asked, undo and redo do not hold them again', async () => {
  const { pictures, image } = mail()
  pictures.load()
  image['data-original-src'] = 'https://t.example.test/2.png'
  assert.equal(pictures.hold('<img src="https://t.example.test/2.png">'), '<img src="https://t.example.test/2.png">')
  pictures.offer()
  await settle()
  assert.equal(image.src, 'https://t.example.test/2.png'); assert.equal(pictures.waiting, false)
})

test('they load at once when they were shown in the reader, always load, or the sender is trusted', async t => {
  const shown = mail({ shownInReader: () => true })
  shown.pictures.offer(); await settle()
  assert.equal(shown.pictures.waiting, false)
  assert.equal(shown.pictures.hold('<img src="https://t.example.test/2.png">'), '<img src="https://t.example.test/2.png">')

  settings.setAlwaysLoadImages(true)
  t.after(() => settings.setAlwaysLoadImages(false))
  const always = mail()
  always.pictures.offer(); await settle()
  assert.equal(always.pictures.waiting, false)
  settings.setAlwaysLoadImages(false)

  globalThis.window = { go: { app: { App: { GetImageAllowlist: async () => [{ type: 'sender', value: 'anna@example.test' }] } } } }
  t.after(() => { delete globalThis.window })
  await allowed.loadImageAllowlist()
  const trusted = mail(), other = mail()
  trusted.pictures.offer('anna@example.test'); other.pictures.offer('bea@example.test'); await settle()
  assert.equal(trusted.pictures.waiting, false); assert.equal(other.pictures.waiting, true)
})

test('a new answer is held by the backend already: its text is not touched', () => {
  const { pictures } = mail({ isSavedDraft: () => false })
  assert.equal(pictures.hold('<img src="https://t.example.test/2.png">'), '<img src="https://t.example.test/2.png">')
})

test('text without held pictures offers nothing', () => {
  const { pictures } = mail({}, '<p>Hi</p>')
  pictures.offer()
  assert.equal(pictures.waiting, false)
})
