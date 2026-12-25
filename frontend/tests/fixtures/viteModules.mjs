// Loads modules of the app as Vite does, runes, aliases and all, for node tests.
// Call it once per test file; it closes when the file's tests are done.
import { after } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

export async function viteModules() {
  const root = fileURLToPath(new URL('../..', import.meta.url))
  const server = await createServer({
    root,
    configFile: `${root}vite.config.ts`,
    logLevel: 'error',
    server: { middlewareMode: true, hmr: false, watch: null },
    appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
  })
  after(() => server.close())
  return file => server.ssrLoadModule(`/src/lib/${file}`)
}
