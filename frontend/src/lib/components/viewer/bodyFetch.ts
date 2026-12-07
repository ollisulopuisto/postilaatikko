// Message bodies are downloaded once per message and shared by every reader:
// the main viewer, tabs and extra mail windows. A finished download is kept
// (bounded) so a conversation that reloads while the download was in flight
// still gets the body instead of showing the loading spinner forever.

interface BodyMessage { id: string; accountId?: string; bodyFetched?: boolean; bodyHtml?: string; bodyText?: string; matched?: boolean }

const MAX_KEPT = 200
const inFlight = new Map<string, Promise<unknown>>()
const fetched = new Map<string, BodyMessage>()

const key = (accountId: string, messageId: string) => `${accountId}\u0000${messageId}`

export function fetchBodyOnce<T extends BodyMessage>(accountId: string, messageId: string, fetcher: () => Promise<T>): Promise<T> {
  const k = key(accountId, messageId)
  const running = inFlight.get(k)
  if (running) return running as Promise<T>
  const request = fetcher().then(result => {
    if (result && (result.bodyFetched || result.bodyHtml || result.bodyText)) {
      fetched.delete(k)
      fetched.set(k, result)
      if (fetched.size > MAX_KEPT) fetched.delete(fetched.keys().next().value as string)
    }
    return result
  }).finally(() => inFlight.delete(k))
  inFlight.set(k, request)
  return request
}

function hasBody(message: BodyMessage): boolean {
  return message.bodyFetched !== false || !!message.bodyHtml || !!message.bodyText
}

/** Fill messages that still lack a body with a copy downloaded earlier. */
export function withFetchedBodies<T extends BodyMessage>(messages: T[]): T[] {
  return messages.map(message => {
    if (hasBody(message)) return message
    const done = fetched.get(key(message.accountId || '', message.id))
    return done ? { ...message, ...done, id: message.id, matched: message.matched } as T : message
  })
}
