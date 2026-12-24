// How each mail is split into new text and history, kept for the mails read
// lately. A plan belongs to one exact text: a message whose text has changed is
// asked about again, and one whose text is the same is drawn at once.
import { buildBodyPlan, canExtract, type BodyPlan, type ExtractableMessage, type ReplyLike } from './replyContent'

const MAX_PLANS = 60
const MAX_CHARS = 6_000_000

interface Text { html: string; text: string }
interface Kept extends Text { plan: BodyPlan; size: number }

const plans = new Map<string, Kept>()
const asking = new Map<string, Text & { request: Promise<BodyPlan> }>()
let keptChars = 0

const keyOf = (accountId: string, messageId: string) => `${accountId}\u0000${messageId}`
const same = (a: Text, html: string, text: string) => a.html === html && a.text === text

function drop(key: string) {
  keptChars -= plans.get(key)?.size ?? 0
  plans.delete(key)
}

export function keptReplyPlan(accountId: string, messageId: string, html: string, text: string): BodyPlan | null {
  const kept = plans.get(keyOf(accountId, messageId))
  return kept && same(kept, html, text) ? kept.plan : null
}

/** Asks how to split a mail, once per text however many ask at the same time. */
export function loadReplyPlan(accountId: string, messageId: string, html: string, text: string, ask: () => Promise<ReplyLike>): Promise<BodyPlan> {
  const kept = keptReplyPlan(accountId, messageId, html, text)
  if (kept) return Promise.resolve(kept)
  const key = keyOf(accountId, messageId)
  const running = asking.get(key)
  if (running && same(running, html, text)) return running.request
  const request = ask().then(reply => {
    const plan = buildBodyPlan(reply)
    // "Not available" may be available the next time; it is not kept.
    if (plan.mode === 'blocks' || plan.reason === 'fallback') {
      drop(key)
      const size = 2 * (html.length + text.length)
      plans.set(key, { html, text, plan, size })
      keptChars += size
      for (const oldest of plans.keys()) {
        if (plans.size <= MAX_PLANS && keptChars <= MAX_CHARS) break
        drop(oldest)
      }
    }
    return plan
  }).finally(() => { if (asking.get(key)?.request === request) asking.delete(key) })
  asking.set(key, { html, text, request })
  return request
}

type ThreadMessage = ExtractableMessage & { id: string; accountId: string; isRead: boolean; cachedBodySourceId?: string }

/** Splits the mails a thread opens with: the unread ones and the newest. */
export function warmReplyPlans(messages: readonly ThreadMessage[] | null | undefined, ask: (accountId: string, messageId: string) => Promise<ReplyLike>): void {
  const opened = (messages ?? []).filter((message, i, all) => !message.isRead || i === all.length - 1).slice(-3)
  for (const message of opened) {
    if (!canExtract(message)) continue
    const id = message.cachedBodySourceId || message.id
    void loadReplyPlan(message.accountId, id, message.bodyHtml ?? '', message.bodyText ?? '', () => ask(message.accountId, id)).catch(() => {})
  }
}
