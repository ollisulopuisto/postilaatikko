import { get } from 'svelte/store'
import { _, locale } from '$lib/i18n'
import { comingTime, relativeDate, spokenDate } from './relativeDate'

/**
 * The message list's short date, in the app's language: "juuri nyt", "5m",
 * "3h", "Eilen", a weekday within the last week, "9.12." this year,
 * "30.11.2025" before (English: "Dec 9", "Nov 30, 2025"). A missing or
 * unparsable date (seen while old mail is still syncing) gives "" and never
 * throws inside a render.
 */
export function formatRelativeDate(date: Date): string {
  const t = get(_)
  return relativeDate(date, new Date(), get(locale) || 'en', { justNow: t('date.justNow'), yesterday: t('date.yesterday') })
}

/** formatRelativeDate for reading aloud. */
export function formatSpokenDate(date: Date): string {
  const t = get(_)
  return spokenDate(date, new Date(), get(locale) || 'en', { justNow: t('date.justNow'), yesterday: t('date.yesterday') })
}

/** A coming day and time in the app's language: "su 9.00", or with the date ("pe 1.1. klo 9.00") when it is a week or more away. */
export function formatComingTime(date: Date): string {
  return comingTime(date, new Date(), get(locale) || 'en')
}
