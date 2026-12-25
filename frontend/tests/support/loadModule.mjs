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

/** Loads `src/lib/<file>`. Also gives `flushSync` and `effectRoot` of the same Svelte. */
export async function loadModule(file) {
  const { outputFiles } = await build({
    stdin: { contents: `export * from './src/lib/${file}'\nexport { flushSync } from 'svelte'\nexport { effect_root as effectRoot } from 'svelte/internal/client'`, resolveDir: frontend, loader: 'ts' },
    bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'],
    conditions: ['browser', 'module', 'import'], alias: { $lib: `${frontend}src/lib` }, define: { 'import.meta.env.DEV': 'false' },
    plugins: [runes], logLevel: 'error',
  })
  return import(`data:text/javascript;base64,${Buffer.from(outputFiles[0].text).toString('base64')}`)
}
