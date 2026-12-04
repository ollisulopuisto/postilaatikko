// The native menu shows each command's shortcut. Those labels are generated
// from the keyboard registry, so the menu and the real binding cannot drift.
//
//   node scripts/sync-native-menu-keys.mjs           rewrite internal/nativemenu/catalog.json
//   node scripts/sync-native-menu-keys.mjs --check   exit 1 if a label is stale
import { readFile, writeFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import { createServer } from 'vite'

const frontendDir = fileURLToPath(new URL('..', import.meta.url))
const catalogPath = path.resolve(frontendDir, '..', 'internal/nativemenu/catalog.json')
const check = process.argv.includes('--check')
// System items keep AppKit's own labels; app.search waits for the search UI work.
const FIXED = new Set(['window.new', 'edit.cut', 'edit.copy', 'edit.paste', 'edit.selectAll', 'app.search'])

const server = await createServer({
  root: frontendDir,
  configFile: path.join(frontendDir, 'vite.config.ts'),
  logLevel: 'error',
  server: { middlewareMode: true, hmr: false, watch: null },
  appType: 'custom',
  optimizeDeps: { noDiscovery: true, include: [] },
})
let format
try {
  format = await server.ssrLoadModule('/src/lib/keyboard/format.ts')
} finally {
  await server.close()
}

let text = await readFile(catalogPath, 'utf8')
const stale = []
const walk = (items) => {
  for (const item of items) {
    if (item.children) walk(item.children)
    if (!item.key || !item.shortcutId || FIXED.has(item.id)) continue
    const want = format.formatShortcut(item.shortcutId, true)
    if (!want || want === item.key) continue
    stale.push(`${item.id}: ${item.key} -> ${want}`)
    // Rewrite only this item's key line, keeping the file's formatting.
    const pattern = new RegExp(`("id": ${JSON.stringify(item.id).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')},\\n\\s*"key": )${JSON.stringify(item.key).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`)
    text = text.replace(pattern, `$1${JSON.stringify(want)}`)
  }
}
walk(JSON.parse(text))

if (stale.length === 0) process.exit(0)
if (check) {
  console.error(`Native menu shortcut labels are stale (run npm run sync:native-menu-keys):\n  ${stale.join('\n  ')}`)
  process.exit(1)
}
await writeFile(catalogPath, text)
console.log(`Updated ${stale.length} native menu label(s):\n  ${stale.join('\n  ')}`)
