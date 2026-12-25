// A quoted mail is drawn in the app's own window, not in the reader's locked
// frame. Its styles may set how it looks, but not load anything: that would
// tell the sender that the mail was answered. The addresses the mail cleaning
// recognises are gone by now; these are the ones only a browser understands.

const LOOKS = new Set(['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color', 'color-mix', 'light-dark',
  'calc', 'min', 'max', 'clamp', 'linear-gradient', 'radial-gradient', 'conic-gradient',
  'repeating-linear-gradient', 'repeating-radial-gradient', 'repeating-conic-gradient', '-webkit-linear-gradient', '-webkit-gradient', 'from', 'to'])
const OWN_IMAGE = /url\("(?:data|cid):(?:[^"\\]|\\.)*"\)/gi

function onlyLooks(value: string): boolean {
  return Array.from(value.replace(OWN_IMAGE, '').matchAll(/([^\s,(]*)\(/g)).every(call => LOOKS.has(call[1].toLowerCase()))
}

/** The element's inline style without anything that could load from the network. */
export function quotedStyle(element: HTMLElement): string | null {
  // A copy: the editor also reads elements that are on the screen.
  const { style } = element.cloneNode(false) as HTMLElement
  // The browser has parsed the style, so escapes in an address are resolved.
  for (const name of Array.from(style)) {
    const value = style.getPropertyValue(name)
    // No value: a shorthand with a variable, whose text nobody has parsed.
    if (!value) return null
    if (name.startsWith('--') || !onlyLooks(value)) style.removeProperty(name)
  }
  return style.cssText || null
}

/** The colour of an old <font> tag, if it is one and not a piece of a style. */
export function fontColor(element: HTMLElement): string | null {
  const value = element.getAttribute('color')
  const { style } = document.createElement('span')
  style.color = value ?? ''
  return style.color ? value : null
}
