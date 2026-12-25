// Bundles one app module for a unit test, with real Svelte runes, so the test
// runs the code the app ships and not a copy of it. What the module asks of the
// backend goes through `window.go` and `window.runtime`, as in the app; the test
// provides those.
import { build, transform } from 'esbuild'
import { compileModule } from 'svelte/compiler'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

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
    conditions: ['browser', 'module', 'import'], alias: { $lib: `${frontend}src/lib` }, define: { 'import.meta.env.DEV': 'false' },
    plugins: [runes], logLevel: 'error',
  })
  return import(`data:text/javascript;base64,${Buffer.from(outputFiles[0].text).toString('base64')}`)
}
