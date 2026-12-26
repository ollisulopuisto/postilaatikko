// @ts-ignore - wailsjs runtime
import { EventsOn } from '../../../../wailsjs/runtime/runtime'

/**
 * The backend events one component listens to. `stop` ends only those: Wails'
 * own EventsOff would silence every other part of the window that listens to
 * the same event.
 */
export class BackendEvents {
  readonly #stops: (() => void)[] = []

  on(event: string, handle: (data: any) => void) {
    this.#stops.push(EventsOn(event, handle))
  }

  stop() {
    for (const stop of this.#stops.splice(0)) stop()
  }
}
