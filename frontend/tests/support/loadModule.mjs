// Bundles one app module for a unit test, with real Svelte runes, so the test
// runs the code the app ships and not a copy of it. What the module asks of the
// backend goes through `window.go` and `window.runtime`, as in the app; the test
// provides those.
import { build, transform } from 'esbuild'
import { compileModule } from 'svelte/compiler'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const frontend = fileURLToPath(new URL('../..', import.meta.url))

const runes = {
  name: 'svelte-runes',
  setup(context) {
    context.onLoad({ filter: /\.svelte\.ts$/ }, async ({ path }) => {
      const { code } = await transform(await readFile(path, 'utf8'), { loader: 'ts', target: 'esnext', sourcefile: path })
      return { contents: compileModule(code, { filename: path, generate: 'client' }).js.code, loader: 'js' }
    })
  },
}

const extras = `
import { effect_root, render_effect } from 'svelte/internal/client'
export { flushSync } from 'svelte'
export const watch = read => effect_root(() => { render_effect(read) })`

/**
 * Loads `src/lib/<file>`. Also gives, from the same Svelte, `flushSync` and
 * `watch(read)`: runs `read` now and after each change of the state it read,
 * as a drawn component does, until the function it returns is called.
 */
export async function loadModule(file) {
  const { outputFiles } = await build({
    stdin: { contents: `export * from './src/lib/${file}'${extras}`, resolveDir: frontend, loader: 'ts' },
    bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'],
    conditions: ['browser', 'module', 'import'], alias: { $lib: `${frontend}src/lib` },
    // Vite's own additions: a release build, and no extensions.
    define: { 'import.meta.env.DEV': 'false', 'import.meta.glob': 'noExtensions' }, banner: { js: 'const noExtensions = () => ({})' },
    plugins: [runes], logLevel: 'error',
  })
  // A file, not a data: address, so that an error names a line and not megabytes.
  const folder = await mkdtemp(join(tmpdir(), 'posti-module-'))
  try {
    await writeFile(join(folder, 'module.mjs'), outputFiles[0].text)
    return await import(pathToFileURL(join(folder, 'module.mjs')).href)
  } finally { await rm(folder, { recursive: true, force: true }) }
}
