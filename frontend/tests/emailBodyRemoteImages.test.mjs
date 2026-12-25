// Remote content in a mail tells its sender that the mail was read, so nothing
// remote may load before the user allows it. This tests the app's own code.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const load = async (path) => {
  const source = await readFile(new URL(path, import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { blockRemoteImages, hasRemoteImages, placeholdCidImages, BLOCKED_IMAGE_PLACEHOLDER } = await load('../src/lib/utils/remoteImages.ts')

const remote = {
  'an image': '<img src="https://t.example/p.gif" alt="x" />',
  'an image over http': '<img src="http://t.example/p.gif">',
  'single quotes and other attributes first': '<img class="b" src=\'https://t.example/p.webp\' width="100">',
  'capital letters': '<img SRC="HTTPS://T.EXAMPLE/P.JPG">',
  'a CSS background': '<div style="background-image: url(https://t.example/p.png);">Text</div>',
  'a quoted CSS background': '<div style="background-image: url(\'https://t.example/p.png\');">Text</div>',
  'a CSS background with a named entity': '<div style="background-image: url(&quot;https://t.example/p.png&quot;);">Text</div>',
  'a CSS background with a numbered entity': '<div style="background-image: url(&#39;https://t.example/p.png&#39;);">Text</div>',
  'a background attribute': '<table background=\'http://t.example/p.png\'><tr><td>Text</td></tr></table>',
}
for (const [what, html] of Object.entries(remote)) {
  test(`${what} is found and blocked`, () => {
    assert.equal(hasRemoteImages(html), true)
    const blocked = blockRemoteImages(html)
    assert.equal(hasRemoteImages(blocked), false)
    // The address may stay only encoded, for loading the image later.
    assert.doesNotMatch(blocked, /https?:\/\/t\.example/i)
    if (html.includes('Text')) assert.match(blocked, />Text</, 'the text stays')
  })
}

test('every remote image in a mail is blocked, and again on the next mail', () => {
  const html = remote['an image'] + remote['a CSS background'] + remote['an image over http'] + remote['a background attribute']
  for (let i = 0; i < 3; i++) assert.doesNotMatch(blockRemoteImages(html), /https?:\/\/t\.example/i)
})

test('a blocked image shows the placeholder and remembers its address', () => {
  const blocked = blockRemoteImages('<img src="https://t.example/p.gif?a=1&amp;b=2" alt="x">')
  assert.ok(blocked.includes(`src="${BLOCKED_IMAGE_PLACEHOLDER}"`))
  assert.equal(decodeURIComponent(blocked.match(/data-blocked-src="([^"]+)"/)[1]), 'https://t.example/p.gif?a=1&amp;b=2')
})

for (const [what, html] of Object.entries({
  'nothing': '',
  'plain text': '<p>Hello world</p>',
  'an address in the text': '<p>See https://t.example/p.gif</p>',
  'a link': '<a href="https://t.example/">Link</a>',
  'an attached image': '<img src="cid:logo@123" alt="Logo">',
  'an image inside the mail': '<img src="data:image/png;base64,AA">',
  'a CSS gradient': '<div style="background: linear-gradient(red, blue)">Text</div>',
})) {
  test(`${what} is not remote and is left as it is`, () => {
    assert.equal(hasRemoteImages(html), false)
    assert.equal(blockRemoteImages(html), html)
  })
}

test('an attached image gets the loading placeholder and keeps its id', () => {
  for (let i = 0; i < 2; i++) {
    assert.equal(placeholdCidImages('<p>Photo</p><img src="cid:img_1" alt="a"><img src=\'cid:img_2\'>', 'PLACE'),
      '<p>Photo</p><img src="PLACE" data-cid="img_1" alt="a"><img src="PLACE" data-cid="img_2">')
  }
  assert.equal(placeholdCidImages('<img src="https://t.example/p.gif">', 'PLACE'), '<img src="https://t.example/p.gif">')
})

test('the reader uses this code', async () => {
  const reader = await readFile(new URL('../src/lib/components/viewer/EmailBody.svelte', import.meta.url), 'utf8')
  assert.match(reader, /blockRemoteImages\(processed\)/)
  assert.match(reader, /placeholdCidImages\(html, loadingPlaceholder\)/)
  assert.match(reader, /mailHasRemoteImages\(bodyHtml\)/)
})

test("the mail's own data attribute is not taken for the picture's address", () => {
  const blocked = blockRemoteImages('<img src="https://t.example/p.gif" data-original-src="https://a.example/p.gif">')
  assert.doesNotMatch(blocked, /\ssrc="https:/)
})
