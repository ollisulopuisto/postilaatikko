import { autoRetryDelaySeconds } from '$lib/list/loadFailure'

/**
 * The list keeps trying on its own after a failure (10 s, 30 s, then every
 * minute) and shows the seconds left.
 */
export class AutoRetry {
  secondsLeft = $state<number | null>(null)
  #attempt = 0
  #timer: ReturnType<typeof setInterval> | undefined

  /** Counts down and calls `retry`, unless `stillWanted` turns false first. */
  start(stillWanted: () => boolean, retry: () => void) {
    this.stop()
    this.secondsLeft = autoRetryDelaySeconds(this.#attempt)
    this.#attempt += 1
    this.#timer = setInterval(() => {
      if (!stillWanted()) {
        this.stop()
        return
      }
      this.secondsLeft = (this.secondsLeft ?? 1) - 1
      if (this.secondsLeft <= 0) {
        this.stop()
        retry()
      }
    }, 1000)
  }

  /** Ends the countdown. The next failure still waits longer than this one. */
  stop() {
    clearInterval(this.#timer)
    this.#timer = undefined
    this.secondsLeft = null
  }

  /** A load came through: the next failure starts again from the short wait. */
  succeeded() {
    this.#attempt = 0
    this.stop()
  }
}
