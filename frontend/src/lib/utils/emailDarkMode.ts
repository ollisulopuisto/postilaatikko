/** D1: sender dark CSS first, otherwise adapt painted colors, never pixels. */
export function adaptEmailDarkMode(doc: Document, surface = '#20242b'): 'authored' | 'adapted' {
  const css = Array.from(doc.querySelectorAll('style')).map(node => node.textContent || '').join('\n')
  if (/@media[^{}]*\(\s*prefers-color-scheme\s*:\s*dark\s*\)/i.test(css)) {
    // The app can be dark while the OS is light. Honor the app's selection
    // for sender media rules without changing any email image content.
    for (const sheet of Array.from(doc.styleSheets)) {
      for (const rule of Array.from(sheet.cssRules)) {
        if ('conditionText' in rule && 'media' in rule) {
          const media = rule as CSSMediaRule
          media.media.mediaText = media.conditionText
            .replace(/\(\s*prefers-color-scheme\s*:\s*dark\s*\)/gi, '(min-width: 0px)')
            .replace(/\(\s*prefers-color-scheme\s*:\s*light\s*\)/gi, 'not all')
        }
      }
    }
    // Sender dark CSS restyles text but often paints no surface, and the
    // webview keeps an unpainted srcdoc canvas white: light dark-mode text
    // on white. Paint the app's dark surface only when the sender painted
    // neither the document nor the body.
    const win = doc.defaultView
    if (win && doc.body) {
      const unpainted = (value: string) => value === 'transparent' || /^rgba\(\s*0\s*,\s*0\s*,\s*0\s*,\s*0(\s*|\.0+\s*)\)$/.test(value)
      if (unpainted(win.getComputedStyle(doc.documentElement).backgroundColor) && unpainted(win.getComputedStyle(doc.body).backgroundColor)) {
        doc.documentElement.style.setProperty('background-color', surface, 'important')
        doc.body.style.setProperty('background-color', surface, 'important')
      }
    }
    doc.documentElement.style.colorScheme = 'dark'
    return 'authored'
  }
  const win = doc.defaultView
  if (!win) return 'adapted'
  // What was light takes the bubble's colour. A variable, so it can follow when
  // the bubble takes the colour of the mail's main block (mainBlockColour).
  const page = `var(--reader-page, ${surface})`
  const lightness = (value: string): number | null => {
    const parts = value.match(/^rgba?\(\s*([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:\s*[,/]\s*([\d.]+))?\s*\)$/)
    if (!parts || (parts[4] !== undefined && Number(parts[4]) < 0.1)) return null
    return (0.2126 * Number(parts[1]) + 0.7152 * Number(parts[2]) + 0.0722 * Number(parts[3])) / 255
  }
  // Snapshot before writing: changing an ancestor must not change how a child
  // is classified. CSS background images, photos, SVGs and their subtrees stay
  // untouched. No global filter or image counter-filter is used.
  const rows = Array.from(doc.querySelectorAll<HTMLElement>('html, body, body *'))
    .filter(node => !node.closest('img, picture, video, svg, canvas, iframe, [data-no-invert]'))
    .map(node => {
      const style = win.getComputedStyle(node)
      return { node, background: lightness(style.backgroundColor), color: lightness(style.color), originalColor: style.color, image: style.backgroundImage }
    })
  const byNode = new Map<HTMLElement, { background: number | null; image: string }>()
  for (const row of rows) byNode.set(row.node, row)
  // Text over a CSS background image or gradient sits on pixels we leave alone,
  // so its dark color must stay too. The nearest painted ancestor layer decides.
  const overImage = (node: HTMLElement): boolean => {
    for (let a = node.parentElement; a; a = a.parentElement) {
      const row = byNode.get(a)
      if (!row) return false
      if (row.image !== 'none') return true
      if (row.background !== null) return false
    }
    return false
  }
  for (const { node, background, color, originalColor, image } of rows) {
    if (image !== 'none' || (background === null && overImage(node))) {
      node.style.setProperty('color', originalColor, 'important')
      continue
    }
    if (background !== null && background > 0.55) node.style.setProperty('background-color', page, 'important')
    if (color !== null && color < 0.55 && (background !== null || !overImage(node))) {
      node.style.setProperty('color', node.tagName === 'A' ? '#90bcff' : '#e4e7ec', 'important')
    }
  }
  doc.documentElement.style.colorScheme = 'dark'
  doc.documentElement.style.setProperty('background-color', page, 'important')
  doc.body.style.setProperty('background-color', page, 'important')
  return 'adapted'
}

/** The colour of the one block that fills most of a darkened mail (a dark
 * newsletter body on what was a white page), or null. A banner or a card that
 * covers less leaves the page's colour alone. `page` is the colour the light
 * parts were given. Runs inside the mail's frame, so it uses nothing outside. */
export function mainBlockColour(doc: Document, page: string): string | null {
  const win = doc.defaultView
  if (!win || !doc.body) return null
  const height = Math.max(doc.body.scrollHeight, 1), width = Math.max(doc.documentElement.clientWidth, 1)
  let best: string | null = null, area = 0
  for (const node of Array.from(doc.body.querySelectorAll<HTMLElement>('table, tbody, tr, td, div, section, article, main, center'))) {
    const style = win.getComputedStyle(node)
    const colour = style.backgroundColor
    if (style.backgroundImage !== 'none' || colour === page || !/^rgb\(/.test(colour)) continue
    const box = node.getBoundingClientRect()
    if (box.height < height * 0.45 || box.width < width * 0.5 || box.width * box.height <= area) continue
    best = colour
    area = box.width * box.height
  }
  return best
}

/** The colour a stack of backgrounds shows, nearest layer first: translucent
 * tints are blended over the layers beneath until an opaque one. Null when
 * nothing in the stack is painted. */
export function compositeSurface(layers: string[]): string | null {
  const parse = (value: string) => {
    const m = value.match(/^rgba?\(\s*([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:\s*[,/]\s*([\d.]+))?\s*\)$/)
    if (m) return [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? 1 : Number(m[4])]
    // What color-mix() computes to; channels run 0–1.
    const c = value.match(/^color\(srgb\s+([\d.e-]+)\s+([\d.e-]+)\s+([\d.e-]+)(?:\s*\/\s*([\d.]+))?\s*\)$/)
    return c ? [Number(c[1]) * 255, Number(c[2]) * 255, Number(c[3]) * 255, c[4] === undefined ? 1 : Number(c[4])] : null
  }
  const stack: number[][] = []
  for (const layer of layers) {
    const rgba = parse(layer.trim())
    if (!rgba || rgba[3] === 0) continue
    stack.push(rgba)
    if (rgba[3] >= 1) break
  }
  if (!stack.length || stack[stack.length - 1][3] < 1) return null
  let [r, g, b] = stack[stack.length - 1]
  for (let i = stack.length - 2; i >= 0; i--) {
    const [lr, lg, lb, a] = stack[i]
    r = lr * a + r * (1 - a); g = lg * a + g * (1 - a); b = lb * a + b * (1 - a)
  }
  return `rgb(${Math.round(r)}, ${Math.round(g)}, ${Math.round(b)})`
}
