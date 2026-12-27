// While a row says what was done to it, the eyes are on it. The highlight and
// the reader stay with that mail until the row starts to leave (docs/motion.md).
// Whoever goes on working is not kept waiting: a key, a click or a menu command
// ends the hold first, and so acts on the next mail.
import { flushSync } from 'svelte'
import { matchesShortcut } from '$lib/keyboard/dispatch'

const BARE_MODIFIERS = ['Shift', 'Control', 'Alt', 'AltGraph', 'Meta', 'CapsLock', 'Fn']

class LeavingHold {
  #ids = $state.raw<ReadonlySet<string>>(new Set())
  #readerStays = false
  #goOn: (() => void) | null = null
  #timer: ReturnType<typeof setTimeout> | undefined

  /** True while the reader stays with one of these messages before it goes on. */
  holds(messageIds: readonly string[]): boolean {
    return !this.#readerStays && messageIds.some(id => this.#ids.has(id))
  }

  /**
   * Stays with these messages for `ms`, then runs `goOn`. `readerStays`: only
   * the highlight goes on after it, the mail stays open and is read as usual.
   */
  start(messageIds: readonly string[], ms: number, goOn: () => void, readerStays = false) {
    this.end()
    this.#readerStays = readerStays
    this.#ids = new Set(messageIds)
    this.#goOn = goOn
    this.#timer = setTimeout(() => this.end(), ms)
    window.addEventListener('keydown', this.#onKey, true)
    window.addEventListener('click', this.#onPointer, true)
    window.addEventListener('contextmenu', this.#onPointer, true)
  }

  /** Goes on to the next mail now. */
  end() {
    const goOn = this.#goOn
    this.#clear()
    goOn?.()
  }

  /** The act was refused or undone: the mail stays, and so do the eyes. */
  cancel(messageIds: Iterable<string>) {
    if ([...messageIds].some(id => this.#ids.has(id))) this.#clear()
  }

  /** Before a command: the page has gone on when the command looks at it. */
  endBeforeCommand() {
    if (this.#goOn) flushSync(() => this.end())
  }

  #clear() {
    clearTimeout(this.#timer)
    this.#goOn = null
    this.#ids = new Set()
    window.removeEventListener('keydown', this.#onKey, true)
    window.removeEventListener('click', this.#onPointer, true)
    window.removeEventListener('contextmenu', this.#onPointer, true)
  }

  readonly #onKey = (event: KeyboardEvent) => {
    // Undo is about the mail still on the screen.
    if (!BARE_MODIFIERS.includes(event.key) && !matchesShortcut(event, 'app.undo')) this.endBeforeCommand()
  }

  readonly #onPointer = () => this.endBeforeCommand()
}

export const leavingHold = new LeavingHold()
