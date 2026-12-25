// With Sparkle the Settings must not claim it checks GitHub Releases.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
const read=p=>readFileSync(new URL(p,import.meta.url),'utf8')
test('Settings have Sparkle wording for automatic checks in both locales',()=>{
  for(const locale of ['fi','en']){
    const updates=JSON.parse(read(`../src/lib/i18n/locales/${locale}.json`)).updates
    assert.ok(updates.automaticHelpNative,`${locale} updates.automaticHelpNative`)
    assert.doesNotMatch(updates.automaticHelpNative,/GitHub/)
  }
  const general=read('../src/lib/components/settings/GeneralPane.svelte')
  assert.match(general,/getNativeUpdater\(\)\s*\?\s*\$_\('updates\.automaticHelpNative'\)\s*:\s*\$_\('updates\.automaticHelp'\)/)
})
