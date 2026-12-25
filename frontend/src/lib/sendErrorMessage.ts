/** What to show when a send did not go through. The backend names a text for the
 *  outcomes it knows; anything else is shown as it is, so that the cause is not
 *  hidden. */
export function sendErrorMessage(error: unknown, translate: (key: string) => string): string {
  const text = String(error).replace(/^Error: /, '')
  return /^pendingSend\.error\.\w+$/.test(text) ? translate(text) : text
}
