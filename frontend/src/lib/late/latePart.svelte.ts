// A part of the app that the first list does not need, such as the composer or
// the settings. Its code is in files of its own inside the app, brought in after
// the list is drawn (bringLater), or at once when somebody opens it first.

export interface LatePart<C> {
  /** The component, once its code is here. */
  readonly current: C | undefined
  /** Brings the code now. Safe to call often: one load at a time, and none
   * after it is here. A load that fails is tried again a few times. */
  bring(): Promise<C>
}

const PAUSES_MS = [100, 400, 1500]
const pause = (ms: number) => new Promise(resolve => setTimeout(resolve, ms))

/** WebKit remembers a failed import() until the window is loaded again, and
 * Vite a style sheet that did not come. So the files are read once before the
 * import, where a failure can still be tried again. On the `last` attempt a
 * file that gives no answer at all is let through: the web view may not allow
 * reading, and then only the import can tell. */
async function readable(files: readonly string[], last: boolean): Promise<void> {
  await Promise.all(files.map(async file => {
    const answer = await fetch(file).catch(error => { if (!last) throw error })
    if (!answer) return
    if (!answer.ok) throw new Error(`${file}: ${answer.status}`)
    await answer.arrayBuffer()
  }))
}

/** `files` is written as 'late-files:<module>'; the build puts the list of the
 * module's files there (scripts/late-files.mjs). The dev server leaves it. */
export function latePart<C>(load: () => Promise<{ default: C }>, files: string | readonly string[], pauses: readonly number[] = PAUSES_MS): LatePart<C> {
  let current = $state.raw<C>()
  let running: Promise<C> | undefined
  async function attempts(): Promise<C> {
    for (let attempt = 0; ; attempt++) {
      try {
        if (typeof files !== 'string') await readable(files, attempt >= pauses.length)
        const part = (await load()).default
        current = part
        return part
      } catch (error) {
        if (attempt >= pauses.length) throw error
        await pause(pauses[attempt])
      }
    }
  }
  return {
    get current() { return current },
    bring() {
      // A failure is forgotten, so the next one who needs the part tries again.
      running ??= attempts().catch(error => { running = undefined; throw error })
      return running
    },
  }
}

/** Resolves when the list has rows, or after `most` ms: an empty or an
 * unreachable mailbox has none, and the rest of the app is needed there too. */
export async function firstListDrawn(most = 4000): Promise<void> {
  const until = performance.now() + most
  while (!document.querySelector('[data-mail-row-key]') && performance.now() < until) await pause(100)
}

/** Brings parts one after another, with time between them for the user's own
 * clicks. A part that fails here is tried again when it is opened. */
export async function bringLater(parts: readonly { bring(): Promise<unknown> }[], gap = 150): Promise<void> {
  for (const part of parts) {
    await pause(gap)
    try { await part.bring() } catch (error) { console.warn('[late] a part of the app did not load yet:', error) }
  }
}
