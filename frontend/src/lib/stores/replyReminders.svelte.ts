// Conversations that came back to the inbox because nobody replied. The mail
// service decides; a late reply or archiving ends the note there.
import { GetReplyReminders } from '../../../wailsjs/go/app/App'
import { EventsOn } from '../../../wailsjs/runtime/runtime'

const key = (accountId: string, conversationId: string) => JSON.stringify([accountId, conversationId])
const MIN_INTERVAL_MS = 5000

let sent = $state<Map<string, string>>(new Map())
let available = true
let subscribed = false
let loading = false
let loadedAt = 0
let timer: ReturnType<typeof setTimeout> | null = null

async function load(): Promise<void> {
  if (loading) return
  loading = true
  try {
    const result = await GetReplyReminders()
    available = result?.available === true
    const next = new Map((result?.returned ?? []).map(ref => [key(ref.accountId, ref.conversationId), String(ref.sentAt)]))
    if (next.size > 0 || sent.size > 0) sent = next
  } catch (err) {
    console.warn('Failed to load reply reminders:', err)
  } finally {
    loading = false
    loadedAt = Date.now()
  }
}

/** Reload soon, at most once in five seconds; called when a list reloads. */
function refresh(): void {
  if (!subscribed) {
    subscribed = true
    EventsOn('replyReminders:refresh', () => { available = true; refresh() })
  }
  if (!available || timer) return
  timer = setTimeout(() => { timer = null; void load() }, Math.max(0, loadedAt + MIN_INTERVAL_MS - Date.now()))
}

export const replyReminders = {
  refresh,
  /** When the unanswered mail was sent, or undefined. */
  sentAt: (accountId: string, conversationId: string): string | undefined => sent.get(key(accountId, conversationId)),
}
