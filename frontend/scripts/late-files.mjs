// Two jobs of the build for the parts that come after the first list
// (src/lib/late): it tells each part which files it is made of, and it stops
// when a window's first load grows past its limit, so that one new import does
// not bring the whole app back in front of the list.

/** Most bytes of script a window may need before it shows anything. Raise one
 * only for something the first view really uses. */
export const START_LIMITS = { main: 1_300_000, reader: 900_000, mailWindow: 1_100_000 }

/** A chunk's own file and every file it cannot run without. */
export function filesOf(bundle, name, seen = new Set()) {
  const chunk = bundle[name]
  if (seen.has(name) || chunk?.type !== 'chunk') return seen
  seen.add(name)
  for (const sheet of chunk.viteMetadata?.importedCss ?? []) seen.add(sheet)
  for (const next of chunk.imports) filesOf(bundle, next, seen)
  return seen
}

export function startSizes(bundle) {
  const sizes = {}
  for (const [name, chunk] of Object.entries(bundle)) {
    if (chunk.type !== 'chunk' || !chunk.isEntry) continue
    sizes[chunk.name] = [...filesOf(bundle, name)].reduce((sum, file) => sum + (bundle[file].type === 'chunk' ? Buffer.byteLength(bundle[file].code) : 0), 0)
  }
  return sizes
}

/** Puts the list of files in place of each 'late-files:<module>'. Files that
 * the asking window has already are left out. */
export function writeLateFiles(bundle, base = '/') {
  for (const [name, asking] of Object.entries(bundle)) {
    if (asking.type !== 'chunk' || !asking.code.includes('late-files:')) continue
    const here = filesOf(bundle, name)
    asking.code = asking.code.replace(/(["'`])late-files:([^"'`]+)\1/g, (_, _quote, module) => {
      const part = Object.keys(bundle).find(file => bundle[file].type === 'chunk' && Object.keys(bundle[file].modules).some(id => id.endsWith(`/${module}`)))
      if (!part || here.has(part)) throw new Error(`${module} is not in files of its own: something imports it at once`)
      return JSON.stringify([...filesOf(bundle, part)].filter(file => !here.has(file)).map(file => base + file))
    })
  }
}

export function lateFiles(limits = START_LIMITS) {
  let base = '/'
  return {
    name: 'late-files',
    apply: 'build',
    configResolved(config) { base = config.base },
    generateBundle: {
      order: 'post',
      handler(_, bundle) {
        writeLateFiles(bundle, base)
        const sizes = startSizes(bundle)
        for (const [name, limit] of Object.entries(limits)) {
          if (sizes[name] > limit) this.error(`The ${name} window needs ${sizes[name]} bytes of script before it shows anything; the limit is ${limit}. Bring the new part in later (src/lib/late/parts.ts), or raise the limit in scripts/late-files.mjs.`)
        }
      },
    },
  }
}
