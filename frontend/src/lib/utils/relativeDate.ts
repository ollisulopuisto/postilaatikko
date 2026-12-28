// The message list's short date, in the app's language. Pure (no stores) so
// it can be tested; date.ts supplies the locale and translated labels.

export interface RelativeDateLabels {
  justNow: string
  yesterday: string
}

const DAY = 24 * 60 * 60 * 1000

function startOfDay(date: Date): number {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime()
}

function capitalise(text: string, locale: string): string {
  return text.charAt(0).toLocaleUpperCase(locale) + text.slice(1)
}

export function relativeDate(date: Date, now: Date, locale: string, labels: RelativeDateLabels): string {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return ''
  const diffMs = now.getTime() - date.getTime()
  const minutes = Math.floor(diffMs / 60_000)
  if (minutes < 1) return labels.justNow
  if (minutes < 60) return `${minutes}m`
  const days = Math.round((startOfDay(now) - startOfDay(date)) / DAY)
  if (days === 0) return `${Math.floor(minutes / 60)}h`
  if (days === 1) return labels.yesterday
  // Finnish writes dates as 9.12. and 9.12.2025; other languages keep a
  // short month name (Dec 9, Dec 9, 2025).
  const numeric = locale.toLowerCase().startsWith('fi')
  if (days > 1 && days < 7) return capitalise(new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(date), locale)
  if (date.getFullYear() === now.getFullYear()) {
    return new Intl.DateTimeFormat(locale, numeric ? { day: 'numeric', month: 'numeric' } : { day: 'numeric', month: 'short' }).format(date)
  }
  return new Intl.DateTimeFormat(locale, numeric ? { day: 'numeric', month: 'numeric', year: 'numeric' } : { day: 'numeric', month: 'short', year: 'numeric' }).format(date)
}

/** The same date for reading aloud: "3 hours ago" where the list shows "3h". */
export function spokenDate(date: Date, now: Date, locale: string, labels: RelativeDateLabels): string {
  const minutes = Math.floor((now.getTime() - date.getTime()) / 60_000)
  if (minutes >= 1 && startOfDay(now) <= startOfDay(date)) {
    const ago = new Intl.RelativeTimeFormat(locale)
    return minutes < 60 ? ago.format(-minutes, 'minute') : ago.format(-Math.floor(minutes / 60), 'hour')
  }
  return relativeDate(date, now, locale, labels)
}

/** A coming day and time: the weekday within the next six days, the date as well after that. */
export function comingTime(date: Date, now: Date, locale: string): string {
  const far = date.getTime() - now.getTime() > 6 * 24 * 60 * 60 * 1000
  return new Intl.DateTimeFormat(locale, { weekday: 'short', hour: 'numeric', minute: '2-digit', ...(far ? { day: 'numeric', month: 'numeric' } : {}) }).format(date)
}
