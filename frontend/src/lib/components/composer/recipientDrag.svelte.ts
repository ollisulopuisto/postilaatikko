import type { smtp } from '../../../../wailsjs/go/models'

export const RECIPIENT_MIME = 'application/x-aerion-recipient'

interface RecipientDrag {
  /** The field the name came from. */
  source: symbol
  recipient: smtp.Address
  /** The composer it belongs to: another open composer takes no part. */
  composer: Element | null
  /** Takes the name out of the field it came from. */
  take: () => void
}

/** The recipient being dragged in this window and where it would land. The
 * field that receives it also removes it from its source, so a drop anywhere
 * else can never lose a recipient. */
export const recipientDrag = $state<{ current: RecipientDrag | null; over: { field: symbol; index: number } | null }>({ current: null, over: null })

export function endRecipientDrag() {
  recipientDrag.current = null
  recipientDrag.over = null
}

/** Where among a field's chips a point falls: before the first chip on its
 * line whose middle is to the right of it. */
export function insertionIndex(chips: { left: number; right: number; top: number; bottom: number }[], x: number, y: number): number {
  for (const [index, chip] of chips.entries()) {
    if (y < chip.top && index > 0) return index
    if (y <= chip.bottom && x < (chip.left + chip.right) / 2) return index
  }
  return chips.length
}
