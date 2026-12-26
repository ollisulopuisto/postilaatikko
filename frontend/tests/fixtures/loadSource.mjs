// Bundles one file of the app's source so a node test can run it as it is.
import { build } from 'esbuild'

const lib = new URL('../../src/lib', import.meta.url).pathname

export async function loadSource(file) {
  const out = await build({ entryPoints: [`${lib}/${file}`], bundle: true, format: 'esm', write: false, platform: 'neutral', mainFields: ['module', 'main'], alias: { $lib: lib } })
  return import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)
}
