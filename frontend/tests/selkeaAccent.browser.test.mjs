// Selkeä's contrast check over the eight Mac accent colours (CHECKS.md, 1), and
// the text on filled controls in every theme family.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
const browserModule = process.env.POSTI_PLAYWRIGHT_PATH
const dir = new URL('../src/themes/', import.meta.url)
const css = name => readFile(new URL(name, dir), 'utf8')
const macAccents = { light: ['#007aff', '#a550a7', '#f74f9e', '#ff5257', '#f7821b', '#ffc600', '#62ba46', '#8c8c8c'], dark: ['#007aff', '#a550a7', '#f74f9e', '#ff5257', '#f7821b', '#ffc600', '#62ba46', '#8c8c8c'] }

test('accent colours stay readable', { skip: !browserModule, timeout: 60000 }, async () => {
  const { chromium } = await import(browserModule)
  const browser = await chromium.launch({ executablePath: process.env.POSTI_CHROMIUM_BUNDLED ? undefined : '/usr/bin/google-chrome', args: ['--no-sandbox'] })
  try {
    const page = await browser.newPage()
    const measure = async (sheet, theme, pairs) => {
      await page.setContent(`<html data-theme="${theme}"><head><style>${sheet}</style></head><body><i id="a"></i><i id="b"></i></body></html>`)
      return page.evaluate(pairs => {
        const canvas = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
        const rgb = token => {
          const node = document.querySelector('#a'); node.style.color = `var(${token})`
          canvas.clearRect(0, 0, 1, 1); canvas.fillStyle = '#123456'; canvas.fillStyle = getComputedStyle(node).color; canvas.fillRect(0, 0, 1, 1)
          return [...canvas.getImageData(0, 0, 1, 1).data].slice(0, 3)
        }
        const luminance = c => c.map(v => v / 255).map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0)
        return pairs.map(([fg, bg]) => { const [x, y] = [luminance(rgb(fg)), luminance(rgb(bg))].sort((p, q) => q - p); return { fg, bg, text: rgb(fg).join(), ratio: Math.round((x + 0.05) / (y + 0.05) * 100) / 100 } })
      }, pairs)
    }
    const problems = []
    const tokens = await css('selkea-tokens-vars.css'), accent = await css('_system-accent.css'), fill = await css('_accent-fill.css')
    for (const [theme, colours] of Object.entries(macAccents)) for (const colour of colours) {
      // The engine's own AccentColor is whatever this machine uses: put the colour in its place.
      const sheet = tokens + accent.replaceAll('(color: AccentColor)', '(color: red)').replace(/AccentColor(?!Text)/g, colour).replaceAll('AccentColorText', 'white') + fill
      const surfaces = ['--surface-app', '--surface-panel', '--surface-raised']
      for (const [need, pairs] of [[4.5, [['--text-on-accent-fill', '--accent-fill'], ...surfaces.map(s => ['--accent-text', s])]], [3, surfaces.flatMap(s => [['--accent', s], ['--focus-ring', s]])]]) {
        for (const r of await measure(sheet, theme, pairs)) if (r.ratio < need) problems.push(`${theme} ${colour} ${r.fg} on ${r.bg}: ${r.ratio} < ${need}`)
      }
      const [text] = await measure(sheet, theme, [['--text-on-accent-fill', '--accent-fill']])
      if (!['0,0,0', '255,255,255'].includes(text.text)) problems.push(`${theme} ${colour}: text on the fill is ${text.text}, not black or white`)
    }
    const fills = new Set()
    for (const file of (await readdir(dir)).filter(name => !name.startsWith('_') && name.endsWith('.css') && !name.startsWith('selkea'))) {
      const family = await css(file)
      for (const [, theme] of family.matchAll(/\[data-theme="([^"]+)"\]/g)) {
        if (theme === 'light' || theme === 'dark') continue
        for (const r of await measure(tokens + family.replaceAll('@layer base', '@media all') + fill, theme, [['--text-on-accent-fill', '--accent-fill']])) {
          if (r.ratio < 4.5) problems.push(`${theme}: text on the fill ${r.ratio}`)
          fills.add(await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--accent')))
        }
      }
    }
    assert.ok(fills.size > 8, 'each family is measured with its own accent')
    assert.deepEqual([...new Set(problems)], [])
  } finally { await browser.close() }
})
