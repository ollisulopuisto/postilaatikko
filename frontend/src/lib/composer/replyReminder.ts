// Reminder times for mail nobody answers. No imports, so node tests can load this file directly.

const HOUR = 9
const DAY_MS = 24 * 60 * 60 * 1000

export type ReminderPresetId = 'tomorrow' | 'threeDays' | 'week'

/** The offered times, at 9:00 local, counted from when the mail leaves. */
export function reminderPresets(from: Date): { id: ReminderPresetId; at: Date }[] {
  const at = (days: number) => new Date(from.getFullYear(), from.getMonth(), from.getDate() + days, HOUR)
  return [{ id: 'tomorrow', at: at(1) }, { id: 'threeDays', at: at(3) }, { id: 'week', at: at(7) }]
}

/** A stored reminder that is still ahead, or '' for none. */
export function pendingReminder(value: string | undefined, now: Date): string {
  const at = value ? new Date(value).getTime() : NaN
  return at > now.getTime() ? value! : ''
}

/** Why a reminder does not fit the sending, as a text key, or ''. */
export function reminderProblem(remindAt: string, sendAt: Date, repeats: boolean): '' | 'tooEarly' | 'noRepeat' {
  if (!remindAt) return ''
  if (repeats) return 'noRepeat'
  return new Date(remindAt).getTime() > sendAt.getTime() ? '' : 'tooEarly'
}

/** Whole days waited without a reply. */
export function daysWaited(sentAt: string | Date, now: Date): number {
  return Math.max(0, Math.floor((now.getTime() - new Date(sentAt).getTime()) / DAY_MS))
}
