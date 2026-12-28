// The window drawn over the app's own (Settings) that has the keyboard now.
// It is not modal, so it has the keys only from a click or focus in it until
// one in the app: Delete there never deletes from the work behind it.
let current: HTMLElement | null = null

export function giveKeysTo(panel: HTMLElement) { current = panel }

export function takeKeysFrom(panel: HTMLElement | undefined) { if (current === panel) current = null }

/** The floating window that has the keyboard, if one has. */
export function windowWithKeys(): HTMLElement | null {
  return current?.isConnected ? current : null
}

/** What lies over the app and stops its keys; a floating window does so only while it has them. */
export function overlayOpen(selector = '[role="dialog"], [role="alertdialog"]'): boolean {
  return windowWithKeys() !== null || [...document.querySelectorAll(selector)].some(element => !element.hasAttribute('data-floating-window'))
}
