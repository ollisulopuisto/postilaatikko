// What was just done to mail that stays in the list: its row shows a strip for
// a moment (ConversationRow). Mail that leaves goes through messageAnimations.
export type RowMarkKind = 'later' | 'unlater' | 'star' | 'unstar'

/** The time of the strip on a row that stays: held, then wiped off. */
export const ROW_MARK_MS = 480

/** Names a conversation, for actions that do not know the mail in it. */
export const conversationKey = (accountId: string, conversationId: string) => JSON.stringify([accountId, conversationId])

class RowMarks {
  #marks = $state<Map<string, { kind: RowMarkKind; turn: number }>>(new Map())
  #turn = 0

  /** `keys` are message ids or conversation keys. */
  show(keys: readonly string[], kind: RowMarkKind) {
    const turn = ++this.#turn
    this.#marks = new Map([...this.#marks, ...keys.map(key => [key, { kind, turn }] as const)])
    setTimeout(() => { this.#marks = new Map([...this.#marks].filter(([, mark]) => mark.turn !== turn)) }, ROW_MARK_MS)
  }

  of(keys: readonly string[]): RowMarkKind | undefined {
    if (!this.#marks.size) return undefined
    for (const key of keys) {
      const mark = this.#marks.get(key)
      if (mark) return mark.kind
    }
    return undefined
  }
}

export const rowMarks = new RowMarks()
