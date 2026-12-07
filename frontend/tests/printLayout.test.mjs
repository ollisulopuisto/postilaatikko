// Owner 2026-12-07: printing is often proof (print to PDF), so content is
// never shortened; only the layout gets compact: subject once, two header
// lines per message instead of a five-row table.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const load = async path => {
  const out = await build({ entryPoints: [new URL(path, import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
  return import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)
}
const { buildPrintDocument } = await load('../src/lib/components/viewer/printLayout.ts')
const { blockRemoteImages } = await load('../src/lib/utils/remoteImages.ts')
const labels = { to: 'Vastaanottaja', cc: 'Kopio', bcc: 'Piilokopio', attachment: 'Liite' }
const linda = { name: 'Linda Turtola', email: 'linda.turtola@fdca.fi' }
const olli = { name: 'Olli Sulopuisto', email: 'olli@peliteoria.fi' }
const quoted = '<p>Moro!</p><blockquote>Linda kirjoitti:<br>Oliko, millaista siis tarkoitit?</blockquote>'
const doc = buildPrintDocument({
  subject: 'Batch', span: '2 viestiä · 7.12.2026', allowRemoteImages: false, labels,
  messages: [
    { from: linda, to: [olli], cc: [], bcc: [], date: 'ma 7.12.2026 klo 12.38', bodyHtml: '<p>Oliko, millaista siis tarkoitit?</p>', attachments: [{ filename: 'yritysjasenet.xlsx', size: 11980 }] },
    { from: olli, to: [linda], cc: [{ email: 'cc@example.org' }], bcc: [], date: 'ma 7.12.2026 klo 13.19', bodyHtml: quoted, attachments: [] },
  ],
})

test('the subject prints once, with the span', () => {
  assert.equal(doc.match(/<h1 class="subject">Batch<\/h1>/g).length, 1)
  assert.equal(doc.match(/<body>[\s\S]*>Batch</g)?.length, 1, 'printed once in the body')
  assert.match(doc, /2 viestiä · 7\.12\.2026/)
})

test('each message: sender with address and date on one line, recipients on the next', () => {
  assert.match(doc, /<b>Linda Turtola<\/b> <span class="addr">&lt;linda\.turtola@fdca\.fi&gt;<\/span><\/span><span class="when">ma 7\.12\.2026 klo 12\.38<\/span>/)
  assert.match(doc, /<i>Vastaanottaja<\/i> Linda Turtola &lt;linda\.turtola@fdca\.fi&gt; · <i>Kopio<\/i> cc@example\.org/)
  assert.doesNotMatch(doc, /Piilokopio/, 'empty Bcc is left out')
  assert.doesNotMatch(doc, /<table/, 'no header table')
})

test('content prints in full: quotes stay, attachments are listed', () => {
  assert.ok(doc.includes(quoted), 'body unchanged, quote included')
  assert.match(doc, /Liite: yritysjasenet\.xlsx \(11[,.]7 kt\)/)
})

test('the print view runs no scripts and loads nothing remote unless images are allowed', () => {
  assert.match(doc, /<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">/)
  const open = buildPrintDocument({ subject: 's', span: '', allowRemoteImages: true, labels, messages: [] })
  assert.match(open, /img-src data: https: http:;/)
})

test('names and addresses are escaped', () => {
  const evil = buildPrintDocument({ subject: '<script>x</script>', span: '', allowRemoteImages: false, labels,
    messages: [{ from: { name: '<b>x</b>', email: 'a@b' }, to: [], cc: [], bcc: [], date: 'd', bodyHtml: '', attachments: [{ filename: '<img>', size: 1 }] }] })
  assert.doesNotMatch(evil, /<script>|<b>x<\/b>|Liite: <img>/)
})

test('remote images are blocked with a placeholder; data images stay', () => {
  const out = blockRemoteImages('<img src="https://t.example/p.gif"><img src="data:image/png;base64,AA"><div style="background:url(https://t.example/b.png)"></div>')
  assert.doesNotMatch(out, /src="https:/)
  assert.match(out, /data:image\/png;base64,AA/)
  assert.doesNotMatch(out, /url\(https:/)
})

test('the viewer prints the whole thread from the toolbar and one message from its header', async () => {
  const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')
  assert.match(viewer, /async function handlePrint\(\)[\s\S]{0,200}printMessages\(visibleMessages\)/)
  assert.match(viewer, /onclick=\{\(e\) => \{ e\.stopPropagation\(\); void printMessages\(\[msg\]\) \}\}/)
  assert.match(viewer, /buildPrintDocument\(/)
})
