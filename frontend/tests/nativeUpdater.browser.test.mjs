// Release builds with Sparkle skip the GitHub release check; a manual check
// opens Sparkle. Synthetic backend; no network.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
test('with Sparkle (even when checked before init finished) the GitHub check is skipped and a manual check opens Sparkle; without it the GitHub check runs',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'nativeUpdater'),server:{host:'127.0.0.1',port:5246,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  let browser
  try{
    await server.listen();const{chromium}=await import(browserModule);browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
    const run=async native=>{
      const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message))
      await page.route('**/updater-fixture',r=>r.fulfill({contentType:'text/html',body:'<html><body></body></html>'}));await page.goto('http://127.0.0.1:5246/updater-fixture')
      const result=await page.evaluate(async native=>{
        const calls=[]
        window.go={app:{App:new Proxy({},{get:(_,name)=>async()=>{calls.push(name)
          if(name==='NativeUpdaterAvailable')return native
          if(name==='CheckForUpdatesNative')return native
          if(name==='GetAutoCheckUpdates')return true
          if(name==='CheckForUpdates')return JSON.stringify({currentVersion:'1',latestVersion:'1',available:false,releaseUrl:'',releaseName:'',publishedAt:''})
          return ''}})}}
        const store=await import('/src/lib/stores/updateChecker.svelte.ts')
        // Settings → About starts init and the user can press "Check now"
        // before init has asked the backend about Sparkle.
        const init=store.initializeUpdateChecker()
        const info=await store.checkForUpdates(true)
        await init
        return {calls,native:store.getNativeUpdater(),info}
      },native)
      await page.close();assert.deepEqual(errors,[]);return result
    }
    const withSparkle=await run(true)
    assert.equal(withSparkle.native,true)
    assert.ok(withSparkle.calls.includes('CheckForUpdatesNative'),'manual check opens Sparkle')
    assert.ok(!withSparkle.calls.includes('CheckForUpdates'),'no GitHub check with Sparkle')
    const without=await run(false)
    assert.equal(without.native,false)
    assert.ok(without.calls.includes('CheckForUpdates'),'GitHub check without Sparkle')
    assert.ok(!without.calls.includes('CheckForUpdatesNative'))
  }finally{await browser?.close();await server.close()}
})
