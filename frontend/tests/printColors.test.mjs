// Owner 2026-12-07: printing leaves backgrounds out, but the colours must stay
// sensible. A Howspace mail's button had white text on blue; without the blue
// it printed as pale grey on white paper. Text too faint on white is darkened;
// every other colour stays as the sender set it.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const out = await build({ entryPoints: [new URL('../src/lib/components/viewer/printColors.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { contrastOnWhite, darkenFaintText, PRINT_INK } = await import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)

test('contrast on white paper', () => {
  assert.equal(contrastOnWhite('rgb(255, 255, 255)'), 1)
  assert.ok(contrastOnWhite('rgb(0, 0, 0)') > 20)
  assert.ok(contrastOnWhite('rgba(0, 0, 0, 0.2)') < 3, 'faint black is faint')
  assert.equal(contrastOnWhite('oklch(0.5 0.1 200)'), null, 'unknown syntax is left alone')
})

// A minimal stand-in for the DOM: elements with text and computed colours.
function el(color, text, children = []) {
  const node = { color, set: null, children, childNodes: [...(text ? [{ nodeType: 3, textContent: text }] : []), ...children], style: { setProperty(name, value, priority) { node.set = [name, value, priority] } } }
  return node
}
const all = node => node.children.flatMap(child => [child, ...all(child)])
const win = { getComputedStyle: node => ({ color: node.set ? 'rgb(26, 26, 26)' : node.color }) }

test('white button text is darkened; readable colours and hidden text stay', () => {
  const button = el('rgb(255, 255, 255)', 'Kirjaudu AKH sopeutumisvalmennus työtilaan')
  const link = el('rgb(37, 99, 235)', 'linkki')
  const footer = el('rgb(85, 85, 85)', 'Huomaa, että tämä sähköposti…')
  const hidden = el('rgba(0, 0, 0, 0)', 'preheader')
  const wrapper = el('rgb(255, 255, 255)', '', [button])
  const body = el('rgb(17, 17, 17)', 'Hei', [wrapper, link, footer, hidden])
  body.querySelectorAll = () => all(body)
  assert.equal(darkenFaintText(body, win), 1)
  assert.deepEqual(button.set, ['color', PRINT_INK, 'important'])
  for (const kept of [link, footer, hidden, wrapper, body]) assert.equal(kept.set, null)
})

test('every print goes through the colour check', async () => {
  const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')
  const fn = viewer.slice(viewer.indexOf('async function printDocument'), viewer.indexOf('await PrintHTML('))
  assert.match(fn, /withReadablePrintColors\(/)
})
