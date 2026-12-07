// Printing leaves backgrounds out (WebKit's default; owner 2026-12-07), but the
// colours must stay sensible. Text a sender set light for a dark background,
// like white on a blue button, would print near invisible on white paper, so
// it is darkened. Every other colour stays as the sender set it.

export const PRINT_INK = '#1a1a1a'
/** WCAG's minimum for large text; fainter text on white paper is darkened. */
export const MIN_PRINT_CONTRAST = 3

const RGB = /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/i

function parseRgb(value: string): [number, number, number, number] | null {
  const m = RGB.exec(value.trim())
  if (!m) return null
  const alpha = m[4] === undefined ? 1 : m[4].endsWith('%') ? parseFloat(m[4]) / 100 : parseFloat(m[4])
  return [Number(m[1]), Number(m[2]), Number(m[3]), alpha]
}

function linear(channel: number): number {
  const s = channel / 255
  return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
}

function luminance(color: string): { contrast: number; alpha: number } | null {
  const rgb = parseRgb(color)
  if (!rgb) return null
  const [r, g, b, alpha] = rgb
  const onWhite = (c: number) => c * alpha + 255 * (1 - alpha)
  const l = 0.2126 * linear(onWhite(r)) + 0.7152 * linear(onWhite(g)) + 0.0722 * linear(onWhite(b))
  return { contrast: 1.05 / (l + 0.05), alpha }
}

/** Contrast ratio of a computed CSS colour on white paper, or null if unknown. */
export function contrastOnWhite(color: string): number | null {
  return luminance(color)?.contrast ?? null
}

interface PrintElement {
  childNodes: ArrayLike<{ nodeType: number; textContent: string | null }>
  style: { setProperty(name: string, value: string, priority?: string): void }
}
interface PrintRoot extends PrintElement { querySelectorAll(selector: string): ArrayLike<PrintElement> }
interface PrintWindow { getComputedStyle(element: never): { color: string } }

function hasOwnText(element: PrintElement): boolean {
  for (const node of Array.from(element.childNodes)) if (node.nodeType === 3 && node.textContent?.trim()) return true
  return false
}

/** Darkens text too faint to read on white paper. Returns how many elements changed. */
export function darkenFaintText(root: PrintRoot, win: PrintWindow): number {
  let changed = 0
  for (const element of [root, ...Array.from(root.querySelectorAll('*'))]) {
    if (!hasOwnText(element)) continue
    const color = luminance(win.getComputedStyle(element as never).color)
    // Fully transparent text is hidden on purpose (preheaders); leave it.
    if (!color || color.alpha === 0 || color.contrast >= MIN_PRINT_CONTRAST) continue
    element.style.setProperty('color', PRINT_INK, 'important')
    changed++
  }
  return changed
}

/**
 * Lays the print document out in a hidden frame to read its real colours,
 * darkens faint text and returns the result. On any failure the document is
 * returned unchanged: printing must never fail over colours.
 */
export async function withReadablePrintColors(html: string, host: Document = document): Promise<string> {
  const frame = host.createElement('iframe')
  frame.setAttribute('aria-hidden', 'true')
  frame.setAttribute('sandbox', 'allow-same-origin')
  frame.style.cssText = 'position:fixed;left:-10000px;top:0;width:794px;height:1123px;border:0;visibility:hidden;'
  try {
    const loaded = new Promise<void>(resolve => {
      frame.addEventListener('load', () => resolve(), { once: true })
      setTimeout(resolve, 3000)
    })
    frame.srcdoc = html
    host.body.appendChild(frame)
    await loaded
    const doc = frame.contentDocument
    const win = frame.contentWindow
    if (!doc?.body || !win) return html
    if (darkenFaintText(doc.body, win) === 0) return html
    return `<!DOCTYPE html>${doc.documentElement.outerHTML}`
  } catch (err) {
    console.warn('Print: colour check skipped', err)
    return html
  } finally {
    frame.remove()
  }
}
