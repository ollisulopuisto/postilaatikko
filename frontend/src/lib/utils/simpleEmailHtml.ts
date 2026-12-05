/**
 * True when an HTML body carries no design of its own: no stylesheet, tables,
 * images, legacy font/colour attributes or inline colours/backgrounds. Such mail
 * (Markdown sent from Postilaatikko, a typical Gmail or Apple Mail message) can
 * be drawn in the app's own colours and type like plain text; anything designed
 * keeps the white canvas it was written for.
 */
export function isSimpleEmailHtml(html: string): boolean {
  if (/<(style|table|img|font|center|svg|video|picture|link)\b/i.test(html)) return false
  if (/\s(bgcolor|background|color)\s*=/i.test(html)) return false
  if (/(^|[;"'\s])(background(-[a-z]+)?|color)\s*:/i.test(html)) return false
  return true
}
