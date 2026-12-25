// The app's windows can call every command of the app. This rule is the last
// line: if mail ever got into a window as HTML, its scripts, script links and
// forms do nothing there, and nothing but pictures can be asked from outside.
// Pictures stay allowed, because the composer shows them on request.

/**
 * The script of the mail's frame has this code. The frame inherits the window's
 * rule, so both must know it. A new one for every window.
 */
export const frameScriptNonce = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')

/** Call before anything from outside is shown. Cannot be undone. */
export function installWindowPolicy(doc: Document = document): void {
  const meta = doc.createElement('meta')
  meta.httpEquiv = 'Content-Security-Policy'
  meta.content = `script-src 'self' 'nonce-${frameScriptNonce}'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'`
  doc.head.append(meta)
  // The rule stays; the code need not be readable in the page.
  meta.remove()
}
