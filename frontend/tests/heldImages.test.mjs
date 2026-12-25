// Sending puts the real picture addresses back in the quoted mail.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { build } from 'esbuild'

const path = file => new URL(`../src/lib/${file}`, import.meta.url).pathname
const out = await build({ entryPoints: [path('components/composer/heldImages.ts')], bundle: true, format: 'esm', write: false, platform: 'neutral', alias: { $lib: path('').replace(/\/$/, '') } })
const { releaseImages } = await import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)

for (const [why, html, sent] of [
  ['an ordinary picture', '<p><img src="data:x" data-original-src="https://a.test/1.png" alt="x"></p>', '<p><img src="https://a.test/1.png" alt="x"></p>'],
  ['the address first', '<img data-original-src="https://a.test/1.png" src="data:x">', '<img src="https://a.test/1.png">'],
  ['a > in the description', '<img src="data:x" alt="a > b" data-original-src="https://a.test/1.png">', '<img src="https://a.test/1.png" alt="a > b">'],
  ['an address with $&', '<img src="data:x" data-original-src="https://a.test/?a=$&amp;b=1">', '<img src="https://a.test/?a=$&amp;b=1">'],
  ['two pictures', '<img src="data:x" data-original-src="https://a.test/1"><img src="data:x" data-original-src="https://a.test/2">', '<img src="https://a.test/1"><img src="https://a.test/2">'],
  ['a picture in the mail itself', '<img src="cid:1">', '<img src="cid:1">'],
]) test(`sending restores ${why}`, () => assert.equal(releaseImages(html), sent))
