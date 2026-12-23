import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'

// SELKEA-001: Selkeä's semantic colour tokens are the contract. Every theme
// family sets values for them; shadcn names survive only as aliases in one
// file (owner 2026-12-13, Selkeä Decisions).
const themesDir = new URL('../src/themes/', import.meta.url).pathname
const selkea = await readFile(join(themesDir, 'selkea-tokens-vars.css'), 'utf8')
const aliases = await readFile(join(themesDir, '_aliases.css'), 'utf8')
const families = []
for (const name of (await readdir(themesDir)).sort()) {
  if (name.startsWith('_') || name === 'selkea-tokens-vars.css' || !name.endsWith('.css')) continue
  families.push([name, await readFile(join(themesDir, name), 'utf8')])
}
const declared = text => new Set([...text.matchAll(/(--[a-z0-9-]+)\s*:/g)].map(m => m[1]))
const semantic = declared(selkea)
const shadcn = ['--background', '--foreground', '--card', '--card-foreground', '--popover', '--popover-foreground', '--primary', '--primary-foreground', '--secondary', '--secondary-foreground', '--muted', '--muted-foreground', '--accent-foreground', '--destructive', '--destructive-foreground', '--input', '--ring']

test('the Selkeä copy holds only custom properties', () => {
  assert.doesNotMatch(selkea, /^\s*\.[a-z]/m, 'type classes would override Tailwind utilities')
  for (const name of ['--surface-app', '--surface-panel', '--surface-raised', '--text', '--text-secondary', '--accent', '--focus-ring', '--danger', '--text-on-danger', '--border']) {
    assert.ok(semantic.has(name), name)
  }
})

test('aliases only point at Selkeä tokens and hold no values', () => {
  const body = aliases.replace(/\/\*[\s\S]*?\*\//g, '')
  const decls = [...body.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)]
  assert.ok(decls.length >= 10)
  for (const [, name, value] of decls) {
    const ref = value.trim().match(/^var\((--[a-z0-9-]+)\)$/)
    assert.ok(ref, `${name} must be var(--token), got ${value}`)
    assert.ok(semantic.has(ref[1]) || ref[1].startsWith('--app-'), `${name} points at unknown ${ref[1]}`)
  }
})

test('theme families set Selkeä names, not shadcn names', () => {
  for (const [name, text] of families) {
    for (const old of shadcn) assert.doesNotMatch(text, new RegExp(`${old}\\s*:`), `${name} sets ${old}`)
  }
})

test('no code wraps a colour token in hsl()', async () => {
  const offenders = []
  async function* walk(dir) {
    for (const e of await readdir(dir, { withFileTypes: true })) {
      const p = join(dir, e.name)
      if (e.isDirectory()) yield* walk(p)
      else if (/\.(svelte|ts|css)$/.test(e.name)) yield p
    }
  }
  for await (const path of walk(new URL('../src', import.meta.url).pathname)) {
    const text = await readFile(path, 'utf8')
    for (const m of text.matchAll(/hsl\(var\((--[a-z0-9-]+)/g)) {
      if (!m[1].startsWith('--avatar')) offenders.push(`${path.split('/src/')[1]}: ${m[1]}`)
    }
  }
  assert.deepEqual(offenders, [])
})

// WCAG contrast of the pairs every theme must keep readable.
function parseColor(value) {
  value = value.trim()
  let m = value.match(/^#([0-9a-f]{6})$/i)
  if (m) return [0, 2, 4].map(i => parseInt(m[1].slice(i, i + 2), 16) / 255)
  m = value.match(/^hsl\(\s*([\d.]+)\s+([\d.]+)%\s+([\d.]+)%\s*\)$/)
  if (m) {
    const [h, s, l] = [Number(m[1]), Number(m[2]) / 100, Number(m[3]) / 100]
    const k = n => (n + h / 30) % 12
    const a = s * Math.min(l, 1 - l)
    return [0, 8, 4].map(n => l - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1)))
  }
  return null
}
const luminance = rgb => rgb.map(c => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)).reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0)
const contrast = (a, b) => { const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05) }

const pairs = [['--text', '--surface-app'], ['--text', '--surface-panel'], ['--text', '--surface-raised'], ['--text-secondary', '--surface-app'], ['--text-secondary', '--surface-panel'], ['--text-on-accent-fill', '--accent']]
// Pairs that already failed before Selkeä (2026-12-13), with their ratio:
// they may not get worse; fix them and remove the entry.
const known = JSON.parse(await readFile(new URL('./fixtures/selkeaContrastKnown.json', import.meta.url), 'utf8'))

test('every theme keeps text readable (WCAG AA 4.5:1)', () => {
  const failures = []
  for (const [file, text] of families) {
    for (const [, selector, body] of text.matchAll(/(\[data-theme="[^"]+"\][^{]*)\{([^}]*)\}/g)) {
      const theme = selector.match(/data-theme="([^"]+)"/)[1]
      const values = Object.fromEntries([...body.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)].map(m => [m[1], m[2]]))
      for (const [fg, bg] of pairs) {
        const a = parseColor(values[fg] ?? ''), b = parseColor(values[bg] ?? '')
        if (!a || !b) continue
        const ratio = Math.round(contrast(a, b) * 100) / 100
        const key = `${theme} ${fg} on ${bg}`
        if (ratio < 4.5 && !(known[key] && ratio >= known[key])) failures.push(`${file} ${key}: ${ratio}`)
      }
    }
  }
  assert.deepEqual(failures, [])
})
