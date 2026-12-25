// Settings take effect when they are changed; there is no Save button.

export interface Setting<T> {
  get: () => Promise<T | null | undefined>
  set: (value: T) => Promise<unknown>
  /** Shows the value in the running app. */
  show?: (value: T) => void
  /** Used until the saved value has been read, and when none has been saved. */
  fallback: T
}

export type Settings<V> = { [K in keyof V]: Setting<V[K]> }

export interface AppSettings<V> {
  values: V
  /** Reads every setting and returns the names of those that could not be read. */
  load: () => Promise<(keyof V)[]>
  change: <K extends keyof V>(key: K, value: V[K]) => Promise<void>
}

/** values is filled here, so that the caller can pass reactive state. */
export function createAppSettings<V extends object>(values: Partial<V>, settings: Settings<V>, onError: (error: unknown) => void): AppSettings<V> {
  const keys = Object.keys(settings) as (keyof V)[]
  const all = values as V
  const saved = {} as V
  const changes = new Map<keyof V, number>()
  for (const key of keys) all[key] = saved[key] = settings[key].fallback
  // One save at a time: parallel ones would wait for each other's database lock.
  let saving = Promise.resolve()

  return {
    values: all,
    async load() {
      const failed: (keyof V)[] = []
      await Promise.all(keys.map(async key => {
        const before = changes.get(key)
        try {
          const value = (await settings[key].get()) ?? settings[key].fallback
          if (changes.get(key) === before) all[key] = saved[key] = value
        } catch (error) {
          console.error(`Failed to load the setting ${String(key)}:`, error)
          failed.push(key)
        }
      }))
      return failed
    },
    change(key, value) {
      const { set, show } = settings[key]
      const change = (changes.get(key) ?? 0) + 1
      changes.set(key, change)
      all[key] = value
      show?.(value)
      saving = saving.then(async () => {
        try {
          await set(value)
          saved[key] = value
        } catch (error) {
          onError(error)
          if (changes.get(key) !== change) return // something newer was chosen
          all[key] = saved[key]
          show?.(saved[key])
        }
      })
      return saving
    },
  }
}
